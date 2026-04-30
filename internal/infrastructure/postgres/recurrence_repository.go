package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	taskdomain "example.com/taskservice/internal/domain/task"
	"example.com/taskservice/internal/pkg/db"
)

type RecurrenceRepository struct{}

func NewRecurrenceRepository() *RecurrenceRepository {
	return &RecurrenceRepository{}
}

func (r *RecurrenceRepository) Create(ctx context.Context, db db.DBTX, rule *taskdomain.RecurrenceRule) (*taskdomain.RecurrenceRule, error) {
	const op = "postgres.RecurrenceRepository.Create"
	const query = `
		INSERT INTO recurrence_rules (task_id, rule_type, params, start_date, end_date, created_at)
		VALUES ($1, $2, $3, $4, $5, $6)
		RETURNING id, task_id, rule_type, params, start_date, end_date, created_at
	`

	paramsJSON, err := json.Marshal(rule.Params)
	if err != nil {
		return nil, fmt.Errorf("%s: marshal params: %w", op, err)
	}

	row := db.QueryRow(ctx, query, rule.TaskID, rule.RuleType, json.RawMessage(paramsJSON), rule.StartDate, rule.EndDate, rule.CreatedAt)
	created, err := scanRecurrenceRule(row)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", op, err)
	}

	return created, nil
}

func (r *RecurrenceRepository) FindByTaskID(ctx context.Context, db db.DBTX, taskID int64) (*taskdomain.RecurrenceRule, error) {
	const op = "postgres.RecurrenceRepository.FindByTaskID"
	const query = `
		SELECT id, task_id, rule_type, params, start_date, end_date, created_at
		FROM recurrence_rules
		WHERE task_id = $1
	`

	row := db.QueryRow(ctx, query, taskID)
	found, err := scanRecurrenceRule(row)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil
		}

		return nil, fmt.Errorf("%s: %w", op, err)
	}

	return found, nil
}

func (r *RecurrenceRepository) DeleteByTaskID(ctx context.Context, db db.DBTX, taskID int64) error {
	const op = "postgres.RecurrenceRepository.DeleteByTaskID"
	const query = `DELETE FROM recurrence_rules WHERE task_id = $1`

	result, err := db.Exec(ctx, query, taskID)
	if err != nil {
		return fmt.Errorf("%s: %w", op, err)
	}

	_ = result.RowsAffected() // DELETE idempotent

	return nil
}

type recurrenceRuleScanner interface {
	Scan(dest ...any) error
}

func scanRecurrenceRule(scanner recurrenceRuleScanner) (*taskdomain.RecurrenceRule, error) {
	const op = "postgres.scanRecurrenceRule"
	var rule taskdomain.RecurrenceRule

	if err := scanner.Scan(
		&rule.ID,
		&rule.TaskID,
		&rule.RuleType,
		&rule.Params,
		&rule.StartDate,
		&rule.EndDate,
		&rule.CreatedAt,
	); err != nil {
		return nil, fmt.Errorf("%s: %w", op, err)
	}

	return &rule, nil
}
