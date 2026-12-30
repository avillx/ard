package migrations_test

import (
	"ard/internal/migrations"
	"errors"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"strconv"
	"testing"
)

const lockfile = "ard.lock"

// migratedDir creates a fresh data root, applies a single no-op migration and
// returns the directory path. The read-only lockfile is restored to RW on cleanup.
func migratedDir(t *testing.T) string {
	t.Helper()

	dir := t.TempDir()
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatalf("OpenRoot() error = %v", err)
	}
	t.Cleanup(func() {
		if err := root.Close(); err != nil {
			t.Fatalf("Close() error = %v", err)
		}
	})

	lockPath := filepath.Join(dir, lockfile)
	t.Cleanup(func() {
		// the lockfile is read-only; restore RW so TempDir cleanup can remove it
		if err := os.Chmod(lockPath, 0o644); err != nil && !errors.Is(err, fs.ErrNotExist) {
			t.Fatalf("chmod cleanup error = %v", err)
		}
	})

	logger := slog.New(slog.DiscardHandler)
	ms := []migrations.Migration{
		{Name: "noop", Run: func(migrations.Storage, *slog.Logger) error { return nil }},
	}
	if err := migrations.ApplyAll(root, logger, ms); err != nil {
		t.Fatalf("ApplyAll() error = %v", err)
	}

	return dir
}

func TestApplyAll_WritesVersion(t *testing.T) {
	dir := migratedDir(t)

	data, err := os.ReadFile(filepath.Join(dir, lockfile))
	if err != nil {
		t.Fatalf("ReadFile(lockfile) error = %v", err)
	}
	if string(data) != "1" {
		t.Fatalf("lockfile version = %q, want %q", data, "1")
	}
}

func TestApplyAll_LockfileReadOnly(t *testing.T) {
	dir := migratedDir(t)
	lockPath := filepath.Join(dir, lockfile)

	info, err := os.Stat(lockPath)
	if err != nil {
		t.Fatalf("Stat(lockfile) error = %v", err)
	}
	if perm := info.Mode().Perm(); perm != 0o444 {
		t.Fatalf("lockfile mode = %o, want %o", perm, 0o444)
	}

	if err := os.WriteFile(lockPath, []byte("tamper"), 0o644); !errors.Is(err, fs.ErrPermission) {
		t.Fatalf("WriteFile(lockfile) error = %v, want fs.ErrPermission", err)
	}
}

