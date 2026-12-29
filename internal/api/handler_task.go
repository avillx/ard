package api

import (
	"ard/internal/task"
	"errors"
	"net/http"
)

// handler.
type taskHandler struct {
	taskSvc *task.Service
}

// GET /task.
func (s *taskHandler) List(_ http.ResponseWriter, _ *http.Request) Response {
	tasks, err := s.taskSvc.List()
	if err != nil {
		return NewInternalError(err)
	}

	return NewJSONResponse(http.StatusOK, tasks)
}

// POST /task/{name}.
func (s *taskHandler) Create(_ http.ResponseWriter, r *http.Request) Response {
	createReq, err := decodeValid[TaskCreateRequest](r)
	if err != nil {
		return NewBadRequest(err.Error())
	}

	if err := s.taskSvc.Add(createReq.toConfig()); err != nil {
		if errors.Is(err, task.ErrInvalidConfig) ||
			errors.Is(err, task.ErrProfileNotFound) ||
			errors.Is(err, task.ErrTaskExist) {
			return NewBadRequest(err.Error())
		}

		return NewInternalError(err)
	}

	return NewResponse(http.StatusOK)
}

// PATCH /task/{name}.
func (s *taskHandler) Patch(_ http.ResponseWriter, r *http.Request) Response {
	taskName := r.PathValue("name")

	patchReq, err := decode[TaskPatchRequest](r)
	if err != nil {
		return NewBadRequest(err.Error())
	}

	if err := s.taskSvc.Patch(taskName, patchReq.toPatch()); err != nil {
		if errors.Is(err, task.ErrTaskNotExist) {
			return NewNotFound("task is not exist")
		}

		if errors.Is(err, task.ErrInvalidConfig) ||
			errors.Is(err, task.ErrProfileNotFound) ||
			errors.Is(err, task.ErrTaskExist) {
			return NewBadRequest(err.Error())
		}

		return NewInternalError(err)
	}

	return NewResponse(http.StatusOK)
}

// DELETE /task/{name}.
func (s *taskHandler) Delete(_ http.ResponseWriter, r *http.Request) Response {
	taskName := r.PathValue("name")
	if err := s.taskSvc.Delete(taskName); err != nil {
		if errors.Is(err, task.ErrTaskNotExist) {
			return NewNotFound("task is not exist")
		}

		return NewInternalError(err)
	}
	return NewResponse(http.StatusOK)
}
