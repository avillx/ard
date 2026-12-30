// The main package for the ARD server executable.
package main

import (
	"ard/internal/activity"
	"ard/internal/api"
	"ard/internal/chat"
	"ard/internal/config"
	"ard/internal/cron"
	"ard/internal/files"
	"ard/internal/hooks"
	"ard/internal/logging"
	"ard/internal/mcp"
	"ard/internal/migrations"
	"ard/internal/model"
	"ard/internal/openai"
	"ard/internal/profile"
	"ard/internal/secrets"
	"ard/internal/session"
	"ard/internal/subagent"
	"ard/internal/task"
	"ard/internal/todo"
	"ard/internal/tools"
	"ard/internal/uuid"
	"context"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"

	"golang.org/x/sync/errgroup"
)

func main() {
	ctx := context.Background()
	if err := Run(ctx, os.Environ()); err != nil {
		slog.Error("run error", "error", err) //nolint: sloglint // app can die before logging configured
		os.Exit(1)
	}
}

//nolint:funlen // Is a long explicit DI
func Run(ctx context.Context, envs []string) error {
	ctx, stop := signal.NotifyContext(ctx, os.Interrupt, syscall.SIGTERM)
	defer stop()

	// Parse Config
	cfg, err := config.NewConfig(envs)
	if err != nil {
		return fmt.Errorf("config error: %w", err)
	}

	// Logging
	logHandler := logging.NewHandler(cfg.LogJSON.Value, cfg.LogLevel.Value, cfg.LogSource.Value)
	logger := slog.New(logHandler)
	slog.SetDefault(logger)

	// App DI
	fileStorage := files.NewStorage()
	maintainedLogFile := files.NewMaintainedLogFile(fileStorage, int(cfg.MaxLogLines.Value), cron.NewCron, logger)
	logger = slog.New(logging.WrapForAgentLogHandler(logger.Handler(), maintainedLogFile))
	tmpFiles := files.NewTemporaryFiles(fileStorage, logger)
	secretsRepo := files.NewSecretsConfigFile(fileStorage)
	secretReplacer := secrets.NewReplacer()
	secretSvc := secrets.New(secretsRepo, []secrets.Subscriber{secretReplacer}, logger)
	openaiChatCompletionFactory := openai.NewChatCompletionModelFactory(secretSvc)
	modelsSvc := model.NewService(openaiChatCompletionFactory)
	providerConfigFile := files.NewModelsConfigFile(fileStorage)
	providerSvc := model.NewProviderService(modelsSvc, providerConfigFile, logger)
	profilesConfigFile := files.NewProfileConfigFile(fileStorage)
	toolSvc := tools.NewService()
	profileSvc := profile.NewService(toolSvc, modelsSvc, profilesConfigFile, logger)
	idGen := uuid.NewGenerator()
	sessFiles := files.NewSessionFiles(fileStorage)
	sessSvc := session.NewService(sessFiles, idGen, profileSvc, profileSvc, logger)
	sessionsCleaner := session.NewSessionsCleaner(sessFiles, cfg.SessRetention.Value, cron.NewCron, logger)
	mcpConfigFile := files.NewMCPConfigFile(fileStorage)
	mcpSvc := mcp.NewService(toolSvc, mcpConfigFile, files.NewTMPFileSaver(fileStorage), logger)
	activityConfigFile := files.NewActivityConfigFile(fileStorage)
	activityLogFiles := files.NewActivityLogFiles(fileStorage)
	activityAggregator := activity.NewAggregator(activityLogFiles, logger)
	activitySvc := activity.NewService(activityAggregator, modelsSvc, activityConfigFile, logger)
	todoStorage := todo.NewInMemoryStore()
	todoSvc := todo.NewService(todoStorage)
	memoryFiles := files.NewMemoryFiles(fileStorage, logger)
	agentHooks := hooks.NewAgentHooks(todoSvc, secretReplacer)
	skillFiles := files.NewSkillFiles(fileStorage, logger)
	chatSvc := chat.NewService(profileSvc, sessSvc, modelsSvc, toolSvc,
		chat.NewContextAssembler(skillFiles, memoryFiles, logger),
		activitySvc, agentHooks, logger)
	chatDispatcher := chat.NewDispatcher(chatSvc)
	executor := task.NewExecutor(sessSvc, chatSvc, logger)
	taskConfigFile := files.NewTaskConfigFile(fileStorage)
	taskSvc := task.NewService(taskConfigFile, executor,
		cron.NewCron, profileSvc, profileSvc, logger)
	fsToolSrv := tools.NewFileSystemToolServer(fileStorage, logger)
	viewTS := tools.NewViewToolServer(logger)
	todoToolServer := tools.NewTodoToolServer(todoSvc, logger)
	subAgentSvc := subagent.NewService(chatDispatcher, sessSvc, todoToolServer,
		todoSvc, profileSvc, []string{tools.SubAgentToolServerName},
		tools.TODOToolServerName, logger)
	callAgentTS := tools.NewSubAgentToolServer(subAgentSvc, profileSvc, logger)
	shellTS := tools.NewShellToolServer(cfg.Datapath.Value,
		secretSvc, cfg.AgentShell.Value, cfg.AgentShellAttributes.Value, logger)
	tools.MustConnect(toolSvc, tools.FileSystemToolServerName, fsToolSrv)
	tools.MustConnect(toolSvc, tools.ViewToolServerName, viewTS)
	tools.MustConnect(toolSvc, tools.TODOToolServerName, todoToolServer)
	tools.MustConnect(toolSvc, tools.SubAgentToolServerName, callAgentTS)
	tools.MustConnect(toolSvc, tools.ShellToolServerName, shellTS)
	tools.MustConnect(toolSvc, tools.EditToolServerName, tools.NewFileEditToolServer(logger))
	tmpSent := files.NewSentinel(cfg.Datapath.Value, logger,
		files.WithSentinelWatch(files.TMPDir, tmpFiles.ReloadMe()))
	cfgsDirPath := filepath.Join(cfg.Datapath.Value, files.ConfigDir)
	cfgSent := files.NewSentinel(cfgsDirPath, logger,
		files.WithSentinelWatch(files.MCPConfigFileName, mcpConfigFile.ReloaderFor(mcpSvc)),
		files.WithSentinelWatch(files.ActivityConfigFileName, activityConfigFile.ReloaderFor(activitySvc)),
		files.WithSentinelWatch(files.ModelsConfigFileName, providerConfigFile.ReloaderFor(providerSvc)),
		files.WithSentinelWatch(files.SecretsConfigFileName, secretsRepo.ReloaderFor(secretSvc)),
		files.WithSentinelWatch(files.TasksConfigFileName, taskConfigFile.ReloaderFor(taskSvc)),
		files.WithSentinelWatch(files.ProfileConfigFileName, profilesConfigFile.ReloaderFor(profileSvc)))
	httpHandler := api.NewHTTPHandler(logger, idGen, taskSvc,
		chatDispatcher, sessSvc, mcpSvc, providerSvc, activitySvc,
		profileSvc, memoryFiles, memoryFiles, activityLogFiles)
	httpServer := api.NewServer(httpHandler, int(cfg.Port.Value), logger)

	// App Run
	g, ctx := errgroup.WithContext(ctx)
	{
		if err := os.Chdir(cfg.Datapath.Value); err != nil {
			return err
		}
		if err := fileStorage.Init(ctx, cfg.Datapath.Value); err != nil {
			return err
		}
		if err := migrations.Apply(fileStorage.Root(), logger); err != nil {
			return err
		}
	}
	{
		g.Go(runWithCtx(ctx, maintainedLogFile.Run))
		g.Go(runWithCtx(ctx, tmpFiles.Run))
		g.Go(runWithCtx(ctx, secretSvc.Run))
		g.Go(runWithCtx(ctx, providerSvc.Run))
		g.Go(runWithCtx(ctx, mcpSvc.Run))
		g.Go(runWithCtx(ctx, activitySvc.Run))
		g.Go(runWithCtx(ctx, taskSvc.Run))
		g.Go(runWithCtx(ctx, sessionsCleaner.Run))
		g.Go(runWithCtx(ctx, tmpSent.Run))
		g.Go(runWithCtx(ctx, cfgSent.Run))
		g.Go(runWithCtx(ctx, profileSvc.Run))
	}
	{
		g.Go(runWithCtx(ctx, httpServer.Run))
	}

	logger.InfoContext(ctx, "system is running", "config", cfg)
	return g.Wait()
}

// runWithCtx wrap given function to run with injected context.
// Assumed to use it for wrap service.Run functions for errorgroup Go func.
func runWithCtx(ctx context.Context, f func(context.Context) error) func() error {
	return func() error {
		return f(ctx)
	}
}
