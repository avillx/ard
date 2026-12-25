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

type (
	FileMode = fs.FileMode
	FileInfo = os.FileInfo
)

const (
	DocsDir     = "docs"
	DocsDirMode = 0o777

	ReposDir     = "repos"
	ReposDirMode = 0o777

	ModeFilePerm = 0o644
	ModeFileRX   = 0o555
	ModeDirPerm  = 0o755

	ModePerm       = os.ModePerm
	ModeAppend     = os.ModeAppend
	ModeExclusive  = os.ModeExclusive
	ModeTemporary  = os.ModeTemporary
	ModeSymlink    = os.ModeSymlink
	ModeDevice     = os.ModeDevice
	ModeNamedPipe  = os.ModeNamedPipe
	ModeSocket     = os.ModeSocket
	ModeSetuid     = os.ModeSetuid
	ModeSetgid     = os.ModeSetgid
	ModeCharDevice = os.ModeCharDevice
	ModeSticky     = os.ModeSticky
	ModeIrregular  = os.ModeIrregular

	O_RDONLY = os.O_RDONLY //nolint: revive,staticcheck // form stdlib
	O_WRONLY = os.O_WRONLY //nolint: revive,staticcheck // form stdlib
	O_RDWR   = os.O_RDWR   //nolint: revive,staticcheck // form stdlib
	O_APPEND = os.O_APPEND //nolint: revive,staticcheck // form stdlib
	O_CREATE = os.O_CREATE //nolint: revive,staticcheck // form stdlib
	O_EXCL   = os.O_EXCL   //nolint: revive,staticcheck // form stdlib
	O_SYNC   = os.O_SYNC   //nolint: revive,staticcheck // form stdlib
	O_TRUNC  = os.O_TRUNC  //nolint: revive,staticcheck // form stdlib

	InitTimeout = 10 * time.Second
)

type File struct {
	*os.File

	unlockFunc func()
}

func (f *File) Close() error {
	defer f.unlockFunc()
	return f.File.Close()
}

type OpenFileStorage interface {
	OpenFile(name string, flag int, perm FileMode) (*File, error)
	Open(name string) (*File, error)
}

type FileStorage interface {
	OpenFileStorage
	Chmod(name string, mode FileMode) error
	Chown(name string, uid, gid int) error
	Chtimes(name string, atime, mtime time.Time) error
	Close() error
	Create(name string) (*File, error)
	FS() fs.FS
	Lchown(name string, uid, gid int) error
	Link(oldname, newname string) error
	Lstat(name string) (FileInfo, error)
	Mkdir(name string, perm FileMode) error
	MkdirAll(name string, perm FileMode) error
	Name() string
	// OpenRoot(name string) (*fileStorage, error)
	ReadFile(name string) ([]byte, error)
	Readlink(name string) (string, error)
	Remove(name string) error
	RemoveAll(name string) error
	Rename(oldname, newname string) error
	Stat(name string) (FileInfo, error)
	Symlink(oldname, newname string) error
	WriteFile(name string, data []byte, perm FileMode) error
}

var _ FileStorage = (*fileStorage)(nil)

type fileStorage struct {
	rootDir string
	root    *os.Root
	flock   *lockTable
}

func NewFileStorage(dir string) *fileStorage {
	return &fileStorage{
		// Is dangerous but open root must be runtime operation not in DI
		root:    nil,
		rootDir: dir,
		flock:   newLockTable(),
	}
}

func (r *fileStorage) Run(ctx context.Context, readyCh chan struct{}) error {
	// prevent initializtion on declined context
	select {
	case <-ctx.Done():
		return nil
	default:
	}

	// init
	if err := r.initRoot(); err != nil {
		close(readyCh)
		return err
	}
	if err := r.seed(); err != nil {
		close(readyCh)
		return err
	}
	close(readyCh) // Theoreticly is unsafe but fs is a core of app and restart not assumed at all

	<-ctx.Done()
	return nil
}

func (r *fileStorage) initRoot() error {
	info, err := os.Stat(r.rootDir)
	if err != nil {
		// if is non exist then return else mkdir
		if !errors.Is(err, fs.ErrNotExist) {
			return err
		}
		if err = os.MkdirAll(r.rootDir, ModeDirPerm); err != nil {
			return err
		}
	}
	if info != nil && (!info.IsDir()) {
		return fmt.Errorf("path %s must be folder", r.rootDir)
	}

	root, err := os.OpenRoot(r.rootDir)
	if err != nil {
		return err
	}

	r.root = root
	return nil
}

func (r *fileStorage) seed() error {
	// Create a folder Seed
	dirs := map[string]FileMode{
		MemoryDir:   MemoryDirMode,
		DocsDir:     DocsDirMode,
		ActivityDir: ActivityDirMode,
		ReposDir:    ReposDirMode,
		ConfigDir:   ConfigDirMode,
		SkillsDir:   SkillsDirMode,
		SessionsDir: SessionsDirMode,
		TMPDir:      TMPDirMode,
	}

	for name, mode := range dirs {
		if err := ensureFolderPlaceHolder(r, name, mode); err != nil {
			return err
		}
	}

	// Create a config Seed
	fileSingatures := []fileSignature{
		newFileSingature(ActivityConfigFilePath, activityConfigDoc, ActivityConfigFileMode),
		newFileSingature(MCPConfigFilePath, mcpConfigDoc, MCPConfigFileMode),
		newFileSingature(ModelsConfigFilePath, modelsConfigDoc, ModelsConfigFileMode),
		newFileSingature(ProfileConfigFilePath, profileConfigDoc, ProfileConfigFileMode),
		newFileSingature(TasksConfigFilePath, taskConfigDoc, TasksConfigFileMode),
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
		if err := r.RemoveAll(e.dst); err != nil {
			return err
		}
		if err := os.CopyFS(filepath.Join(r.rootDir, e.dst), e.fs); err != nil {
			return err
		}
		subRoot, err := r.root.OpenRoot(e.dst)
		if err != nil {
			return err
		}
		if err := recursiveChmod(subRoot, ModeFileRX); err != nil {
			return err
		}
	}

	return nil
}

