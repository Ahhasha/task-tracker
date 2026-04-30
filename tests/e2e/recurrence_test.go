package e2e_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/modules/postgres"
	"github.com/testcontainers/testcontainers-go/wait"

	infrapostgres "example.com/taskservice/internal/infrastructure/postgres"
	transporthttp "example.com/taskservice/internal/transport/http"
	swaggerdocs "example.com/taskservice/internal/transport/http/docs"
	httphandlers "example.com/taskservice/internal/transport/http/handlers"
	"example.com/taskservice/internal/usecase/task"
)

func TestRecurrenceE2E(t *testing.T) {
	if testing.Short() {
		t.Skip("skip e2e test in short mode")
	}

	ctx := context.Background()

	pgContainer, err := postgres.RunContainer(ctx,
		testcontainers.WithImage("postgres:16-alpine"),
		postgres.WithDatabase("taskservice"),
		postgres.WithUsername("postgres"),
		postgres.WithPassword("postgres"),
		testcontainers.WithWaitStrategy(
			wait.ForLog("database system is ready to accept connections").
				WithOccurrence(2).
				WithStartupTimeout(120*time.Second),
		),
	)
	require.NoError(t, err)
	t.Cleanup(func() { _ = pgContainer.Terminate(ctx) })

	connStr, err := pgContainer.ConnectionString(ctx, "sslmode=disable")
	require.NoError(t, err)

	pool, err := pgxpool.New(ctx, connStr)
	require.NoError(t, err)
	t.Cleanup(func() { pool.Close() })

	runMigrations(t, ctx, pool)

	txManager := infrapostgres.NewTxManager(pool)
	taskRepo := infrapostgres.NewTaskRepository()
	recurrenceRepo := infrapostgres.NewRecurrenceRepository()
	taskUsecase := task.NewTaskService(taskRepo, recurrenceRepo, txManager, pool)
	taskHandler := httphandlers.NewTaskHandler(taskUsecase)
	docsHandler, err := swaggerdocs.NewHandler()
	require.NoError(t, err)
	router := transporthttp.NewRouter(taskHandler, docsHandler, slog.Default())

	_, baseURL := startTestServer(t, router)

	cleanDB := func() {
		_, err := pool.Exec(ctx, "TRUNCATE TABLE recurrence_rules, tasks RESTART IDENTITY CASCADE")
		require.NoError(t, err)
	}

	today := time.Now().UTC().Truncate(24 * time.Hour)

	t.Run("every_n_days interval 2", func(t *testing.T) {
		cleanDB()
		startDate := today.AddDate(0, 0, 1)

		taskID := createTask(t, baseURL, fmt.Sprintf(`{
			"title": "Every 2 days",
			"status": "new",
			"recurrence": {
				"rule_type": "every_n_days",
				"params": { "interval_days": 2 },
				"start_date": "%s"
			}
		}`, startDate.Format("2006-01-02")))
		from := startDate
		to := startDate.AddDate(0, 0, 9)

		upcoming := getUpcoming(t, baseURL, from, to)
		require.Len(t, upcoming, 5, "expected 5 occurrences in 9-day window with interval=2")

		expectedDateStrs := make(map[string]bool)
		for i := 0; i < 5; i++ {
			d := startDate.AddDate(0, 0, i*2)
			expectedDateStrs[d.Format(time.RFC3339)] = true
		}

		for _, u := range upcoming {
			dateStr := u["due_date"].(string)
			assert.True(t, expectedDateStrs[dateStr], "unexpected date %s", dateStr)
			delete(expectedDateStrs, dateStr)
		}
		assert.Empty(t, expectedDateStrs, "not all expected dates were found")

		occurrences := getOccurrences(t, baseURL, taskID)
		assert.GreaterOrEqual(t, len(occurrences), 5)
	})

	t.Run("monthly_day with boundary skip", func(t *testing.T) {
		cleanDB()
		startDate := today.AddDate(0, 0, 1)
		taskID := createTask(t, baseURL, fmt.Sprintf(`{
			"title": "Monthly 28th",
			"status": "new",
			"recurrence": {
				"rule_type": "monthly_day",
				"params": { "day_of_month": 28 },
				"start_date": "%s"
			}
		}`, startDate.Format("2006-01-02")))

		from := startDate
		to := startDate.AddDate(0, 2, 0) // 2 months window

		upcoming := getUpcoming(t, baseURL, from, to)
		require.GreaterOrEqual(t, len(upcoming), 2, "expected monthly occurrences")

		dueRaw := upcoming[0]["due_date"].(string)
		due, err := time.Parse(time.RFC3339, dueRaw)
		require.NoError(t, err)
		assert.Equal(t, 28, due.Day())

		occurrences := getOccurrences(t, baseURL, taskID)
		assert.Greater(t, len(occurrences), 0)
	})

	t.Run("specific_dates returns exact dates", func(t *testing.T) {
		cleanDB()
		startDate := today.AddDate(0, 0, 1)

		date1 := startDate.Format(time.RFC3339)
		date2 := startDate.AddDate(0, 0, 5).Format(time.RFC3339)
		date3 := startDate.AddDate(0, 0, 10).Format(time.RFC3339)

		taskID := createTask(t, baseURL, fmt.Sprintf(`{
			"title": "Specific dates",
			"status": "new",
			"recurrence": {
				"rule_type": "specific_dates",
				"params": { "dates": ["%s", "%s", "%s"] },
				"start_date": "%s"
			}
		}`, date1, date2, date3, startDate.Format("2006-01-02")))

		from := startDate
		to := startDate.AddDate(0, 0, 11)

		upcoming := getUpcoming(t, baseURL, from, to)
		require.Len(t, upcoming, 3, "should have exactly 3 specific dates")

		for _, u := range upcoming {
			ds := u["due_date"].(string)
			assert.True(t, ds == date1 || ds == date2 || ds == date3,
				"unexpected date %s", ds)
		}

		occurrences := getOccurrences(t, baseURL, taskID)
		assert.GreaterOrEqual(t, len(occurrences), 3)
	})

	t.Run("upcoming sorts by due_date", func(t *testing.T) {
		cleanDB()
		startDate := today.AddDate(0, 0, 1)

		createTask(t, baseURL, fmt.Sprintf(`{
			"title": "Every 3 days",
			"status": "new",
			"recurrence": {
				"rule_type": "every_n_days",
				"params": { "interval_days": 3 },
				"start_date": "%s"
			}
		}`, startDate.Format("2006-01-02")))

		createTask(t, baseURL, fmt.Sprintf(`{
			"title": "Every 2 days",
			"status": "new",
			"recurrence": {
				"rule_type": "every_n_days",
				"params": { "interval_days": 2 },
				"start_date": "%s"
			}
		}`, startDate.Format("2006-01-02")))

		from := startDate
		to := startDate.AddDate(0, 0, 8)

		upcoming := getUpcoming(t, baseURL, from, to)
		for i := 1; i < len(upcoming); i++ {
			d1, _ := time.Parse(time.RFC3339, upcoming[i-1]["due_date"].(string))
			d2, _ := time.Parse(time.RFC3339, upcoming[i]["due_date"].(string))
			assert.False(t, d2.Before(d1), "dates must be sorted ascending")
		}
	})

	t.Run("no recurrence returns empty occurrences", func(t *testing.T) {
		cleanDB()
		taskID := createTask(t, baseURL, `{"title":"Simple","status":"new"}`)

		var result []interface{}
		url := fmt.Sprintf("%s/api/v1/tasks/%d/occurrences", baseURL, taskID)
		resp := doRequest(t, http.MethodGet, url, "")
		require.Equal(t, http.StatusOK, resp.StatusCode)
		decodeBody(t, resp, &result)
		assert.Empty(t, result)
	})

	t.Run("odd_even parity filter", func(t *testing.T) {
		cleanDB()
		startDate := today.AddDate(0, 0, 1)

		createTask(t, baseURL, fmt.Sprintf(`{
			"title": "Odd days",
			"status": "new",
			"recurrence": {
				"rule_type": "odd_even",
				"params": { "parity": "odd" },
				"start_date": "%s"
			}
		}`, startDate.Format("2006-01-02")))

		from := startDate
		to := startDate.AddDate(0, 0, 7)

		upcoming := getUpcoming(t, baseURL, from, to)
		for _, u := range upcoming {
			dueRaw := u["due_date"].(string)
			due, _ := time.Parse(time.RFC3339, dueRaw)
			assert.Equal(t, 1, due.Day()%2, "expected odd day, got %d", due.Day())
		}
	})
}

