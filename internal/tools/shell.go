package tools

import (
	"ard/internal/agent"
	"bytes"
	"cmp"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"os/exec"
	rt "runtime"
	"strings"
	"time"
)

const (
	defaultShellTimeout = 30 * time.Second

	ShellToolServerName = "shell"

	// edge timeout of the shell tool, set in runtime.
	shellToolTimeout = 15 * time.Minute
	// how long to wait for the child to exit after the process group kill.
	processGroupKillGracePeriod = 3 * time.Second
	// how long to wait for a spawned orphan to be reaped.
	orphanReapGracePeriod = 2 * time.Second
	// waitDelayAfterShellExit for a cmd.WaitDelay on command execution.
	waitDelayAfterShellExit = 5 * time.Second
)

type SecretsSource interface {
	All() map[string]string
}

type ShellToolServer struct {
	*BuildInToolServer

	instruction string
}

func NewShellToolServer(
	cwd string,
	secretsSource SecretsSource,
	shell string,
	shellAttributes []string,
	logger *slog.Logger,
) *ShellToolServer {
	if shell == "" {
		shell = defaultShell
	}

	if shell == defaultShell && len(shellAttributes) == 0 {
		shellAttributes = defaultShellAttributes
	}

	return &ShellToolServer{
		BuildInToolServer: NewBuildInToolServer(
			NewTypedToolWithTimeout(
				&ShellTool{
					secretsSource:   secretsSource,
					cwd:             cwd,
					shell:           shell,
					shellAttributes: shellAttributes,
				},
				shellToolTimeout,
				logger,
			),
		),
		instruction: renderInstruction(rt.GOOS, cwd, shell),
	}
}

func (t *ShellToolServer) Instruction() string {
	return t.instruction
}

func renderInstruction(os, cwd, shell string) string {
	return `## Shell Tool

- Current OS is "` + os + `."
- Your shell is "` + shell + `, command should be available in this shell"
- Each call runs in a fresh shell session — no state persists between calls
- Default timeout: 30s. Set "timeout" for longer operations (builds, tests)
- Your default cwd is: "` + cwd + `". You can override it by specifying the "cwd" parameter.
- Use "cwd" parameter instead of cd within commands
- Combine operations with pipes, redirections, and heredocs
- Non-zero exit codes return error info with output; timed-out commands are terminated`
}

var _ rawTool[ShellToolArgs] = (*ShellTool)(nil)

type ShellTool struct {
	secretsSource   SecretsSource
	cwd             string
	shell           string
	shellAttributes []string
}

func (t *ShellTool) Name() agent.ToolName {
	return "shell"
}

func (t *ShellTool) Description() string {
	return "Executes a shell one-liner command and returns the output"
}

type ShellToolArgs struct {
	Cwd     string `json:"cwd"               jsonschema:"Absolute path of the directory to run the command in"`
	Command string `json:"command"           jsonschema:"Shell command to execute. Runs in specified cwd"`
	Timeout int    `json:"timeout,omitempty" jsonschema:"Timeout in seconds"`
}

func (t *ShellTool) CallWith(ctx context.Context, args ShellToolArgs) ([]agent.ContentPart, error) {
	// environment variables for agent shell calls
	secrets := []string{}
	for k, v := range t.secretsSource.All() {
		secrets = append(secrets, fmt.Sprintf("%s=%s", k, v))
	}

	envs := os.Environ()
	envs = append(envs, secrets...)
	envs = append(envs, metadataToEnv(ctx)...)

	cmd := exec.CommandContext( //nolint: gosec // is a one of core features
		ctx,
		t.shell,
		append(t.shellAttributes, args.Command)...)

	if args.Cwd != "" {
		cmd.Dir = args.Cwd
	}
	cmd.Env = envs
	cmd.SysProcAttr = platformSpecificSysProcAttr()
	cmd.WaitDelay = waitDelayAfterShellExit

	var output bytes.Buffer
	cmd.Stdout = &output
	cmd.Stderr = &output

	if err := cmd.Start(); err != nil {
		return Result(fmt.Sprintf("Error starting command: %s", err)), err
	}

	pg, err := createProcessGroup(cmd.Process)
	if err != nil {
		// Successfully started the child but couldn't install it in its own
		// process group: clean it up before bailing out.
		reapSpawnedChild(cmd, pg)
		return Result(fmt.Sprintf("Error creating process group: %s", err)), err
	}

	done := make(chan error, 1)
	go func() {
		done <- cmd.Wait()
	}()

	// timeout
	to := defaultShellTimeout
	if args.Timeout > 0 {
		to = time.Duration(args.Timeout) * time.Second
	}

	ctx, cancel := context.WithDeadline(ctx, time.Now().Add(to))
	defer cancel()

	// wait for
	var cmdErr error
	select {
	case <-ctx.Done():
		_ = kill(cmd.Process, pg)

		select {
		case cmdErr = <-done:
		case <-time.After(processGroupKillGracePeriod):
			_ = cmd.Process.Kill()
			cmdErr = <-done
		}
	case cmdErr = <-done:
	}

	formattedOutput := formatCommandOutput(ctx, cmdErr, output.String(), to)
	return Result(formattedOutput), nil
}

// helpers.
func formatCommandOutput(ctx context.Context, err error, output string, timeout time.Duration) string {
	var sb strings.Builder

	sb.WriteString(output)

	if ctxErr := ctx.Err(); ctxErr != nil {
		if errors.Is(ctxErr, context.Canceled) {
			sb.WriteString("Command cancelled\n")
		}
		if errors.Is(ctxErr, context.DeadlineExceeded) {
			fmt.Fprintf(&sb, "Command timed out after %v", timeout)
		}
	}

	if err != nil {
		fmt.Fprintf(&sb, "Error executing command: %s", err)
	}

	return cmp.Or(strings.TrimSpace(sb.String()), "<no output>")
}

func reapSpawnedChild(cmd *exec.Cmd, pg *processGroup) {
	if cmd == nil || cmd.Process == nil {
		return
	}
	_ = kill(cmd.Process, pg)

	done := make(chan struct{})
	go func() {
		_ = cmd.Wait()
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(orphanReapGracePeriod):
		_ = cmd.Process.Kill()
		<-done
	}
}

func metadataToEnv(ctx context.Context) []string {
	profileID := MustProfileID(ctx)
	sessionID := MustSessionID(ctx)

	return []string{
		fmt.Sprintf("ARD_AGENT_PROFILE_ID=%s", profileID),
		fmt.Sprintf("ARD_AGENT_SESSION_ID=%s", sessionID),
	}
}
