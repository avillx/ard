// The main package for the ARD server executable.
package main

import (
	"ard/internal/activity"
	"ard/internal/agent"
	"ard/internal/api"
	"ard/internal/chat"
	"ard/internal/config"
	"ard/internal/cron"
	"ard/internal/files"
	"ard/internal/hooks"
	"ard/internal/logging"
	"ard/internal/mcp"
	"ard/internal/model"
	"ard/internal/openai"
	"ard/internal/profile"
	"ard/internal/secrets"
	"ard/internal/sentinel"
	"ard/internal/session"
	"ard/internal/subagent"
	"ard/internal/task"
	"ard/internal/todo"
	"ard/internal/tools"
	"ard/internal/uuid"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"path"
	"path/filepath"
	"syscall"
	"time"

	"golang.org/x/sync/errgroup"
)

const (
	ShutdownTimeoutDuration = 10 * time.Second
	ReadRequestTimeout      = 1 * time.Second
)

func main() {
	ctx := context.Background()
	if err := Run(ctx, os.Environ()); err != nil {
		slog.Error("run error", "error", err) //nolint: sloglint // app can die before logging configured
	}
}

//nolint:funlen // Is a long explicit DI
func Run(ctx context.Context, envs []string) error {
	ctx, stop := signal.NotifyContext(
		ctx,
		os.Interrupt,
		syscall.SIGTERM,
	)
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
	fileStorage := files.NewFileStorage(cfg.Datapath.Value)
	maintainedLogFile := logging.NewMaintainedLogFile(fileStorage, int(cfg.MaxLogLines.Value), cronFactory, logger)
	logger = slog.New(logging.WithAgentLog(
		logger.Handler(), maintainedLogFile))
	tmpFiles := files.NewTemporaryFiles(fileStorage, logger)
	secretsRepo := files.NewSecretsConfigFile(fileStorage)
	secretReplacer := secrets.NewReplacer()
	secretSvc := secrets.New(secretsRepo, []secrets.Subscriber{secretReplacer}, logger)
	openaiFactory := openai.NewFactory(secretSvc)
	modelsSvc := model.NewService(openaiFactory)
	providerFiles := files.NewModelsConfigFile(fileStorage)
	providerSvc := model.NewProviderService(modelsSvc, providerFiles, logger)
	profilesRepo := files.NewProfileConfigFile(fileStorage)
	toolSvc := tools.NewService()
	profileSvc := profile.NewService(toolSvc, modelsSvc, profilesRepo, logger)
	idGen := uuid.NewGenerator()
	sessFiles := files.NewSessionFiles(fileStorage)
	sessSvc := session.NewService(sessFiles, idGen, profileSvc, logger)
	profileSvc.AttachSyncer(sessSvc)
	sessionsCleaner := session.NewSessionsCleaner(sessFiles, cfg.SessRetention.Value, cronFactory, logger)
	mcpRepo := files.NewMCPConfigFile(fileStorage)
	mcpSvc := mcp.NewService(toolSvc, mcpRepo, files.NewTMPFileSaver(fileStorage), logger)
	activityConfigRepo := files.NewActivityConfigFile(fileStorage)
	activityLogFiles := files.NewActivityLogFiles(fileStorage)
	activityAgregator := activity.NewAggregator(activityLogFiles, logger)
	activitySvc := activity.NewService(activityAgregator, modelsSvc, activityConfigRepo, logger)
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
	taskSvc := task.NewService(files.NewTaskConfigFile(fileStorage), executor,
		cronFactory, profileSvc, logger)
	profileSvc.AttachSyncer(taskSvc)
	fsToolSrv := tools.NewFileSystemToolServer(fileStorage, []string{path.Join("sessions", "**.jsonl")})
	todoToolServer := tools.NewTodoToolServer(todoSvc)
	subAgentSvc := subagent.NewService(chatDispatcher, sessSvc, todoToolServer,
		todoSvc, profileSvc, []string{tools.CallAgentToolServerName},
		tools.TODOToolServerName, logger)
	callAgentTS := tools.NewCallAgentToolServer(subAgentSvc, profileSvc, logger)
	shellTS := tools.NewShellToolServer(cfg.Datapath.Value,
		secretSvc, cfg.AgentShell.Value, cfg.AgentShellAttributes.Value)
	tools.MustConnect(toolSvc, "filesystem", fsToolSrv)
	tools.MustConnect(toolSvc, tools.TODOToolServerName, todoToolServer)
	tools.MustConnect(toolSvc, tools.CallAgentToolServerName, callAgentTS)
	tools.MustConnect(toolSvc, "shell", shellTS)
	tmpSent := sentinel.New(cfg.Datapath.Value, logger,
		sentinel.WithWatch(files.TMPDir, files.NewTMPDetector(tmpFiles)))
	cfgsDirPath := filepath.Join(cfg.Datapath.Value, files.ConfigDir)
	cfgSent := sentinel.New(cfgsDirPath, logger,
		sentinel.WithWatch(files.MCPConfigFileName, files.NewMCPReloader(mcpSvc)),
		sentinel.WithWatch(files.ActivityConfigFileName, files.NewActivityReloader(activitySvc)),
		sentinel.WithWatch(files.ModelsConfigFileName, files.NewModelsReloader(providerSvc)),
		sentinel.WithWatch(files.SecretsConfigFileName, files.NewSecretsReloader(secretSvc)),
		sentinel.WithWatch(files.TasksConfigFileName, files.NewTasksReloader(taskSvc)),
		sentinel.WithWatch(files.ProfileConfigFileName, files.NewProfilesReloader(profileSvc)),
	)

	httpHandler := api.NewHTTPHandler(logger, idGen, taskSvc,
		chatDispatcher, sessSvc, mcpSvc, providerSvc, activitySvc,
		profileSvc, memoryFiles, memoryFiles, activityLogFiles)

	httpServer := http.Server{
		Addr:              fmt.Sprintf(":%d", cfg.Port.Value),
		Handler:           httpHandler,
		ReadHeaderTimeout: ReadRequestTimeout,
		ReadTimeout:       ReadRequestTimeout,
	}

	// Run service
	g, ctx := errgroup.WithContext(ctx)
	g.Go(func() error {
		return fileStorage.Run(ctx)
	})
	if err := fileStorage.AwaitReady(ctx); err != nil {
		return err
	}

	runServices(ctx, g, maintainedLogFile, tmpFiles, secretSvc,
		providerSvc, mcpSvc, activitySvc, taskSvc, sessionsCleaner,
		tmpSent, cfgSent, profileSvc)

	g.Go(func() error {
		if err := httpServer.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			return err
		}
		stop()
		return nil
	})
	logger.WarnContext(ctx, "system is running", "config", cfg)
	if err := g.Wait(); err != nil {
		logger.Error("system", "error", err) //nolint: sloglint // context drops when at least one goroutine dies
	}

	// shutting down
	shutdownCtx, cancel := context.WithTimeout(context.Background(), ShutdownTimeoutDuration)
	defer cancel()
	logger.WarnContext(shutdownCtx, "system shutdown")
	return httpServer.Shutdown(shutdownCtx)
}

func cronFactory(expression string) (agent.Cron, error) { return cron.NewRobfigCron(expression) }

type Runnable interface {
	Run(context.Context) error
}

func runServices(ctx context.Context, errgrp *errgroup.Group, runnable ...Runnable) {
	select {
	case <-ctx.Done():
		return
	default:
	}
	for _, r := range runnable {
		errgrp.Go(func() error { return r.Run(ctx) })
	}
}