func (r *fileStorage) Chmod(name string, mode FileMode) error {
	unlock := r.flock.Lock(name)
	defer unlock()

	return r.root.Chmod(name, mode)
}

func (r *fileStorage) Chown(name string, uid, gid int) error {
	unlock := r.flock.Lock(name)
	defer unlock()

	return r.root.Chown(name, uid, gid)
}

func (r *fileStorage) Chtimes(name string, atime, mtime time.Time) error {
	unlock := r.flock.Lock(name)
	defer unlock()

	return r.root.Chtimes(name, atime, mtime)
}

func (r *fileStorage) Close() error {
	return r.root.Close()
}

func (r *fileStorage) Create(name string) (*File, error) {
	unlock := r.flock.Lock(name)
	defer unlock()

	f, err := r.root.Create(name)
	if err != nil {
		return nil, err
	}

	return &File{unlockFunc: unlock, File: f}, nil
}

func (r *fileStorage) FS() fs.FS {
	return r.root.FS()
}

func (r *fileStorage) Lchown(name string, uid, gid int) error {
	unlock := r.flock.Lock(name)
	defer unlock()

	return r.root.Lchown(name, uid, gid)
}

func (r *fileStorage) Link(oldname, newname string) error {
	unlockOld := r.flock.Lock(oldname)
	defer unlockOld()

	unlockNew := r.flock.Lock(newname)
	defer unlockNew()

	return r.root.Link(oldname, newname)
}

func (r *fileStorage) Lstat(name string) (FileInfo, error) {
	unlock := r.flock.Lock(name)
	defer unlock()

	return r.root.Lstat(name)
}

func (r *fileStorage) Mkdir(name string, perm FileMode) error {
	unlock := r.flock.Lock(name)
	defer unlock()

	return r.root.Mkdir(name, perm)
}

func (r *fileStorage) MkdirAll(name string, perm FileMode) error {
	unlock := r.flock.Lock(name)
	defer unlock()

	return r.root.MkdirAll(name, perm)
}

func (r *fileStorage) Name() string {
	return r.root.Name()
}

func (r *fileStorage) Open(name string) (*File, error) {
	unlock := r.flock.Lock(name)

	f, err := r.root.Open(name)
	if err != nil {
		unlock()
		return nil, err
	}

	return &File{unlockFunc: unlock, File: f}, nil
}

func (r *fileStorage) OpenFile(name string, flag int, perm FileMode) (*File, error) {
	unlock := r.flock.Lock(name)

	f, err := r.root.OpenFile(name, flag, perm)
	if err != nil {
		unlock()
		return nil, err
	}

	return &File{unlockFunc: unlock, File: f}, nil
}

func (r *fileStorage) ReadFile(name string) ([]byte, error) {
	unlock := r.flock.Lock(name)
	defer unlock()

	return r.root.ReadFile(name)
}

func (r *fileStorage) Readlink(name string) (string, error) {
	unlock := r.flock.Lock(name)
	defer unlock()

	return r.root.Readlink(name)
}

func (r *fileStorage) Remove(name string) error {
	unlock := r.flock.Lock(name)
	defer unlock()

	return r.root.Remove(name)
}

func (r *fileStorage) RemoveAll(name string) error {
	unlock := r.flock.Lock(name)
	defer unlock()

	return r.root.RemoveAll(name)
}

func (r *fileStorage) Rename(oldname, newname string) error {
	unlockOld := r.flock.Lock(oldname)
	defer unlockOld()

	unlockNew := r.flock.Lock(newname)
	defer unlockNew()

	return r.root.Rename(oldname, newname)
}

func (r *fileStorage) Stat(name string) (FileInfo, error) {
	unlock := r.flock.Lock(name)
	defer unlock()

	return r.root.Stat(name)
}

func (r *fileStorage) Symlink(oldname, newname string) error {
	unlockOld := r.flock.Lock(oldname)
	defer unlockOld()

	unlockNew := r.flock.Lock(newname)
	defer unlockNew()

	return r.root.Symlink(oldname, newname)
}

func (r *fileStorage) WriteFile(name string, data []byte, perm FileMode) error {
	unlock := r.flock.Lock(name)
	defer unlock()

	return r.root.WriteFile(name, data, perm)
}

func ensureFilePlaceholder(
	root FileStorage,
	pathToFile string,
	defaultEntry []byte,
	mode FileMode,
) error {
	if _, err := root.Stat(pathToFile); err != nil {
		// if is non exist then return else mkdir
		if !errors.Is(err, fs.ErrNotExist) {
			return err
		}
		if err := root.WriteFile(pathToFile, defaultEntry, mode); err != nil {
			return err
		}
	}
	return root.Chmod(pathToFile, mode)
}

func ensureFolderPlaceHolder(
	root FileStorage,
	pathToFolder string,
	mode FileMode,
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
	Mode       FileMode
}

func newFileSingature(p, c string, m FileMode) fileSignature { //nolint: unparam // for explicit is required
	return fileSignature{
		Path:       p,
		DocComment: c,
		Mode:       m,
	}
}

// recursiveChmod.
// Do not set mode without r and x.
// mode applys only for files. Dirs recieve 0o755
func recursiveChmod(r *os.Root, filemode FileMode) error {
	return fs.WalkDir(r.FS(), ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}

		if d.IsDir() {
			return r.Chmod(p, ModeDirPerm)
		}

		return r.Chmod(p, filemode)
	})
}
