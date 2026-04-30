package postgres_test

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	taskdomain "example.com/taskservice/internal/domain/task"
	"example.com/taskservice/internal/infrastructure/postgres"
	pkgErrors "example.com/taskservice/internal/pkg/apperrors"
)

type stubRow struct {
	values []interface{}
	err    error
}

func (r *stubRow) Scan(dest ...interface{}) error {
	if r.err != nil {
		return r.err
	}
	for i, d := range dest {
		if i >= len(r.values) {
			break
		}
		switch v := d.(type) {
		case *int64:
			if val, ok := r.values[i].(int64); ok {
				*v = val
			}
		case *string:
			if val, ok := r.values[i].(string); ok {
				*v = val
			}
		case *time.Time:
			if val, ok := r.values[i].(time.Time); ok {
				*v = val
			}
		case **time.Time:
			if r.values[i] == nil {
				*v = nil
			} else if val, ok := r.values[i].(time.Time); ok {
				*v = &val
			}
		case *taskdomain.JSONB:
			if r.values[i] != nil {
				if val, ok := r.values[i].(taskdomain.JSONB); ok {
					*v = val
				}
			}
		case *taskdomain.Status:
			if val, ok := r.values[i].(string); ok {
				*v = taskdomain.Status(val)
			}
		}
	}
	return nil
}

type stubRows struct {
	rows   []*stubRow
	cursor int
	err    error
}

func (r *stubRows) Close()                         {}
func (r *stubRows) Err() error                     { return r.err }
func (r *stubRows) Scan(dest ...interface{}) error { return r.rows[r.cursor-1].Scan(dest...) }
func (r *stubRows) Next() bool {
	r.cursor++
	return r.cursor <= len(r.rows)
}
func (r *stubRows) CommandTag() pgconn.CommandTag                { return pgconn.CommandTag{} }
func (r *stubRows) FieldDescriptions() []pgconn.FieldDescription { return nil }
func (r *stubRows) Values() ([]interface{}, error)               { return nil, nil }
func (r *stubRows) RawValues() [][]byte                          { return nil }
func (r *stubRows) Conn() *pgx.Conn                              { return nil }

type stubDBTX struct {
	queryRowFn func(ctx context.Context, sql string, args ...interface{}) pgx.Row
	queryFn    func(ctx context.Context, sql string, args ...interface{}) (pgx.Rows, error)
	execFn     func(ctx context.Context, sql string, args ...interface{}) (pgconn.CommandTag, error)
}

func (db *stubDBTX) QueryRow(ctx context.Context, sql string, args ...interface{}) pgx.Row {
	if db.queryRowFn != nil {
		return db.queryRowFn(ctx, sql, args...)
	}
	return &stubRow{err: errors.New("unexpected QueryRow call")}
}

func (db *stubDBTX) Exec(ctx context.Context, sql string, args ...interface{}) (pgconn.CommandTag, error) {
	if db.execFn != nil {
		return db.execFn(ctx, sql, args...)
	}
	return pgconn.CommandTag{}, errors.New("unexpected Exec call")
}

func (db *stubDBTX) Query(ctx context.Context, sql string, args ...interface{}) (pgx.Rows, error) {
	if db.queryFn != nil {
		return db.queryFn(ctx, sql, args...)
	}
	return nil, errors.New("unexpected Query call")
}

func TestTaskRepository_Create_Success(t *testing.T) {
	now := time.Now().UTC()
	db := &stubDBTX{
		queryRowFn: func(_ context.Context, _ string, _ ...interface{}) pgx.Row {
			return &stubRow{
				values: []interface{}{int64(1), "test", "desc", "new", now, now},
			}
		},
	}

	r := &postgres.Repository{}
	task := &taskdomain.Task{Title: "test", Description: "desc", Status: taskdomain.StatusNew}
	created, err := r.Create(context.Background(), db, task)
	require.NoError(t, err)
	require.NotNil(t, created)
	assert.Equal(t, int64(1), created.ID)
	assert.Equal(t, "test", created.Title)
}