func createTask(t *testing.T, baseURL, body string) int64 {
	t.Helper()
	resp := doRequest(t, http.MethodPost, baseURL+"/api/v1/tasks", body)
	if resp.StatusCode != http.StatusCreated {
		var errBody map[string]interface{}
		json.NewDecoder(resp.Body).Decode(&errBody)
		t.Logf("create task failed: status=%d body=%v", resp.StatusCode, errBody)
	}
	require.Equal(t, http.StatusCreated, resp.StatusCode)
	var result map[string]interface{}
	decodeBody(t, resp, &result)
	return int64(result["id"].(float64))
}

func getUpcoming(t *testing.T, baseURL string, from, to time.Time) []map[string]interface{} {
	t.Helper()
	url := fmt.Sprintf("%s/api/v1/tasks/upcoming?from=%s&to=%s",
		baseURL, from.Format(time.RFC3339), to.Format(time.RFC3339))
	resp := doRequest(t, http.MethodGet, url, "")
	require.Equal(t, http.StatusOK, resp.StatusCode)
	var result []map[string]interface{}
	decodeBody(t, resp, &result)
	return result
}

func getOccurrences(t *testing.T, baseURL string, taskID int64) []string {
	t.Helper()
	url := fmt.Sprintf("%s/api/v1/tasks/%d/occurrences", baseURL, taskID)
	resp := doRequest(t, http.MethodGet, url, "")
	require.Equal(t, http.StatusOK, resp.StatusCode)
	var result []string
	decodeBody(t, resp, &result)
	return result
}

