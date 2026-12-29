package api

import (
	"ard/internal/task"
	"errors"
	"net/http"
)

type taskHandler struct {
	taskSvc *task.Service
}

func (s *taskHandler) list(_ http.ResponseWriter, _ *http.Request) Response {
	tasks, err := s.taskSvc.List()
	if err != nil {
		return NewInternalError(err)
	}

	return NewJSONResponse(http.StatusOK, tasks)
}

func (s *taskHandler) add(_ http.ResponseWriter, r *http.Request) Response {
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

func (s *taskHandler) patch(_ http.ResponseWriter, r *http.Request) Response {
	taskName := r.PathValue("name")

	patchReq, err := decode[TaskPatchRequest](r)
	if err != nil {
		return NewBadRequest(err.Error())
	}

	if err := s.taskSvc.Patch(taskName, patchReq.toPatch()); err != nil {
		if errors.Is(err, task.ErrTaskNotExist) {
			return NewNotFound("task does not exist")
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

func (s *taskHandler) delete(_ http.ResponseWriter, r *http.Request) Response {
	taskName := r.PathValue("name")
	if err := s.taskSvc.Delete(taskName); err != nil {
		if errors.Is(err, task.ErrTaskNotExist) {
			return NewNotFound("task does not exist")
		}

		return NewInternalError(err)
	}
	return NewResponse(http.StatusOK)
}