func TestTaskRepository_Create_Error(t *testing.T) {
	db := &stubDBTX{
		queryRowFn: func(_ context.Context, _ string, _ ...interface{}) pgx.Row {
			return &stubRow{err: errors.New("db error")}
		},
	}

	r := &postgres.Repository{}
	task := &taskdomain.Task{Title: "test"}
	created, err := r.Create(context.Background(), db, task)
	assert.Error(t, err)
	assert.Nil(t, created)
}

func TestTaskRepository_GetByID_Success(t *testing.T) {
	now := time.Now().UTC()
	db := &stubDBTX{
		queryRowFn: func(_ context.Context, _ string, args ...interface{}) pgx.Row {
			assert.Len(t, args, 1)
			assert.Equal(t, int64(42), args[0])
			return &stubRow{
				values: []interface{}{int64(42), "found", "details", "done", now, now},
			}
		},
	}

	r := &postgres.Repository{}
	task, err := r.GetByID(context.Background(), db, 42)
	require.NoError(t, err)
	require.NotNil(t, task)
	assert.Equal(t, int64(42), task.ID)
	assert.Equal(t, "done", string(task.Status))
}

func TestTaskRepository_GetByID_NotFound(t *testing.T) {
	db := &stubDBTX{
		queryRowFn: func(_ context.Context, _ string, _ ...interface{}) pgx.Row {
			return &stubRow{err: pgx.ErrNoRows}
		},
	}

	r := &postgres.Repository{}
	task, err := r.GetByID(context.Background(), db, 999)
	assert.Nil(t, task)
	assert.Error(t, err)
	assert.True(t, errors.Is(err, pkgErrors.ErrNotFound))
}

func TestTaskRepository_GetByID_ScanError(t *testing.T) {
	db := &stubDBTX{
		queryRowFn: func(_ context.Context, _ string, _ ...interface{}) pgx.Row {
			return &stubRow{err: errors.New("scan error")}
		},
	}

	r := &postgres.Repository{}
	task, err := r.GetByID(context.Background(), db, 1)
	assert.Error(t, err)
	assert.Nil(t, task)
	assert.False(t, errors.Is(err, pkgErrors.ErrNotFound))
}

func TestTaskRepository_Update_Success(t *testing.T) {
	now := time.Now().UTC()
	db := &stubDBTX{
		queryRowFn: func(_ context.Context, _ string, _ ...interface{}) pgx.Row {
			return &stubRow{
				values: []interface{}{int64(1), "updated", "new desc", "in_progress", now, now},
			}
		},
	}

	r := &postgres.Repository{}
	task := &taskdomain.Task{ID: 1, Title: "updated", Description: "new desc", Status: taskdomain.StatusInProgress}
	updated, err := r.Update(context.Background(), db, task)
	require.NoError(t, err)
	require.NotNil(t, updated)
	assert.Equal(t, "updated", updated.Title)
}

func TestTaskRepository_Update_NotFound(t *testing.T) {
	db := &stubDBTX{
		queryRowFn: func(_ context.Context, _ string, _ ...interface{}) pgx.Row {
			return &stubRow{err: pgx.ErrNoRows}
		},
	}

	r := &postgres.Repository{}
	task := &taskdomain.Task{ID: 999, Title: "gone"}
	updated, err := r.Update(context.Background(), db, task)
	assert.Nil(t, updated)
	assert.True(t, errors.Is(err, pkgErrors.ErrNotFound))
}

func TestTaskRepository_Update_Error(t *testing.T) {
	db := &stubDBTX{
		queryRowFn: func(_ context.Context, _ string, _ ...interface{}) pgx.Row {
			return &stubRow{err: errors.New("db error")}
		},
	}

	r := &postgres.Repository{}
	task := &taskdomain.Task{ID: 1, Title: "test"}
	updated, err := r.Update(context.Background(), db, task)
	assert.Nil(t, updated)
	assert.Error(t, err)
}