func startTestServer(t *testing.T, handler http.Handler) (*http.Server, string) {
	t.Helper()
	listener, err := net.Listen("tcp", ":0")
	require.NoError(t, err)
	port := listener.Addr().(*net.TCPAddr).Port

	server := &http.Server{Handler: handler}
	go func() {
		_ = server.Serve(listener)
	}()
	t.Cleanup(func() { _ = server.Close() })

	return server, fmt.Sprintf("http://localhost:%d", port)
}

func doRequest(t *testing.T, method, url, body string) *http.Response {
	t.Helper()
	var req *http.Request
	var err error
	if body != "" {
		req, err = http.NewRequest(method, url, bytes.NewReader([]byte(body)))
		require.NoError(t, err)
		req.Header.Set("Content-Type", "application/json")
	} else {
		req, err = http.NewRequest(method, url, nil)
		require.NoError(t, err)
	}

	client := &http.Client{Timeout: 10 * time.Second}
	resp, err := client.Do(req)
	require.NoError(t, err)
	t.Cleanup(func() { resp.Body.Close() })
	return resp
}

func decodeBody(t *testing.T, resp *http.Response, dst interface{}) {
	t.Helper()
	require.NoError(t, json.NewDecoder(resp.Body).Decode(dst))
}

func runMigrations(t *testing.T, ctx context.Context, pool *pgxpool.Pool) {
	t.Helper()

	candidates := []string{
		filepath.Join("..", "..", "internal", "infrastructure", "postgres", "migrations"),
		filepath.Join("..", "internal", "infrastructure", "postgres", "migrations"),
		filepath.Join("internal", "infrastructure", "postgres", "migrations"),
	}

	var migDir string
	for _, c := range candidates {
		abs := filepath.Join(c)
		if info, err := os.Stat(abs); err == nil && info.IsDir() {
			migDir = abs
			break
		}
	}
	require.NotEmpty(t, migDir, "migrations directory not found")

	entries, err := os.ReadDir(migDir)
	require.NoError(t, err)

	sort.Slice(entries, func(i, j int) bool {
		return entries[i].Name() < entries[j].Name()
	})

	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".up.sql") {
			continue
		}
		path := filepath.Join(migDir, e.Name())
		sql, err := os.ReadFile(path)
		require.NoError(t, err)
		_, err = pool.Exec(ctx, string(sql))
		require.NoError(t, err, "migration %s failed", path)
	}

	t.Log("migrations applied")
}
