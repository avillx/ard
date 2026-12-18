package files

import (
	"ard/internal/profile"
	"ard/internal/sentinel"
	"ard/internal/task"
	"bytes"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"sync"

	"github.com/fsnotify/fsnotify"
	toml "github.com/pelletier/go-toml/v2"
)

const (
	TasksConfigFileMode = 0o755
	TasksConfigFile     = "tasks.toml"
	taskConfigDoc       = `# Cron tasks config

# Tasks are planned requests sent to agent recipients on a cron schedule.
# When a recipient receives a request, it works autonomously.

# Task example:

# unique task name
# [task_name]

# Short, one line description of task
# description="short task description"

# Agent recipients
# recipients=["agent_id1","agent_id2"]

# Cron schedule
# schedule="* * * * *"

# Active field defines the state
# * true - task enabled
# * false - task disabled
# active=true

# When once is true, the task will disappear after its first execution
# once=true

# Exhaustive request that the recipient will receive on schedule
# Prefer use multiline """...""" format over one line '...'
# request="""
# Use your skill /some/path
# do ...
# Confirm result
# """

# Do not touch this comment!
# After edit, ensure file consistency and comment integrity`
)

var TasksConfigFilePath = filepath.Join(ConfigDir, TasksConfigFile) //nolint: gochecknoglobals // for os independet path

type TaskFiles struct {
	mu      sync.RWMutex
	storage FileStorage
}

func NewTaskFiles(storage FileStorage) (*TaskFiles, error) {
	if err := ensureFilePlaceholder(
		storage,
		TasksConfigFilePath,
		[]byte(taskConfigDoc),
		TasksConfigFileMode,
	); err != nil {
		return nil, err
	}

	return &TaskFiles{
		storage: storage,
	}, nil
}

func (tf *TaskFiles) All() (map[string]task.Config, error) {
	tf.mu.RLock()
	defer tf.mu.RUnlock()

	return loadTasks(tf.storage)
}

func (tf *TaskFiles) Get(id string) (task.Config, error) {
	tf.mu.RLock()
	defer tf.mu.RUnlock()

	tasks, err := loadTasks(tf.storage)
	if err != nil {
		return task.Config{}, err
	}

	t, ok := tasks[id]
	if !ok {
		return task.Config{}, fmt.Errorf("%s: %w", id, task.ErrTaskNotExist)
	}

	return t, nil
}

func (tf *TaskFiles) Save(t task.Config) error {
	tf.mu.Lock()
	defer tf.mu.Unlock()

	tasks, err := loadTasks(tf.storage)
	if err != nil {
		return err
	}
	tasks[t.Name] = t

	return flushTasks(tf.storage, tasks)
}

func (tf *TaskFiles) Delete(id string) error {
	tf.mu.Lock()
	defer tf.mu.Unlock()

	tasks, err := loadTasks(tf.storage)
	if err != nil {
		return err
	}

	if _, ok := tasks[id]; !ok {
		return task.ErrTaskNotExist
	}

	delete(tasks, id)

	return flushTasks(tf.storage, tasks)
}

func loadTasks(storage FileStorage) (map[string]task.Config, error) {
	data, err := storage.ReadFile(TasksConfigFilePath)
	if err != nil {
		if os.IsNotExist(err) {
			return map[string]task.Config{}, nil
		}
		return nil, err
	}
	if len(data) == 0 {
		return map[string]task.Config{}, nil
	}

	return UnmarshalTasks(data)
}

func flushTasks(storage FileStorage, tasks map[string]task.Config) error {
	data, err := MarshalTasks(tasks)
	if err != nil {
		return err
	}
	return storage.WriteFile(TasksConfigFilePath, data, ModePerm)
}

type TaskDTO struct {
	Description string       `toml:"description"`
	Recipients  []profile.ID `toml:"recipients"`
	Reglament   string       `toml:"schedule"`
	Oneshot     bool         `toml:"once"`
	Request     string       `toml:"request"     multiline:"true"`
}

func UnmarshalTasks(data []byte) (map[string]task.Config, error) {
	var dtos map[string]TaskDTO
	if err := toml.Unmarshal(data, &dtos); err != nil {
		return nil, err
	}

	tasks := make(map[string]task.Config, len(dtos))
	for k, v := range dtos {
		tasks[k] = task.Config{
			Name:        k,
			Description: v.Description,
			Recipients:  v.Recipients,
			Reglament:   v.Reglament,
			Oneshot:     v.Oneshot,
			Request:     v.Request,
		}
	}

	return tasks, nil
}

func MarshalTasks(tasks map[string]task.Config) ([]byte, error) {
	dtos := map[string]TaskDTO{}

	for _, v := range tasks {
		dtos[v.Name] = TaskDTO{
			Description: v.Description,
			Recipients:  v.Recipients,
			Reglament:   v.Reglament,
			Oneshot:     v.Oneshot,
			Request:     v.Request,
		}
	}

	rawData, err := toml.Marshal(dtos)
	if err != nil {
		return nil, err
	}

	return bytes.Join(
		[][]byte{[]byte(taskConfigDoc), rawData},
		[]byte("\n\n"),
	), nil
}

func NewTasksReloader(tasksSvc *task.Service) sentinel.Action {
	return func(ctx context.Context, _ fsnotify.Event) error {
		return tasksSvc.Reload(ctx)
	}
}