func TestTaskRepository_Delete_Success(t *testing.T) {
	db := &stubDBTX{
		execFn: func(_ context.Context, _ string, _ ...interface{}) (pgconn.CommandTag, error) {
			return pgconn.NewCommandTag("DELETE 1"), nil
		},
	}

	r := &postgres.Repository{}
	err := r.Delete(context.Background(), db, 1)
	assert.NoError(t, err)
}

func TestTaskRepository_Delete_NotFound(t *testing.T) {
	db := &stubDBTX{
		execFn: func(_ context.Context, _ string, _ ...interface{}) (pgconn.CommandTag, error) {
			return pgconn.NewCommandTag("DELETE 0"), nil
		},
	}

	r := &postgres.Repository{}
	err := r.Delete(context.Background(), db, 999)
	assert.NoError(t, err) // DELETE idempotent — 204 даже если строк не было
}

func TestTaskRepository_Delete_ExecError(t *testing.T) {
	db := &stubDBTX{
		execFn: func(_ context.Context, _ string, _ ...interface{}) (pgconn.CommandTag, error) {
			return pgconn.CommandTag{}, errors.New("exec error")
		},
	}

	r := &postgres.Repository{}
	err := r.Delete(context.Background(), db, 1)
	assert.Error(t, err)
}

func TestTaskRepository_List_Success(t *testing.T) {
	now := time.Now().UTC()
	db := &stubDBTX{
		queryFn: func(_ context.Context, _ string, _ ...interface{}) (pgx.Rows, error) {
			return &stubRows{
				rows: []*stubRow{
					{values: []interface{}{int64(1), "task a", "desc a", "new", now, now}},
					{values: []interface{}{int64(2), "task b", "desc b", "done", now, now}},
				},
			}, nil
		},
	}

	r := &postgres.Repository{}
	tasks, err := r.List(context.Background(), db)
	require.NoError(t, err)
	assert.Len(t, tasks, 2)
	assert.Equal(t, "task a", tasks[0].Title)
	assert.Equal(t, "task b", tasks[1].Title)
}

func TestTaskRepository_List_QueryError(t *testing.T) {
	db := &stubDBTX{
		queryFn: func(_ context.Context, _ string, _ ...interface{}) (pgx.Rows, error) {
			return nil, errors.New("query error")
		},
	}

	r := &postgres.Repository{}
	tasks, err := r.List(context.Background(), db)
	assert.Error(t, err)
	assert.Nil(t, tasks)
}

func TestTaskRepository_List_ScanError(t *testing.T) {
	db := &stubDBTX{
		queryFn: func(_ context.Context, _ string, _ ...interface{}) (pgx.Rows, error) {
			return &stubRows{
				rows: []*stubRow{
					{err: errors.New("scan error")},
				},
			}, nil
		},
	}

	r := &postgres.Repository{}
	tasks, err := r.List(context.Background(), db)
	assert.Error(t, err)
	assert.Nil(t, tasks)
}

func TestTaskRepository_List_RowsErr(t *testing.T) {
	db := &stubDBTX{
		queryFn: func(_ context.Context, _ string, _ ...interface{}) (pgx.Rows, error) {
			return &stubRows{
				rows: []*stubRow{
					{values: []interface{}{int64(1), "t", "d", "new", time.Now().UTC(), time.Now().UTC()}},
				},
				err: errors.New("rows iteration error"),
			}, nil
		},
	}

	r := &postgres.Repository{}
	tasks, err := r.List(context.Background(), db)
	assert.Error(t, err)
	assert.Nil(t, tasks)
}

func TestRecurrenceRepository_Create_Success(t *testing.T) {
	now := time.Now().UTC()
	db := &stubDBTX{
		queryRowFn: func(_ context.Context, _ string, _ ...interface{}) pgx.Row {
			return &stubRow{
				values: []interface{}{
					int64(1), int64(42), "every_n_days",
					taskdomain.JSONB{"interval_days": float64(3)},
					time.Now().UTC(), nil, now,
				},
			}
		},
	}

	r := &postgres.RecurrenceRepository{}
	rule := &taskdomain.RecurrenceRule{
		TaskID: 42, RuleType: "every_n_days",
		Params: taskdomain.JSONB{"interval_days": float64(3)},
	}
	created, err := r.Create(context.Background(), db, rule)
	require.NoError(t, err)
	require.NotNil(t, created)
	assert.Equal(t, int64(1), created.ID)
	assert.Equal(t, int64(42), created.TaskID)
}

