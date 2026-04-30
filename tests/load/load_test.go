package load_test

import (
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
	"github.com/stretchr/testify/require"
	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/modules/postgres"
	"github.com/testcontainers/testcontainers-go/wait"
	vegeta "github.com/tsenart/vegeta/v12/lib"

	infrapostgres "example.com/taskservice/internal/infrastructure/postgres"
	transporthttp "example.com/taskservice/internal/transport/http"
	swaggerdocs "example.com/taskservice/internal/transport/http/docs"
	httphandlers "example.com/taskservice/internal/transport/http/handlers"
	"example.com/taskservice/internal/usecase/task"
)

func TestLoad(t *testing.T) {
	if testing.Short() {
		t.Skip("skip load test in short mode")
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
	defer pgContainer.Terminate(ctx)

	connStr, err := pgContainer.ConnectionString(ctx, "sslmode=disable")
	require.NoError(t, err)

	pool, err := pgxpool.New(ctx, connStr)
	require.NoError(t, err)
	defer pool.Close()

	runMigrations(t, ctx, pool)

	txManager := infrapostgres.NewTxManager(pool)
	taskRepo := infrapostgres.NewTaskRepository()
	recurrenceRepo := infrapostgres.NewRecurrenceRepository()
	taskUsecase := task.NewTaskService(taskRepo, recurrenceRepo, txManager, pool)
	taskHandler := httphandlers.NewTaskHandler(taskUsecase)
	docsHandler, err := swaggerdocs.NewHandler()
	require.NoError(t, err)
	router := transporthttp.NewRouter(taskHandler, docsHandler, slog.Default())

	listener, err := net.Listen("tcp", ":0")
	require.NoError(t, err)
	port := listener.Addr().(*net.TCPAddr).Port

	server := &http.Server{Handler: router}
	go func() { _ = server.Serve(listener) }()
	defer server.Close()

	baseURL := fmt.Sprintf("http://localhost:%d", port)

	t.Run("create tasks", func(t *testing.T) {
		body, _ := json.Marshal(map[string]string{
			"title": "load test task",
			"status": "new",
		})

		targeter := vegeta.NewStaticTargeter(vegeta.Target{
			Method: "POST",
			URL:    baseURL + "/api/v1/tasks",
			Body:   body,
			Header: http.Header{"Content-Type": []string{"application/json"}},
		})
		attacker := vegeta.NewAttacker()

		var metrics vegeta.Metrics
		for res := range attacker.Attack(targeter, vegeta.Rate{Freq: 50, Per: time.Second}, 5*time.Second, "create") {
			metrics.Add(res)
		}
		metrics.Close()

		t.Logf("create tasks — rate: %.0f/s, latency p50: %s, p95: %s, p99: %s, errors: %.1f%%",
			metrics.Rate, metrics.Latencies.P50, metrics.Latencies.P95, metrics.Latencies.P99, metrics.Success*100)
		require.GreaterOrEqual(t, metrics.Success, 0.99, "success rate should be >= 99%%")

		var taskID int64
		{
			today := time.Now().UTC().Truncate(24 * time.Hour)
			startDate := today.AddDate(0, 0, 1)
			createBody := fmt.Sprintf(`{"title":"ref task","status":"new","recurrence":{"rule_type":"every_n_days","params":{"interval_days":2},"start_date":"%s"}}`, startDate.Format("2006-01-02"))

			resp, err := http.Post(baseURL+"/api/v1/tasks", "application/json", strings.NewReader(createBody))
			require.NoError(t, err)
			var result map[string]interface{}
			json.NewDecoder(resp.Body).Decode(&result)
			resp.Body.Close()
			taskID = int64(result["id"].(float64))
		}

		t.Run("list tasks", func(t *testing.T) {
			targeter := vegeta.NewStaticTargeter(vegeta.Target{
				Method: "GET",
				URL:    baseURL + "/api/v1/tasks",
			})
			attacker := vegeta.NewAttacker()
			var metrics vegeta.Metrics
			for res := range attacker.Attack(targeter, vegeta.Rate{Freq: 30, Per: time.Second}, 3*time.Second, "list") {
				metrics.Add(res)
			}
			metrics.Close()
			t.Logf("list tasks — rate: %.0f/s, p50: %s, p95: %s, p99: %s, errors: %.1f%%",
				metrics.Rate, metrics.Latencies.P50, metrics.Latencies.P95, metrics.Latencies.P99, metrics.Success*100)
			require.GreaterOrEqual(t, metrics.Success, 0.99)
		})

		t.Run("get by id", func(t *testing.T) {
			url := fmt.Sprintf("%s/api/v1/tasks/%d", baseURL, taskID)
			targeter := vegeta.NewStaticTargeter(vegeta.Target{
				Method: "GET",
				URL:    url,
			})
			attacker := vegeta.NewAttacker()
			var metrics vegeta.Metrics
			for res := range attacker.Attack(targeter, vegeta.Rate{Freq: 30, Per: time.Second}, 3*time.Second, "get-by-id") {
				metrics.Add(res)
			}
			metrics.Close()
			t.Logf("get by id — rate: %.0f/s, p50: %s, p95: %s, p99: %s, errors: %.1f%%",
				metrics.Rate, metrics.Latencies.P50, metrics.Latencies.P95, metrics.Latencies.P99, metrics.Success*100)
			require.GreaterOrEqual(t, metrics.Success, 0.99)
		})

		t.Run("get occurrences", func(t *testing.T) {
			url := fmt.Sprintf("%s/api/v1/tasks/%d/occurrences", baseURL, taskID)
			targeter := vegeta.NewStaticTargeter(vegeta.Target{
				Method: "GET",
				URL:    url,
			})
			attacker := vegeta.NewAttacker()
			var metrics vegeta.Metrics
			for res := range attacker.Attack(targeter, vegeta.Rate{Freq: 20, Per: time.Second}, 3*time.Second, "occurrences") {
				metrics.Add(res)
			}
			metrics.Close()
			t.Logf("get occurrences — rate: %.0f/s, p50: %s, p95: %s, p99: %s, errors: %.1f%%",
				metrics.Rate, metrics.Latencies.P50, metrics.Latencies.P95, metrics.Latencies.P99, metrics.Success*100)
			require.GreaterOrEqual(t, metrics.Success, 0.99)
		})

		t.Run("get upcoming", func(t *testing.T) {
			now := time.Now().UTC()
			url := fmt.Sprintf("%s/api/v1/tasks/upcoming?from=%s&to=%s",
				baseURL, now.Format(time.RFC3339), now.AddDate(0, 0, 30).Format(time.RFC3339))
			targeter := vegeta.NewStaticTargeter(vegeta.Target{
				Method: "GET",
				URL:    url,
			})
			attacker := vegeta.NewAttacker()
			var metrics vegeta.Metrics
			for res := range attacker.Attack(targeter, vegeta.Rate{Freq: 20, Per: time.Second}, 3*time.Second, "upcoming") {
				metrics.Add(res)
			}
			metrics.Close()
			t.Logf("get upcoming — rate: %.0f/s, p50: %s, p95: %s, p99: %s, errors: %.1f%%",
				metrics.Rate, metrics.Latencies.P50, metrics.Latencies.P95, metrics.Latencies.P99, metrics.Success*100)
			require.GreaterOrEqual(t, metrics.Success, 0.99)
		})

		t.Run("update task", func(t *testing.T) {
			body, _ := json.Marshal(map[string]string{
				"title": "updated load test",
				"status": "done",
			})
			url := fmt.Sprintf("%s/api/v1/tasks/%d", baseURL, taskID)
			targeter := vegeta.NewStaticTargeter(vegeta.Target{
				Method: "PUT",
				URL:    url,
				Body:   body,
				Header: http.Header{"Content-Type": []string{"application/json"}},
			})
			attacker := vegeta.NewAttacker()
			var metrics vegeta.Metrics
			for res := range attacker.Attack(targeter, vegeta.Rate{Freq: 20, Per: time.Second}, 3*time.Second, "update") {
				metrics.Add(res)
			}
			metrics.Close()
			t.Logf("update task — rate: %.0f/s, p50: %s, p95: %s, p99: %s, errors: %.1f%%",
				metrics.Rate, metrics.Latencies.P50, metrics.Latencies.P95, metrics.Latencies.P99, metrics.Success*100)
			require.GreaterOrEqual(t, metrics.Success, 0.99)
		})

		t.Run("delete task", func(t *testing.T) {
			url := fmt.Sprintf("%s/api/v1/tasks/%d", baseURL, taskID)
			targeter := vegeta.NewStaticTargeter(vegeta.Target{
				Method: "DELETE",
				URL:    url,
			})
			attacker := vegeta.NewAttacker()
			var metrics vegeta.Metrics
			for res := range attacker.Attack(targeter, vegeta.Rate{Freq: 20, Per: time.Second}, 3*time.Second, "delete") {
				metrics.Add(res)
			}
			metrics.Close()
			t.Logf("delete task — rate: %.0f/s, p50: %s, p95: %s, p99: %s, errors: %.1f%%",
				metrics.Rate, metrics.Latencies.P50, metrics.Latencies.P95, metrics.Latencies.P99, metrics.Success*100)
			require.GreaterOrEqual(t, metrics.Success, 0.99)
		})
	})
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
