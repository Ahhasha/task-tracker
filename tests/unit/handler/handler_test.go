package handlers_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/mux"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	taskdomain "example.com/taskservice/internal/domain/task"
	pkgErrors "example.com/taskservice/internal/pkg/apperrors"
	"example.com/taskservice/internal/transport/http/handlers"
	"example.com/taskservice/internal/usecase/task/mocks"
)

func TestCreateTask_Success(t *testing.T) {
	usecase := mocks.NewUsecase(t)
	handler := handlers.NewTaskHandler(usecase)

	now := time.Now().UTC()
	expected := &taskdomain.Task{
		ID:          1,
		Title:       "test",
		Description: "desc",
		Status:      taskdomain.StatusNew,
		CreatedAt:   now,
		UpdatedAt:   now,
	}

	usecase.EXPECT().Create(mock.Anything, mock.Anything, mock.Anything).
		Return(expected, nil)

	body := `{"title":"test","description":"desc"}`
	req := httptest.NewRequest(http.MethodPost, "/api/v1/tasks", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()

	handler.Create(w, req)

	assert.Equal(t, http.StatusCreated, w.Code)

	var resp handlers.TaskResponse
	err := json.NewDecoder(w.Body).Decode(&resp)
	require.NoError(t, err)
	assert.Equal(t, int64(1), resp.ID)
	assert.Equal(t, "test", resp.Title)
}

func TestCreateTask_WithRecurrence(t *testing.T) {
	usecase := mocks.NewUsecase(t)
	handler := handlers.NewTaskHandler(usecase)

	now := time.Now().UTC()
	expected := &taskdomain.Task{
		ID:        2,
		Title:     "recurring task",
		Status:    taskdomain.StatusNew,
		CreatedAt: now,
		UpdatedAt: now,
	}

	usecase.EXPECT().Create(mock.Anything, mock.Anything, mock.Anything).
		Run(func(_ context.Context, task *taskdomain.Task, rule *taskdomain.RecurrenceRule) {
			assert.Equal(t, "recurring task", task.Title)
			assert.NotNil(t, rule)
			assert.Equal(t, "every_n_days", rule.RuleType)
		}).
		Return(expected, nil)

	body := `{"title":"recurring task","recurrence":{"rule_type":"every_n_days","params":{"interval_days":3},"start_date":"2026-05-01"}}`
	req := httptest.NewRequest(http.MethodPost, "/api/v1/tasks", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()

	handler.Create(w, req)

	assert.Equal(t, http.StatusCreated, w.Code)
}

func TestCreateTask_ValidationError(t *testing.T) {
	usecase := mocks.NewUsecase(t)
	handler := handlers.NewTaskHandler(usecase)

	body := `{"title":"","description":"desc"}`
	req := httptest.NewRequest(http.MethodPost, "/api/v1/tasks", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()

	handler.Create(w, req)

	assert.Equal(t, http.StatusBadRequest, w.Code)

	var errResp map[string]string
	json.NewDecoder(w.Body).Decode(&errResp)
	assert.Contains(t, errResp["error"], "title is required")
}

func TestCreateTask_BadJSON(t *testing.T) {
	usecase := mocks.NewUsecase(t)
	handler := handlers.NewTaskHandler(usecase)

	body := `{invalid json`
	req := httptest.NewRequest(http.MethodPost, "/api/v1/tasks", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()

	handler.Create(w, req)

	assert.Equal(t, http.StatusBadRequest, w.Code)
}

func TestCreateTask_UsecaseError(t *testing.T) {
	usecase := mocks.NewUsecase(t)
	handler := handlers.NewTaskHandler(usecase)

	usecase.EXPECT().Create(mock.Anything, mock.Anything, mock.Anything).
		Return(nil, pkgErrors.ErrInvalidInput)

	body := `{"title":"test"}`
	req := httptest.NewRequest(http.MethodPost, "/api/v1/tasks", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()

	handler.Create(w, req)

	assert.Equal(t, http.StatusBadRequest, w.Code)
}

func TestGetByID_Success(t *testing.T) {
	usecase := mocks.NewUsecase(t)
	handler := handlers.NewTaskHandler(usecase)

	expected := &taskdomain.Task{
		ID:    1,
		Title: "test task",
		Status: taskdomain.StatusNew,
	}

	usecase.EXPECT().GetByID(mock.Anything, int64(1)).
		Return(expected, nil)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/tasks/1", nil)
	req = mux.SetURLVars(req, map[string]string{"id": "1"})
	w := httptest.NewRecorder()

	handler.GetByID(w, req)

	assert.Equal(t, http.StatusOK, w.Code)

	var resp handlers.TaskResponse
	json.NewDecoder(w.Body).Decode(&resp)
	assert.Equal(t, int64(1), resp.ID)
	assert.Equal(t, "test task", resp.Title)
}

func TestGetByID_NotFound(t *testing.T) {
	usecase := mocks.NewUsecase(t)
	handler := handlers.NewTaskHandler(usecase)

	usecase.EXPECT().GetByID(mock.Anything, int64(999)).
		Return(nil, pkgErrors.ErrNotFound)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/tasks/999", nil)
	req = mux.SetURLVars(req, map[string]string{"id": "999"})
	w := httptest.NewRecorder()

	handler.GetByID(w, req)

	assert.Equal(t, http.StatusNotFound, w.Code)
}

func TestGetByID_InvalidID(t *testing.T) {
	handler := handlers.NewTaskHandler(mocks.NewUsecase(t))

	tests := []struct {
		name string
		id   string
	}{
		{"non-numeric", "abc"},
		{"negative", "-1"},
		{"zero", "0"},
		{"empty", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, "/api/v1/tasks/"+tt.id, nil)
			if tt.id != "" {
				req = mux.SetURLVars(req, map[string]string{"id": tt.id})
			}
			w := httptest.NewRecorder()
			handler.GetByID(w, req)
			assert.Equal(t, http.StatusBadRequest, w.Code)
		})
	}
}

func TestUpdate_Success(t *testing.T) {
	usecase := mocks.NewUsecase(t)
	handler := handlers.NewTaskHandler(usecase)

	expected := &taskdomain.Task{
		ID:    1,
		Title: "updated",
		Status: taskdomain.StatusInProgress,
	}

	usecase.EXPECT().Update(mock.Anything, mock.Anything).
		Return(expected, nil)

	body := `{"title":"updated","status":"in_progress"}`
	req := httptest.NewRequest(http.MethodPut, "/api/v1/tasks/1", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req = mux.SetURLVars(req, map[string]string{"id": "1"})
	w := httptest.NewRecorder()

	handler.Update(w, req)

	assert.Equal(t, http.StatusOK, w.Code)

	var resp handlers.TaskResponse
	json.NewDecoder(w.Body).Decode(&resp)
	assert.Equal(t, int64(1), resp.ID)
	assert.Equal(t, "updated", resp.Title)
}

func TestUpdate_ValidationError(t *testing.T) {
	handler := handlers.NewTaskHandler(mocks.NewUsecase(t))

	body := `{"title":"","status":"in_progress"}`
	req := httptest.NewRequest(http.MethodPut, "/api/v1/tasks/1", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req = mux.SetURLVars(req, map[string]string{"id": "1"})
	w := httptest.NewRecorder()

	handler.Update(w, req)

	assert.Equal(t, http.StatusBadRequest, w.Code)
}

func TestUpdate_UsecaseError(t *testing.T) {
	usecase := mocks.NewUsecase(t)
	handler := handlers.NewTaskHandler(usecase)

	usecase.EXPECT().Update(mock.Anything, mock.Anything).
		Return(nil, pkgErrors.ErrNotFound)

	body := `{"title":"test","status":"new"}`
	req := httptest.NewRequest(http.MethodPut, "/api/v1/tasks/1", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req = mux.SetURLVars(req, map[string]string{"id": "1"})
	w := httptest.NewRecorder()

	handler.Update(w, req)

	assert.Equal(t, http.StatusNotFound, w.Code)
}

func TestDelete_Success(t *testing.T) {
	usecase := mocks.NewUsecase(t)
	handler := handlers.NewTaskHandler(usecase)

	usecase.EXPECT().Delete(mock.Anything, int64(1)).
		Return(nil)

	req := httptest.NewRequest(http.MethodDelete, "/api/v1/tasks/1", nil)
	req = mux.SetURLVars(req, map[string]string{"id": "1"})
	w := httptest.NewRecorder()

	handler.Delete(w, req)

	assert.Equal(t, http.StatusNoContent, w.Code)
}

func TestDelete_Idempotent(t *testing.T) {
	usecase := mocks.NewUsecase(t)
	handler := handlers.NewTaskHandler(usecase)

	usecase.EXPECT().Delete(mock.Anything, int64(999)).
		Return(nil)

	req := httptest.NewRequest(http.MethodDelete, "/api/v1/tasks/999", nil)
	req = mux.SetURLVars(req, map[string]string{"id": "999"})
	w := httptest.NewRecorder()

	handler.Delete(w, req)

	assert.Equal(t, http.StatusNoContent, w.Code)
}

func TestList_Success(t *testing.T) {
	usecase := mocks.NewUsecase(t)
	handler := handlers.NewTaskHandler(usecase)

	expected := []taskdomain.Task{
		{ID: 1, Title: "task 1", Status: taskdomain.StatusNew},
		{ID: 2, Title: "task 2", Status: taskdomain.StatusDone},
	}

	usecase.EXPECT().List(mock.Anything).
		Return(expected, nil)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/tasks", nil)
	w := httptest.NewRecorder()

	handler.List(w, req)

	assert.Equal(t, http.StatusOK, w.Code)

	var resp []handlers.TaskResponse
	json.NewDecoder(w.Body).Decode(&resp)
	assert.Len(t, resp, 2)
	assert.Equal(t, "task 1", resp[0].Title)
}

func TestList_UsecaseError(t *testing.T) {
	usecase := mocks.NewUsecase(t)
	handler := handlers.NewTaskHandler(usecase)

	usecase.EXPECT().List(mock.Anything).
		Return(nil, errors.New("db error"))

	req := httptest.NewRequest(http.MethodGet, "/api/v1/tasks", nil)
	w := httptest.NewRecorder()

	handler.List(w, req)

	assert.Equal(t, http.StatusInternalServerError, w.Code)
}

func TestGetUpcoming_Success(t *testing.T) {
	usecase := mocks.NewUsecase(t)
	handler := handlers.NewTaskHandler(usecase)

	usecase.EXPECT().GetUpcomingTasks(mock.Anything, mock.Anything, mock.Anything).
		Return(nil, nil)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/tasks/upcoming", nil)
	w := httptest.NewRecorder()

	handler.GetUpcoming(w, req)

	assert.Equal(t, http.StatusOK, w.Code)
}

func TestGetUpcoming_WithParams(t *testing.T) {
	usecase := mocks.NewUsecase(t)
	handler := handlers.NewTaskHandler(usecase)

	usecase.EXPECT().GetUpcomingTasks(mock.Anything, mock.Anything, mock.Anything).
		Return(nil, nil)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/tasks/upcoming?from=2026-05-01T00:00:00Z&to=2026-06-01T00:00:00Z", nil)
	w := httptest.NewRecorder()

	handler.GetUpcoming(w, req)

	assert.Equal(t, http.StatusOK, w.Code)
}

func TestGetUpcoming_InvalidFrom(t *testing.T) {
	handler := handlers.NewTaskHandler(mocks.NewUsecase(t))

	req := httptest.NewRequest(http.MethodGet, "/api/v1/tasks/upcoming?from=invalid", nil)
	w := httptest.NewRecorder()

	handler.GetUpcoming(w, req)

	assert.Equal(t, http.StatusBadRequest, w.Code)
}

func TestGetUpcoming_InvalidTo(t *testing.T) {
	handler := handlers.NewTaskHandler(mocks.NewUsecase(t))

	req := httptest.NewRequest(http.MethodGet, "/api/v1/tasks/upcoming?to=invalid", nil)
	w := httptest.NewRecorder()

	handler.GetUpcoming(w, req)

	assert.Equal(t, http.StatusBadRequest, w.Code)
}

func TestGetUpcoming_UsecaseError(t *testing.T) {
	usecase := mocks.NewUsecase(t)
	handler := handlers.NewTaskHandler(usecase)

	usecase.EXPECT().GetUpcomingTasks(mock.Anything, mock.Anything, mock.Anything).
		Return(nil, errors.New("internal error"))

	req := httptest.NewRequest(http.MethodGet, "/api/v1/tasks/upcoming", nil)
	w := httptest.NewRecorder()

	handler.GetUpcoming(w, req)

	assert.Equal(t, http.StatusInternalServerError, w.Code)
}

func TestGetOccurrences_Success(t *testing.T) {
	usecase := mocks.NewUsecase(t)
	handler := handlers.NewTaskHandler(usecase)

	expected := []time.Time{time.Date(2026, 5, 3, 0, 0, 0, 0, time.UTC)}
	usecase.EXPECT().GetOccurrences(mock.Anything, int64(1)).
		Return(expected, nil)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/tasks/1/occurrences", nil)
	req = mux.SetURLVars(req, map[string]string{"id": "1"})
	w := httptest.NewRecorder()

	handler.GetOccurrences(w, req)

	assert.Equal(t, http.StatusOK, w.Code)
}

func TestGetOccurrences_NotFound(t *testing.T) {
	usecase := mocks.NewUsecase(t)
	handler := handlers.NewTaskHandler(usecase)

	usecase.EXPECT().GetOccurrences(mock.Anything, int64(999)).
		Return(nil, pkgErrors.ErrNotFound)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/tasks/999/occurrences", nil)
	req = mux.SetURLVars(req, map[string]string{"id": "999"})
	w := httptest.NewRecorder()

	handler.GetOccurrences(w, req)

	assert.Equal(t, http.StatusNotFound, w.Code)
}

func TestGetOccurrences_UsecaseError(t *testing.T) {
	usecase := mocks.NewUsecase(t)
	handler := handlers.NewTaskHandler(usecase)

	usecase.EXPECT().GetOccurrences(mock.Anything, int64(1)).
		Return(nil, errors.New("internal error"))

	req := httptest.NewRequest(http.MethodGet, "/api/v1/tasks/1/occurrences", nil)
	req = mux.SetURLVars(req, map[string]string{"id": "1"})
	w := httptest.NewRecorder()

	handler.GetOccurrences(w, req)

	assert.Equal(t, http.StatusInternalServerError, w.Code)
}

func TestCreateTask_MissingTitle(t *testing.T) {
	handler := handlers.NewTaskHandler(mocks.NewUsecase(t))

	tests := []struct {
		name string
		body string
	}{
		{"empty title", `{"title":""}`},
		{"whitespace title", `{"title":"   "}`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodPost, "/api/v1/tasks", bytes.NewReader([]byte(tt.body)))
			req.Header.Set("Content-Type", "application/json")
			w := httptest.NewRecorder()

			handler.Create(w, req)

			assert.Equal(t, http.StatusBadRequest, w.Code)
		})
	}
}

func TestCreateTask_InvalidStatus(t *testing.T) {
	handler := handlers.NewTaskHandler(mocks.NewUsecase(t))

	body := `{"title":"test","status":"invalid_status"}`
	req := httptest.NewRequest(http.MethodPost, "/api/v1/tasks", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()

	handler.Create(w, req)

	assert.Equal(t, http.StatusBadRequest, w.Code)
}

func TestUpdateTask_InvalidStatus(t *testing.T) {
	handler := handlers.NewTaskHandler(mocks.NewUsecase(t))

	body := `{"title":"test","status":"bogus"}`
	req := httptest.NewRequest(http.MethodPut, "/api/v1/tasks/1", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req = mux.SetURLVars(req, map[string]string{"id": "1"})
	w := httptest.NewRecorder()

	handler.Update(w, req)

	assert.Equal(t, http.StatusBadRequest, w.Code)
}

func TestUpdate_InvalidID(t *testing.T) {
	handler := handlers.NewTaskHandler(mocks.NewUsecase(t))

	body := `{"title":"test","status":"new"}`
	req := httptest.NewRequest(http.MethodPut, "/api/v1/tasks/abc", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req = mux.SetURLVars(req, map[string]string{"id": "abc"})
	w := httptest.NewRecorder()

	handler.Update(w, req)

	assert.Equal(t, http.StatusBadRequest, w.Code)
}

func TestDelete_InvalidID(t *testing.T) {
	handler := handlers.NewTaskHandler(mocks.NewUsecase(t))

	req := httptest.NewRequest(http.MethodDelete, "/api/v1/tasks/abc", nil)
	req = mux.SetURLVars(req, map[string]string{"id": "abc"})
	w := httptest.NewRecorder()

	handler.Delete(w, req)

	assert.Equal(t, http.StatusBadRequest, w.Code)
}

func TestDelete_UsecaseError(t *testing.T) {
	usecase := mocks.NewUsecase(t)
	handler := handlers.NewTaskHandler(usecase)

	usecase.EXPECT().Delete(mock.Anything, int64(1)).
		Return(errors.New("db error"))

	req := httptest.NewRequest(http.MethodDelete, "/api/v1/tasks/1", nil)
	req = mux.SetURLVars(req, map[string]string{"id": "1"})
	w := httptest.NewRecorder()

	handler.Delete(w, req)

	assert.Equal(t, http.StatusInternalServerError, w.Code)
}

func TestGetOccurrences_InvalidID(t *testing.T) {
	handler := handlers.NewTaskHandler(mocks.NewUsecase(t))

	req := httptest.NewRequest(http.MethodGet, "/api/v1/tasks/abc/occurrences", nil)
	req = mux.SetURLVars(req, map[string]string{"id": "abc"})
	w := httptest.NewRecorder()

	handler.GetOccurrences(w, req)

	assert.Equal(t, http.StatusBadRequest, w.Code)
}
