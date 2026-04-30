package task

import (
	"context"
	"fmt"
	"sort"
	"time"

	taskdomain "example.com/taskservice/internal/domain/task"
	"example.com/taskservice/internal/pkg/db"
	pkgErrors "example.com/taskservice/internal/pkg/apperrors"
)

type Service struct {
	repo           TaskRepository
	recurrenceRepo RecurrenceRepository
	txManager      TxManager
	db             db.DBTX
	now            func() time.Time
}

type UpcomingTask struct {
	Task    *taskdomain.Task `json:"task"`
	DueDate time.Time        `json:"due_date"`
}

func NewTaskService(repo TaskRepository, recurrenceRepo RecurrenceRepository, txManager TxManager, db db.DBTX) *Service {
	return &Service{
		repo:           repo,
		recurrenceRepo: recurrenceRepo,
		txManager:      txManager,
		db:             db,
		now:            func() time.Time { return time.Now().UTC() },
	}
}

func (s *Service) Create(ctx context.Context, task *taskdomain.Task, recurrence *taskdomain.RecurrenceRule) (*taskdomain.Task, error) {
	const op = "task.Service.Create"

	if task == nil {
		return nil, fmt.Errorf("%s: %w", op, pkgErrors.ErrInvalidInput)
	}

	now := s.now()
	task.CreatedAt = now
	task.UpdatedAt = now

	var created *taskdomain.Task
	err := s.txManager.Do(ctx, func(tx db.DBTX) error {
		var innerErr error
		created, innerErr = s.repo.Create(ctx, tx, task)
		if innerErr != nil {
			return innerErr
		}

		if recurrence != nil {
			recurrence.TaskID = created.ID
			recurrence.CreatedAt = now
			if _, innerErr = s.recurrenceRepo.Create(ctx, tx, recurrence); innerErr != nil {
				return innerErr
			}
		}

		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("%s: %w", op, err)
	}

	return created, nil
}

func (s *Service) GetByID(ctx context.Context, id int64) (*taskdomain.Task, error) {
	const op = "task.Service.GetByID"

	if id <= 0 {
		return nil, fmt.Errorf("%s: %w: id must be positive", op, pkgErrors.ErrInvalidInput)
	}

	found, err := s.repo.GetByID(ctx, s.db, id)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", op, err)
	}

	return found, nil
}

func (s *Service) Update(ctx context.Context, task *taskdomain.Task) (*taskdomain.Task, error) {
	const op = "task.Service.Update"

	if task == nil {
		return nil, fmt.Errorf("%s: %w", op, pkgErrors.ErrInvalidInput)
	}

	task.UpdatedAt = s.now()

	var updated *taskdomain.Task
	err := s.txManager.Do(ctx, func(tx db.DBTX) error {
		var innerErr error
		updated, innerErr = s.repo.Update(ctx, tx, task)
		return innerErr
	})
	if err != nil {
		return nil, fmt.Errorf("%s: %w", op, err)
	}

	return updated, nil
}

func (s *Service) Delete(ctx context.Context, id int64) error {
	const op = "task.Service.Delete"

	if id <= 0 {
		return fmt.Errorf("%s: %w: id must be positive", op, pkgErrors.ErrInvalidInput)
	}

	if err := s.txManager.Do(ctx, func(tx db.DBTX) error {
		return s.repo.Delete(ctx, tx, id)
	}); err != nil {
		return fmt.Errorf("%s: %w", op, err)
	}

	return nil
}

func (s *Service) List(ctx context.Context) ([]taskdomain.Task, error) {
	const op = "task.Service.List"

	tasks, err := s.repo.List(ctx, s.db)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", op, err)
	}

	return tasks, nil
}

func (s *Service) GetUpcomingTasks(ctx context.Context, from, to time.Time) ([]UpcomingTask, error) {
	const op = "task.Service.GetUpcomingTasks"

	tasks, err := s.repo.List(ctx, s.db)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", op, err)
	}

	var result []UpcomingTask

	for _, t := range tasks {
		rule, _ := s.recurrenceRepo.FindByTaskID(ctx, s.db, t.ID)
		if rule == nil {
			if t.DueDate != nil && (t.DueDate.After(from) || t.DueDate.Equal(from)) && (t.DueDate.Before(to) || t.DueDate.Equal(to)) {
				result = append(result, UpcomingTask{Task: &t, DueDate: *t.DueDate})
			}
			continue
		}

		dates := ComputeOccurrences(rule, from, to)
		for _, d := range dates {
			result = append(result, UpcomingTask{Task: &t, DueDate: d})
		}
	}

	sort.Slice(result, func(i, j int) bool {
		return result[i].DueDate.Before(result[j].DueDate)
	})

	return result, nil
}

func (s *Service) GetOccurrences(ctx context.Context, id int64) ([]time.Time, error) {
	const op = "task.Service.GetOccurrences"
	task, err := s.repo.GetByID(ctx, s.db, id)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", op, err)
	}
	rule, err := s.recurrenceRepo.FindByTaskID(ctx, s.db, task.ID)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", op, err)
	}
	if rule == nil {
		return []time.Time{}, nil
	}
	from := time.Now().UTC()
	if rule.StartDate.After(from) {
		from = rule.StartDate
	}
	to := from.AddDate(0, 6, 0)
	return ComputeOccurrences(rule, from, to), nil
}