func TestRecurrenceRepository_Create_Error(t *testing.T) {
	db := &stubDBTX{
		queryRowFn: func(_ context.Context, _ string, _ ...interface{}) pgx.Row {
			return &stubRow{err: errors.New("db error")}
		},
	}

	r := &postgres.RecurrenceRepository{}
	rule := &taskdomain.RecurrenceRule{TaskID: 1, RuleType: "every_n_days"}
	created, err := r.Create(context.Background(), db, rule)
	assert.Error(t, err)
	assert.Nil(t, created)
}

func TestRecurrenceRepository_FindByTaskID_Success(t *testing.T) {
	now := time.Now().UTC()
	startDate := time.Date(2026, 5, 1, 0, 0, 0, 0, time.UTC)
	db := &stubDBTX{
		queryRowFn: func(_ context.Context, _ string, _ ...interface{}) pgx.Row {
			return &stubRow{
				values: []interface{}{
					int64(1), int64(42), "monthly_day",
					taskdomain.JSONB{"day_of_month": float64(15)},
					startDate, nil, now,
				},
			}
		},
	}

	r := &postgres.RecurrenceRepository{}
	rule, err := r.FindByTaskID(context.Background(), db, 42)
	require.NoError(t, err)
	require.NotNil(t, rule)
	assert.Equal(t, "monthly_day", rule.RuleType)
}

func TestRecurrenceRepository_FindByTaskID_NotFound(t *testing.T) {
	db := &stubDBTX{
		queryRowFn: func(_ context.Context, _ string, _ ...interface{}) pgx.Row {
			return &stubRow{err: pgx.ErrNoRows}
		},
	}

	r := &postgres.RecurrenceRepository{}
	rule, err := r.FindByTaskID(context.Background(), db, 999)
	require.NoError(t, err)
	assert.Nil(t, rule)
}

func TestRecurrenceRepository_FindByTaskID_Error(t *testing.T) {
	db := &stubDBTX{
		queryRowFn: func(_ context.Context, _ string, _ ...interface{}) pgx.Row {
			return &stubRow{err: errors.New("db error")}
		},
	}

	r := &postgres.RecurrenceRepository{}
	rule, err := r.FindByTaskID(context.Background(), db, 1)
	assert.Error(t, err)
	assert.Nil(t, rule)
}

func TestRecurrenceRepository_DeleteByTaskID_Success(t *testing.T) {
	db := &stubDBTX{
		execFn: func(_ context.Context, _ string, _ ...interface{}) (pgconn.CommandTag, error) {
			return pgconn.NewCommandTag(fmt.Sprintf("DELETE %d", 1)), nil
		},
	}

	r := &postgres.RecurrenceRepository{}
	err := r.DeleteByTaskID(context.Background(), db, 42)
	assert.NoError(t, err)
}

func TestRecurrenceRepository_DeleteByTaskID_NotFound(t *testing.T) {
	db := &stubDBTX{
		execFn: func(_ context.Context, _ string, _ ...interface{}) (pgconn.CommandTag, error) {
			return pgconn.NewCommandTag("DELETE 0"), nil
		},
	}

	r := &postgres.RecurrenceRepository{}
	err := r.DeleteByTaskID(context.Background(), db, 999)
	assert.NoError(t, err) // DELETE idempotent
}

func TestRecurrenceRepository_DeleteByTaskID_ExecError(t *testing.T) {
	db := &stubDBTX{
		execFn: func(_ context.Context, _ string, _ ...interface{}) (pgconn.CommandTag, error) {
			return pgconn.CommandTag{}, errors.New("exec error")
		},
	}

	r := &postgres.RecurrenceRepository{}
	err := r.DeleteByTaskID(context.Background(), db, 1)
	assert.Error(t, err)
}
