package handlers

import (
	"fmt"
	"net/http"
	"strconv"
	"time"

	"github.com/gorilla/mux"

	taskdomain "example.com/taskservice/internal/domain/task"
	pkgErrors "example.com/taskservice/internal/pkg/apperrors"
	"example.com/taskservice/internal/transport/http/request"
	"example.com/taskservice/internal/transport/http/response"
	taskusecase "example.com/taskservice/internal/usecase/task"
)

type TaskHandler struct {
	usecase taskusecase.Usecase
}

func NewTaskHandler(usecase taskusecase.Usecase) *TaskHandler {
	return &TaskHandler{usecase: usecase}
}

func (h *TaskHandler) Create(w http.ResponseWriter, r *http.Request) {
	const op = "handlers.TaskHandler.Create"

	var req CreateTaskRequest
	if err := request.DecodeJSON(r, &req); err != nil {
		response.Error(w, http.StatusBadRequest, fmt.Errorf("%s: decode json: %w", op, err))
		return
	}

	if err := req.ValidateCreate(); err != nil {
		response.Error(w, http.StatusBadRequest, fmt.Errorf("%s: validate: %w", op, err))
		return
	}

	task := CreateTaskFromRequest(req)
	var recurrence *taskdomain.RecurrenceRule
	if req.Recurrence != nil {
		recurrence = CreateRecurrenceFromRequest(*req.Recurrence, 0)
	}

	created, err := h.usecase.Create(r.Context(), task, recurrence)
	if err != nil {
		response.UsecaseError(w, fmt.Errorf("%s: %w", op, err))
		return
	}

	response.JSON(w, http.StatusCreated, NewTaskResponse(created))
}

func (h *TaskHandler) GetByID(w http.ResponseWriter, r *http.Request) {
	const op = "handlers.TaskHandler.GetByID"

	id, err := getIDFromRequest(r)
	if err != nil {
		response.Error(w, http.StatusBadRequest, fmt.Errorf("%s: %w", op, err))
		return
	}

	task, err := h.usecase.GetByID(r.Context(), id)
	if err != nil {
		response.UsecaseError(w, fmt.Errorf("%s: %w", op, err))
		return
	}

	response.JSON(w, http.StatusOK, NewTaskResponse(task))
}

func (h *TaskHandler) Update(w http.ResponseWriter, r *http.Request) {
	const op = "handlers.TaskHandler.Update"

	id, err := getIDFromRequest(r)
	if err != nil {
		response.Error(w, http.StatusBadRequest, fmt.Errorf("%s: %w", op, err))
		return
	}

	var req UpdateTaskRequest
	if err := request.DecodeJSON(r, &req); err != nil {
		response.Error(w, http.StatusBadRequest, fmt.Errorf("%s: decode json: %w", op, err))
		return
	}

	if err := req.ValidateUpdate(); err != nil {
		response.Error(w, http.StatusBadRequest, fmt.Errorf("%s: validate: %w", op, err))
		return
	}

	updated, err := h.usecase.Update(r.Context(), UpdateTaskFromRequest(id, req))
	if err != nil {
		response.UsecaseError(w, fmt.Errorf("%s: %w", op, err))
		return
	}

	response.JSON(w, http.StatusOK, NewTaskResponse(updated))
}

func (h *TaskHandler) Delete(w http.ResponseWriter, r *http.Request) {
	const op = "handlers.TaskHandler.Delete"

	id, err := getIDFromRequest(r)
	if err != nil {
		response.Error(w, http.StatusBadRequest, fmt.Errorf("%s: %w", op, err))
		return
	}

	if err := h.usecase.Delete(r.Context(), id); err != nil {
		response.UsecaseError(w, fmt.Errorf("%s: %w", op, err))
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

func (h *TaskHandler) List(w http.ResponseWriter, r *http.Request) {
	const op = "handlers.TaskHandler.List"

	tasks, err := h.usecase.List(r.Context())
	if err != nil {
		response.UsecaseError(w, fmt.Errorf("%s: %w", op, err))
		return
	}

	resp := make([]TaskResponse, 0, len(tasks))
	for i := range tasks {
		resp = append(resp, NewTaskResponse(&tasks[i]))
	}

	response.JSON(w, http.StatusOK, resp)
}

func (h *TaskHandler) GetUpcoming(w http.ResponseWriter, r *http.Request) {
	const op = "handlers.TaskHandler.GetUpcoming"

	fromStr := r.URL.Query().Get("from")
	toStr := r.URL.Query().Get("to")

	from, to := time.Now().UTC(), time.Now().UTC().AddDate(0, 0, 30)
	if fromStr != "" {
		var err error
		from, err = time.Parse(time.RFC3339, fromStr)
		if err != nil {
			response.Error(w, http.StatusBadRequest, fmt.Errorf("%s: invalid from date: %w", op, err))
			return
		}
	}
	if toStr != "" {
		var err error
		to, err = time.Parse(time.RFC3339, toStr)
		if err != nil {
			response.Error(w, http.StatusBadRequest, fmt.Errorf("%s: invalid to date: %w", op, err))
			return
		}
	}

	upcoming, err := h.usecase.GetUpcomingTasks(r.Context(), from, to)
	if err != nil {
		response.UsecaseError(w, fmt.Errorf("%s: %w", op, err))
		return
	}

	resp := make([]UpcomingTaskResponse, len(upcoming))
	for i, ut := range upcoming {
		resp[i] = NewUpcomingTaskResponse(ut)
	}
	response.JSON(w, http.StatusOK, resp)
}

func (h *TaskHandler) GetOccurrences(w http.ResponseWriter, r *http.Request) {
	const op = "handlers.TaskHandler.GetOccurrences"
	id, err := getIDFromRequest(r)
	if err != nil {
		response.Error(w, http.StatusBadRequest, fmt.Errorf("%s: %w", op, err))
		return
	}
	dates, err := h.usecase.GetOccurrences(r.Context(), id)
	if err != nil {
		response.UsecaseError(w, fmt.Errorf("%s: %w", op, err))
		return
	}
	response.JSON(w, http.StatusOK, dates)
}

func getIDFromRequest(r *http.Request) (int64, error) {
	rawID := mux.Vars(r)["id"]
	if rawID == "" {
		return 0, pkgErrors.ErrMissingID
	}

	id, err := strconv.ParseInt(rawID, 10, 64)
	if err != nil {
		return 0, pkgErrors.ErrInvalidID
	}

	if id <= 0 {
		return 0, pkgErrors.ErrInvalidID
	}

	return id, nil
}
