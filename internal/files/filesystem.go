package files

import (
	docsfs "ard/docs"
	skillsfs "ard/skills"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"

	toml "github.com/pelletier/go-toml/v2"
	"gopkg.in/yaml.v3"
)

const (
	DocsDir = "docs"

	ReposDir = "repos"

	ModeARO  = 0o444
	ModeARX  = 0o555
	ModeARW  = 0o666
	ModeARWX = 0o777
	// ModeNoAccess mode for prevent agent access. Assumed chmod in before service usage.
	ModeNoAccess = 0o077

	InitTimeout = 10 * time.Second
)

type Storage struct {
	root *os.Root
}

func NewStorage() *Storage {
	return &Storage{}
}

// Init opens the agent data directory and seeds it.
// The code guarantees filesystem operations are not called before Init.
func (s *Storage) Init(ctx context.Context, dir string) error {
	select {
	case <-ctx.Done():
		return ctx.Err()
	default:
	}

	if err := os.MkdirAll(dir, ModeARWX); err != nil {
		return err
	}

	info, err := os.Stat(dir)
	if err != nil {
		return err
	}
	if !info.IsDir() {
		return fmt.Errorf("path %s must be folder", dir)
	}

	root, err := os.OpenRoot(dir)
	if err != nil {
		return err
	}

	if err := seed(root); err != nil {
		return errors.Join(err, root.Close())
	}

	s.root = root
	return nil
}

// Root returns the data directory root.
// The code must guarantees Root is not used before Init.
func (s *Storage) Root() *os.Root {
	return s.root
}

func seed(r *os.Root) error {
	// Create a folder Seed
	dirs := map[string]fs.FileMode{
		MemoryDir:   ModeARWX,
		DocsDir:     ModeARX,
		ActivityDir: ModeARX,
		ReposDir:    ModeARWX,
		ConfigDir:   ModeARWX,
		SkillsDir:   ModeARWX,
		SessionsDir: ModeNoAccess,
		TMPDir:      ModeARWX,
	}

	for name, mode := range dirs {
		if err := ensureFolderPlaceHolder(r, name, mode); err != nil {
			return err
		}
	}

	// Create a config Seed
	fileSingatures := []fileSignature{
		newFileSingature(ActivityConfigFilePath, activityConfigDoc, ModeARW),
		newFileSingature(MCPConfigFilePath, mcpConfigDoc, ModeARW),
		newFileSingature(ModelsConfigFilePath, modelsConfigDoc, ModeARW),
		newFileSingature(ProfileConfigFilePath, profileConfigDoc, ModeNoAccess),
		newFileSingature(TasksConfigFilePath, taskConfigDoc, ModeARW),
		newFileSingature(SecretsConfigFilePath, secretsConfigDoc, ModeARW),
	}

	for _, s := range fileSingatures {
		if err := ensureFilePlaceholder(r, s.Path, []byte(s.DocComment), s.Mode); err != nil {
			return err
		}
	}

	embedded := []struct {
		dst string
		fs  fs.FS
	}{
		{
			dst: DocsDir,
			fs:  docsfs.Docs(),
		},
		{
			dst: filepath.Join(SkillsDir, SkillsSystemDir),
			fs:  skillsfs.MustSkills(),
		},
	}

	for _, e := range embedded {
		if err := RecursiveChmod(r, e.dst, ModeARWX, ModeARWX); err != nil {
			return err
		}
		if err := r.RemoveAll(e.dst); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
		if err := os.CopyFS(filepath.Join(r.Name(), e.dst), e.fs); err != nil {
			return err
		}
		if err := RecursiveChmod(r, e.dst, ModeARX, ModeARX); err != nil {
			return err
		}
	}

	return nil
}

func ensureFilePlaceholder(
	r *os.Root,
	pathToFile string,
	defaultEntry []byte,
	mode fs.FileMode,
) error {
	if _, err := r.Stat(pathToFile); err != nil {
		// if is non exist then return else mkdir
		if !errors.Is(err, fs.ErrNotExist) {
			return err
		}
		if err := r.WriteFile(pathToFile, defaultEntry, mode); err != nil {
			return err
		}
	}
	return r.Chmod(pathToFile, mode)
}

func ensureFolderPlaceHolder(
	root *os.Root,
	pathToFolder string,
	mode fs.FileMode,
) error {
	if _, err := root.Stat(pathToFolder); err != nil {
		// if is non exist then return else mkdir
		if !errors.Is(err, fs.ErrNotExist) {
			return err
		}
		if err := root.MkdirAll(pathToFolder, mode); err != nil {
			return err
		}
	}

	return root.Chmod(pathToFolder, mode)
}

func resolveFrontmatter[T any](data []byte) (T, error) {
	const tomlDelim = "+++"

	var (
		zero  T
		delim = "---"
		dto   T
		err   error
	)

	s := strings.ReplaceAll(string(data), "\r\n", "\n")

	if strings.HasPrefix(s, tomlDelim) {
		delim = tomlDelim
	}

	after, ok := strings.CutPrefix(s, delim+"\n")
	if !ok {
		return zero, fmt.Errorf("file must start frontmatter delimiter --- or +++")
	}

	fmEnd := strings.Index(after, "\n"+delim)
	if fmEnd == -1 {
		return zero, fmt.Errorf("unclosed frontmatter, expect: %s", delim)
	}

	frontmatterBytes := []byte(after[:fmEnd])

	switch delim {
	case tomlDelim:
		err = toml.Unmarshal(frontmatterBytes, &dto)
	default:
		err = yaml.Unmarshal(frontmatterBytes, &dto)
	}

	if err != nil {
		return zero, err
	}

	return dto, nil
}

type fileSignature struct {
	Path       string
	DocComment string
	Mode       fs.FileMode
}

func newFileSingature(p, c string, m fs.FileMode) fileSignature { //nolint: unparam // for explicit is required
	return fileSignature{
		Path:       p,
		DocComment: c,
		Mode:       m,
	}
}

// RecursiveChmod applies dirmode to every directory and filemode to every
// file under dir. Modes must keep r and x, otherwise the walk cannot reach
// deeper entries. A dir that does not exist yet is a no-op.
func RecursiveChmod(r *os.Root, dir string, dirmode, filemode fs.FileMode) error {
	if r == nil {
		return fmt.Errorf("root ptr should be non nil")
	}
	return fs.WalkDir(r.FS(), dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			// nothing to chmod when the path is not created yet
			if errors.Is(err, fs.ErrNotExist) {
				return nil
			}
			return err
		}
		if d.IsDir() {
			return r.Chmod(p, dirmode)
		}
		return r.Chmod(p, filemode)
	})
}

func tryChmod(r *os.Root, p string, mode fs.FileMode) {
	_ = r.Chmod(p, mode)
}