// preMigrationFixture writes a legacy data-folder tree that predates the
// migration sequence. Every artifact targets the real work of one migration,
// so the whole sequence runs on data it was written for.
func preMigrationFixture(t *testing.T, dir string) {
	t.Helper()

	const (
		filePerm os.FileMode = 0o644
		dirPerm  os.FileMode = 0o755
	)

	files := map[string]string{
		"agent.log": "# legacy system log\n2026-01-01T00:00:00Z INFO startup\n",

		"mcp.toml": `# MCP servers connections config

[demo-mcp]
command = "uvx"
args = ["demo-mcp"]
`,
		"models.toml": `# Models config file

[open_ai]
api_type = "openai"
key_ref = "API_KEY"
base_url = "https://api.openai.com/v1"

[open_ai.models."openai/gpt-4o-mini"]
modalities = ["text"]
context_limit = 128000
`,
		"secrets.toml": `# Secrets storage

API_KEY = "sk-test-0000"
`,

		"shared/library/README.md": "# Shared library\n",

		"random.txt":      "stray root notes\n",
		"old-dir/x.txt":   "orphan file from a removed feature\n",
		"docs/guide.md":   "# Guide\n",
		"tmp/scratch.txt": "temporary work\n",

		"conf/memory.toml": `# Memory config

	# Agent for **consolidation** memory is invoked once every 24h;
	# it analyzes activity logs and maintains consistency of memory files.
	# [consolidation]

	# Enabled - true, Disabled - false
	# enabled = true

	# Model for consolidation, must support tool calls.
	# Choose a model capable of handling this agentic task.
	# model = ""

	# Additional instruction for the consolidation request
	# instruction="""
	# Save all file paths and write user comments on the code in a separate file.
	# """

	# LLM called periodically to summarize a session segment and log it to activity.
	# [activity]

	# Enabled - true, Disabled - false
	# enabled = true

	# Model for logging; tool support is not required, a simple model is fine.
	# model = ""

	# Interval in seconds for flushing activity to logs. 120-600s is fine.
	# interval = 600

	# All available models are described in 'models.toml'.
	# If a model is not listed in 'models.toml', it is not allowed.

	# Do not touch this comment!
	# After edit, ensure file consistency and comment integrity

[consolidation]
model = "open_ai/gpt-4o"
enabled = true
instruction = """
Save all file paths and note user preferences in a separate file.
"""

[activity]
enabled = true
interval = 600
model = "open_ai/gpt-4o-mini"
`,

		"conf/tasks.toml": `# Cron tasks config

[nightly-backup]
description = "archive databases every night"
recipients = ["helper"]
schedule = "0 2 * * *"
active = true
once = false
request = """
Run the backup skill and confirm the result.
"""

[one-shot-setup]
description = "bootstrap the workspace once"
recipients = ["helper", "default"]
schedule = "0 0 * * *"
active = false
once = true
request = """
Set up the workspace.
"""
`,

		"conf/profiles.toml": `[global]
description = "Global overrides applied to every profile"
model = "open_ai/gpt-4o"
memory = true
tool_servers = ["fetch"]
prompt = """
Prefer concise answers.
Always cite file paths.
"""

[default]
description = "Default agent"
model = "open_ai/gpt-4o-mini"
memory = false
tool_servers = ["filesystem"]
prompt = "You are a helpful assistant."
`,

		"skills/demo/SKILL.md": `+++
name = 'demo'
description = "Demonstrates the legacy TOML skill frontmatter."
+++

# Demo skill
`,

		"sessions/s2.jsonl": `{"input_tokens":10,"output_tokens":20,"created_at":"2026-01-01T00:00:00Z","updated_at":"2026-01-01T00:00:00Z","profile_id":"default","extras":{}}
{"role":"user","content":[{"text":"hello","image":""}]}
`,

		"helper/agent.md": `---
id: legacy-helper
description: Helper agent used for routine chores
model: open_ai/gpt-4o-mini
memory: true
tool_servers:
  - fetch
---
You are a helper agent.
`,

		"helper/activity/2026/01/02.md": "## 10:00\n\nChecked the nightly backup.\n",
		"helper/memory/notes.md": `---
hook: Preferences the helper should remember
---

The user prefers short answers.
`,
		"helper/sessions/s1.jsonl": `{"input_tokens":5,"output_tokens":6,"created_at":"2026-01-01T00:00:00Z","updated_at":"2026-01-01T00:00:00Z","extras":{}}
{"role":"user","content":[{"text":"run the backup","image":""}]}
`,
		"helper/skills/foo/SKILL.md": `+++
name = 'foo'
description = "A private helper skill."
+++

# Foo
`,
		"helper/notes.txt":       "leftover agent notes\n",
		"helper/workspace/x.txt": "agent scratch\n",
	}

	for name, content := range files {
		path := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), dirPerm); err != nil {
			t.Fatalf("MkdirAll(%s) error = %v", name, err)
		}
		if err := os.WriteFile(path, []byte(content), filePerm); err != nil {
			t.Fatalf("WriteFile(%s) error = %v", name, err)
		}
	}
}

// chmodRecursive makes every entry removable: migrations rest some items at
// 0o077, so a folder is opened before its contents are listed.
func chmodRecursive(path string) error {
	if err := os.Chmod(path, 0o777); err != nil {
		return err
	}

	info, err := os.Stat(path)
	if err != nil {
		return err
	}
	if !info.IsDir() {
		return nil
	}

	entries, err := os.ReadDir(path)
	if err != nil {
		return err
	}

	for _, entry := range entries {
		if err := chmodRecursive(filepath.Join(path, entry.Name())); err != nil {
			return err
		}
	}

	return nil
}

func TestApply_LegacyFixture(t *testing.T) {
	dir := t.TempDir()
	preMigrationFixture(t, dir)

	t.Cleanup(func() {
		if err := chmodRecursive(dir); err != nil {
			t.Errorf("chmodRecursive() error = %v", err)
		}
	})

	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatalf("OpenRoot() error = %v", err)
	}
	t.Cleanup(func() {
		if err := root.Close(); err != nil {
			t.Errorf("Close() error = %v", err)
		}
	})

	logger := slog.New(slog.DiscardHandler)
	if err := migrations.Apply(root, logger); err != nil {
		t.Fatalf("Apply() error = %v", err)
	}

	data, err := os.ReadFile(filepath.Join(dir, lockfile))
	if err != nil {
		t.Fatalf("ReadFile(lockfile) error = %v", err)
	}

	lastMigrationIndex := len(migrations.Migrations)

	ver, err := strconv.Atoi(string(data))
	if err != nil {
		t.Fatalf("lockfile broken, got: %q, want: %d", data, lastMigrationIndex)
	}

	if ver != lastMigrationIndex {
		t.Fatalf("lockfile version = %q, want %d", data, lastMigrationIndex)
	}
}
