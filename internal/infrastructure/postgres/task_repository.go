package postgres

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	taskdomain "example.com/taskservice/internal/domain/task"
	"example.com/taskservice/internal/pkg/db"
	pkgErrors "example.com/taskservice/internal/pkg/apperrors"
)

type Repository struct{}

func NewTaskRepository() *Repository {
	return &Repository{}
}

func (r *Repository) Create(ctx context.Context, db db.DBTX, task *taskdomain.Task) (*taskdomain.Task, error) {
	const op = "task_repository.Repository.Create"
	const query = `
		INSERT INTO tasks (title, description, status, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5)
		RETURNING id, title, description, status, created_at, updated_at
	`

	row := db.QueryRow(ctx, query, task.Title, task.Description, task.Status, task.CreatedAt, task.UpdatedAt)
	created, err := scanTask(row)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", op, err)
	}

	return created, nil
}

func (r *Repository) GetByID(ctx context.Context, db db.DBTX, id int64) (*taskdomain.Task, error) {
	const op = "task_repository.Repository.GetByID"
	const query = `
		SELECT id, title, description, status, created_at, updated_at
		FROM tasks
		WHERE id = $1
	`

	row := db.QueryRow(ctx, query, id)
	found, err := scanTask(row)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, fmt.Errorf("%s: %w", op, pkgErrors.ErrNotFound)
		}

		return nil, fmt.Errorf("%s: %w", op, err)
	}

	return found, nil
}

func (r *Repository) Update(ctx context.Context, db db.DBTX, task *taskdomain.Task) (*taskdomain.Task, error) {
	const op = "task_repository.Repository.Update"
	const query = `
		UPDATE tasks
		SET title = $1,
			description = $2,
			status = $3,
			updated_at = $4
		WHERE id = $5
		RETURNING id, title, description, status, created_at, updated_at
	`

	row := db.QueryRow(ctx, query, task.Title, task.Description, task.Status, task.UpdatedAt, task.ID)
	updated, err := scanTask(row)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, fmt.Errorf("%s: %w", op, pkgErrors.ErrNotFound)
		}

		return nil, fmt.Errorf("%s: %w", op, err)
	}

	return updated, nil
}

func (r *Repository) Delete(ctx context.Context, db db.DBTX, id int64) error {
	const op = "task_repository.Repository.Delete"
	const query = `DELETE FROM tasks WHERE id = $1`

	result, err := db.Exec(ctx, query, id)
	if err != nil {
		return fmt.Errorf("%s: %w", op, err)
	}

	_ = result.RowsAffected() // DELETE idempotent — 204 даже если строк не было

	return nil
}

func (r *Repository) List(ctx context.Context, db db.DBTX) ([]taskdomain.Task, error) {
	const op = "task_repository.Repository.List"
	const query = `
		SELECT id, title, description, status, created_at, updated_at
		FROM tasks
		ORDER BY id DESC
	`

	rows, err := db.Query(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", op, err)
	}
	defer rows.Close()

	tasks := make([]taskdomain.Task, 0)
	for rows.Next() {
		task, err := scanTask(rows)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", op, err)
		}

		tasks = append(tasks, *task)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("%s: %w", op, err)
	}

	return tasks, nil
}

type taskScanner interface {
	Scan(dest ...any) error
}

func scanTask(scanner taskScanner) (*taskdomain.Task, error) {
	const op = "task_repository.scanTask"
	var (
		task   taskdomain.Task
		status string
	)

	if err := scanner.Scan(
		&task.ID,
		&task.Title,
		&task.Description,
		&status,
		&task.CreatedAt,
		&task.UpdatedAt,
	); err != nil {
		return nil, fmt.Errorf("%s: %w", op, err)
	}

	task.Status = taskdomain.Status(status)

	return &task, nil
}
