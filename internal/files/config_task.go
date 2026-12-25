package files

import (
	"ard/internal/profile"
	"ard/internal/task"
	"fmt"
	"io/fs"
	"path/filepath"
	"sync"
)

const taskConfigDoc = //
`# Cron tasks config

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

const (
	TasksConfigFileName             = "tasks.toml"
	TasksConfigFileMode fs.FileMode = 0o755
)

var TasksConfigFilePath = filepath.Join( //nolint: gochecknoglobals // for os independet path
	ConfigDir,
	TasksConfigFileName,
)

type TasksConfigFileDTO map[string]*TaskConfigDTO

func (dto TasksConfigFileDTO) toConfig() map[string]task.Config {
	tasks := make(map[string]task.Config, len(dto))
	for k, v := range dto {
		tasks[k] = v.toConfig(k)
	}
	return tasks
}

type TaskConfigDTO struct {
	Description string       `toml:"description"`
	Recipients  []profile.ID `toml:"recipients"`
	Reglament   string       `toml:"schedule"`
	Oneshot     bool         `toml:"once"`
	Request     string       `toml:"request"     multiline:"true"`
}

func (dto *TaskConfigDTO) fromConfig(cfg task.Config) {
	dto.Description = cfg.Description
	dto.Recipients = cfg.Recipients
	dto.Reglament = cfg.Reglament
	dto.Oneshot = cfg.Oneshot
	dto.Request = cfg.Request
}

func (dto *TaskConfigDTO) toConfig(name string) task.Config {
	return task.Config{
		Name:        name,
		Description: dto.Description,
		Recipients:  dto.Recipients,
		Reglament:   dto.Reglament,
		Oneshot:     dto.Oneshot,
		Request:     dto.Request,
	}
}

var _ task.Repo = (*TaskConfigFile)(nil)

type TaskConfigFile struct {
	*ConfigFile[TasksConfigFileDTO]

	mu sync.RWMutex
}

func NewTaskConfigFile(storage *Storage) *TaskConfigFile {
	return &TaskConfigFile{
		ConfigFile: NewConfigFile[TasksConfigFileDTO](
			storage,
			TasksConfigFilePath,
			taskConfigDoc,
			TasksConfigFileMode,
		),
	}
}

// All implements task.Repo All recieve return all tasks config.
func (tf *TaskConfigFile) All() (map[string]task.Config, error) {
	tf.mu.RLock()
	defer tf.mu.RUnlock()

	dto, err := tf.LoadConfig()
	if err != nil {
		return nil, err
	}

	return dto.toConfig(), nil
}

// Get implements task.Repo Get recieve task config id and return it.
func (tf *TaskConfigFile) Get(id string) (task.Config, error) {
	tf.mu.RLock()
	defer tf.mu.RUnlock()

	dto, err := tf.LoadConfig()
	if err != nil {
		return task.Config{}, err
	}

	t, ok := dto[id]
	if !ok {
		return task.Config{}, fmt.Errorf("%s: %w", id, task.ErrTaskNotExist)
	}

	return t.toConfig(id), nil
}

// Save implements task.Repo Save recieve task config and save it in config file.
func (tf *TaskConfigFile) Save(t task.Config) error {
	tf.mu.Lock()
	defer tf.mu.Unlock()

	configData, err := tf.LoadConfig()
	if err != nil {
		return err
	}
	dto := &TaskConfigDTO{}
	dto.fromConfig(t)
	configData[t.Name] = dto

	return tf.SaveConfig(configData)
}

// Delete implements task.Repo Delete recieve id of task config and delete one
// return task.ErrTaskNotExist if task is not in config file.
func (tf *TaskConfigFile) Delete(id string) error {
	tf.mu.Lock()
	defer tf.mu.Unlock()

	tasks, err := tf.LoadConfig()
	if err != nil {
		return err
	}

	if _, ok := tasks[id]; !ok {
		return task.ErrTaskNotExist
	}

	delete(tasks, id)

	return tf.SaveConfig(tasks)
}
