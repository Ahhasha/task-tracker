package task

import (
	"context"
	"time"

	"example.com/taskservice/internal/pkg/db"

	taskdomain "example.com/taskservice/internal/domain/task"
)

type TxManager interface {
	Do(ctx context.Context, fn func(db.DBTX) error) error
}

type RecurrenceRepository interface {
	Create(ctx context.Context, db db.DBTX, rule *taskdomain.RecurrenceRule) (*taskdomain.RecurrenceRule, error)
	FindByTaskID(ctx context.Context, db db.DBTX, taskID int64) (*taskdomain.RecurrenceRule, error)
	DeleteByTaskID(ctx context.Context, db db.DBTX, taskID int64) error
}

type TaskRepository interface {
	Create(ctx context.Context, db db.DBTX, task *taskdomain.Task) (*taskdomain.Task, error)
	GetByID(ctx context.Context, db db.DBTX, id int64) (*taskdomain.Task, error)
	Update(ctx context.Context, db db.DBTX, task *taskdomain.Task) (*taskdomain.Task, error)
	Delete(ctx context.Context, db db.DBTX, id int64) error
	List(ctx context.Context, db db.DBTX) ([]taskdomain.Task, error)
}

type Usecase interface {
	Create(ctx context.Context, task *taskdomain.Task, recurrence *taskdomain.RecurrenceRule) (*taskdomain.Task, error)
	GetByID(ctx context.Context, id int64) (*taskdomain.Task, error)
	Update(ctx context.Context, task *taskdomain.Task) (*taskdomain.Task, error)
	Delete(ctx context.Context, id int64) error
	List(ctx context.Context) ([]taskdomain.Task, error)
	GetUpcomingTasks(ctx context.Context, from, to time.Time) ([]UpcomingTask, error)
	GetOccurrences(ctx context.Context, id int64) ([]time.Time, error)
}
