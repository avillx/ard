// Package migrations applies step-by-step migrations to the application's data folder.
//
// # Rules
//
// Migrations keep the on-disk data of a long-lived installation compatible with the current build.
// The rules below are not style preferences: they are the contract that keeps old installations alive.
//
//  1. Migrations are applied strictly sequentially, one after another, in the order listed in Apply.
//     Migration N+1 always runs after migration N has finished, so a migration may rely on the layout
//     produced by every previous migration. The order is never changed, skipped or parallelized.
//
//  2. Old migrations are never rewritten, edited or deleted.
//     Once a migration has shipped, the data it touches is already in the wild. If a migration turned out
//     to be wrong or incomplete, the fix is a NEW migration appended to the end of the sequence: it repairs
//     the damage on top of the old one. Editing history does not repair installations that already ran the
//     old code, it only hides the bug from the ones that did not run it yet.
//
//  3. Migrations must not depend on the application code.
//     The rest of the codebase is under active development: packages, types, constants, interfaces, file
//     names and config formats change all the time. A migration is a snapshot of the past and has to keep
//     compiling and behaving exactly as it did on the day it shipped, no matter how the application
//     evolves. This package therefore declares its own Storage port, its own constants, its own DTO
//     structs and its own file and folder names. Those are deliberate boilerplate copies of the layout as
//     it was at that moment. Never replace a local copy with an import from another package, and never
//     "reuse" an application helper just because it happens to do the same thing today.
//
//  4. Everything a migration touches is vendored inside this package: structures, constants, file names,
//     folder names and permission bits. If the real application later renames a folder, changes a config
//     format or drops an interface, migrations must keep working against the names they were written for.
//
//  5. The built-in sequence runs from a single entry point: Apply, the only function the application calls.
//     ApplyAll runs an explicit list and exists so tests can drive the engine without the shipped sequence;
//     the built-in list itself stays unexported, so the shipped sequence lives in exactly one place and
//     cannot be split, reordered or bypassed by accident.
//
// # Layout
//
// Every migration lives in its own file named after its position in the sequence: 1_migration.go,
// 2_migration.go, and so on. Files are named by their order, not by their content: content names age
// badly and start to lie once a migration is superseded, while the number stays true. Each migration is a
// single function with the same shape:
//
//	func migrationN(root Storage, logger *slog.Logger) error
//
// To add a migration: create the next numbered file, implement the function there, and append it to the
// end of the list in Apply. Never touch the previous files.
//
// # Errors and idempotency
//
// Migrations are idempotent: they check whether the legacy layout is present and do nothing when it is
// not, so running them on a fresh or already migrated data folder is a no-op.
// Structural failures (cannot read the data folder) are returned to the caller and stop the sequence.
// Failures that only concern a single legacy object are logged and skipped, so one broken file cannot
// block the rest of the migration.
//
// This package is excluded from linters: migrations are frozen history, not living code.
package migrations

import (
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"strconv"
)

const lockfile = "ard.lock"

var (
	// ErrGetLockMigrationFailed is returned when the migration lock file cannot be read.
	ErrGetLockMigrationFailed = errors.New("get migration lock failed")

	// ErrTooNewSchema is returned when the data folder was migrated by a newer build than the current one.
	ErrTooNewSchema = errors.New("schema is too new for this build")

	// ErrBrokenLockfile is returned when the migration lock file holds an invalid migration number.
	ErrBrokenLockfile = errors.New("broken lock file")

	// ErrMigrationFailed is returned when a migration step fails to run.
	ErrMigrationFailed = errors.New("migration failed")

	// ErrLockMigrationFailed is returned when the migration lock file cannot be updated after a successful step.
	ErrLockMigrationFailed = errors.New("lock migration failed")
)

// Migration is a single step in the migration sequence.
type Migration struct {
	Name string
	Run  func(root Storage, logger *slog.Logger) error
}

var Migrations = []Migration{
	{Name: "rename shared folder to repos", Run: migration1},
	{Name: "rename agent log to sys log", Run: migration2},
	{Name: "move configs into conf folder", Run: migration3},
	{Name: "move activity into root folder", Run: migration4},
	{Name: "move memory into root folder", Run: migration5},
	{Name: "move sessions into root folder", Run: migration6},
	{Name: "convert agent markdown into agent toml", Run: migration7},
	{Name: "clean agent folders", Run: migration8},
	{Name: "convert agent toml into profiles", Run: migration9},
	{Name: "clean root folder", Run: migration10},
	{Name: "drop task active flag", Run: migration11},
	{Name: "drop memory consolidation config", Run: migration12},
	{Name: "move activity config out of memory config", Run: migration13},
	{Name: "rename system profiles and collapse task recipients", Run: migration14},
	{Name: "restore multiline strings in configs", Run: migration15},
}

// Storage is the frozen subset of the file storage used by migrations.
// It duplicates the application port on purpose: migrations must not depend on code that can change.
type Storage interface {
	FS() fs.FS
	Stat(name string) (fs.FileInfo, error)
	MkdirAll(name string, perm fs.FileMode) error
	ReadFile(name string) ([]byte, error)
	Remove(name string) error
	Rename(oldname, newname string) error
	WriteFile(name string, data []byte, perm fs.FileMode) error
	Chmod(name string, mode fs.FileMode) error
}

// Apply runs the built-in migration sequence and stops at the first structural failure.
func Apply(root Storage, logger *slog.Logger) error {
	return ApplyAll(root, logger, Migrations)
}

// ApplyAll runs the given migrations in sequence and stops at the first structural failure.
func ApplyAll(root Storage, logger *slog.Logger, ms []Migration) error {
	logger = logger.WithGroup("migrations")
	num, err := getMigrationNum(root)
	if err != nil {
		if !errors.Is(err, fs.ErrNotExist) {
			return fmt.Errorf("%w: %w", ErrGetLockMigrationFailed, err)
		}
		// No lockfile yet: the data folder is at schema version 0.
		num = 0
	}

	// already actual
	if num == len(ms) {
		return nil
	}

	if num > len(ms) {
		return fmt.Errorf("%w: has schema version: %d, last supported: %d", ErrTooNewSchema, num, len(ms))
	}

	if num < 0 {
		return fmt.Errorf("%w: allowed migrations: 0-%d, got: %d", ErrBrokenLockfile, len(ms), num)
	}

	for i, m := range ms[num:] {
		if err := m.Run(root, logger); err != nil {
			return fmt.Errorf("%w: %d, %s: %w", ErrMigrationFailed, num+i, m.Name, err)
		}
		logger.Info("applied", "num", num+i, "migration", m.Name)
		if err := lockMigration(root, num+i+1); err != nil {
			return fmt.Errorf("%w: %w", ErrLockMigrationFailed, err)
		}
	}

	return nil
}

func getMigrationNum(root Storage) (int, error) {
	data, err := root.ReadFile(lockfile)
	if err != nil {
		return 0, err
	}
	return strconv.Atoi(string(data))
}

func lockMigration(root Storage, num int) error {
	if err := root.Chmod(lockfile, 0o644); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	if err := root.WriteFile(lockfile, []byte(strconv.Itoa(num)), 0o444); err != nil {
		return err
	}
	return root.Chmod(lockfile, 0o444)
}
