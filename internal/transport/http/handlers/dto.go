package handlers

import (
	"fmt"
	"strings"
	"time"

	taskdomain "example.com/taskservice/internal/domain/task"
	pkgErrors "example.com/taskservice/internal/pkg/apperrors"
	"example.com/taskservice/internal/usecase/task"
)

type RecurrenceRequest struct {
	RuleType  string                 `json:"rule_type"`
	Params    map[string]interface{} `json:"params"`
	StartDate string                 `json:"start_date"`
	EndDate   string                 `json:"end_date,omitempty"`
}

type CreateTaskRequest struct {
	Title       string             `json:"title"`
	Description string             `json:"description"`
	Status      taskdomain.Status  `json:"status"`
	Recurrence  *RecurrenceRequest `json:"recurrence,omitempty"`
}

func (r *CreateTaskRequest) ValidateCreate() error {
	r.Title = strings.TrimSpace(r.Title)
	r.Description = strings.TrimSpace(r.Description)

	if r.Title == "" {
		return fmt.Errorf("%w: title is required", pkgErrors.ErrInvalidInput)
	}

	if r.Status == "" {
		r.Status = taskdomain.StatusNew
	}

	if !r.Status.Valid() {
		return fmt.Errorf("%w: invalid status", pkgErrors.ErrInvalidInput)
	}

	return nil
}

type UpdateTaskRequest struct {
	Title       string            `json:"title"`
	Description string            `json:"description"`
	Status      taskdomain.Status `json:"status"`
}

func (r *UpdateTaskRequest) ValidateUpdate() error {
	r.Title = strings.TrimSpace(r.Title)
	r.Description = strings.TrimSpace(r.Description)

	if r.Title == "" {
		return fmt.Errorf("%w: title is required", pkgErrors.ErrInvalidInput)
	}

	if !r.Status.Valid() {
		return fmt.Errorf("%w: invalid status", pkgErrors.ErrInvalidInput)
	}

	return nil
}

type TaskResponse struct {
	ID          int64             `json:"id"`
	Title       string            `json:"title"`
	Description string            `json:"description"`
	Status      taskdomain.Status `json:"status"`
	CreatedAt   time.Time         `json:"created_at"`
	UpdatedAt   time.Time         `json:"updated_at"`
}

func NewTaskResponse(task *taskdomain.Task) TaskResponse {
	return TaskResponse{
		ID:          task.ID,
		Title:       task.Title,
		Description: task.Description,
		Status:      task.Status,
		CreatedAt:   task.CreatedAt,
		UpdatedAt:   task.UpdatedAt,
	}
}

func CreateRecurrenceFromRequest(req RecurrenceRequest, taskID int64) *taskdomain.RecurrenceRule {
	startDate, _ := time.Parse("2006-01-02", req.StartDate)

	var endDate *time.Time
	if req.EndDate != "" {
		parsed, _ := time.Parse("2006-01-02", req.EndDate)
		endDate = &parsed
	}

	params := taskdomain.JSONB(req.Params)

	return &taskdomain.RecurrenceRule{
		TaskID:    taskID,
		RuleType:  req.RuleType,
		Params:    params,
		StartDate: startDate,
		EndDate:   endDate,
	}
}

func CreateTaskFromRequest(req CreateTaskRequest) *taskdomain.Task {
	return &taskdomain.Task{
		Title:       req.Title,
		Description: req.Description,
		Status:      req.Status,
	}
}

func UpdateTaskFromRequest(id int64, req UpdateTaskRequest) *taskdomain.Task {
	return &taskdomain.Task{
		ID:          id,
		Title:       req.Title,
		Description: req.Description,
		Status:      req.Status,
	}
}

type UpcomingTaskResponse struct {
	Task    TaskResponse `json:"task"`
	DueDate time.Time    `json:"due_date"`
}

func NewUpcomingTaskResponse(ut task.UpcomingTask) UpcomingTaskResponse {
	return UpcomingTaskResponse{
		Task:    NewTaskResponse(ut.Task),
		DueDate: ut.DueDate,
	}
}
