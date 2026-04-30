# Session History

## Запрос 1: Обновить task_repository.go ports.go service.go и добавить импорты main.go для tx_manager.go

> Обновляй по одному файлу. Интерфейсы репозитория тоже перетащим на db database.DBTX

**Что сделано:**

- **task_repository.go** — заменил `pool *pgxpool.Pool` на `db database.DBTX`. Положил интерфейс `database.DBTX` в поле структуры репозитория. Конструктор принимает `database.DBTX`.

- **ports.go** — добавил интерфейс `TxManager` с методом `Do(ctx, fn func(database.DBTX) error) error`.

- **service.go** — добавил в `Service` поле `txManager TxManager` и фабрику `newRepo func(database.DBTX) Repository`. Create, Update, Delete обернул в `txManager.Do`, внутри создавая репозиторий через фабрику.

- **main.go** — импортировал `internal/database`, создал `database.NewTxManager(pool)`, передал фабрику в `NewService`.

**Проблема при сборке:** Репозиторий в `ports.go` уже ожидал `database.DBTX` как параметр каждого метода, а я сделал через поле структуры. Пришлось переделать архитектуру:

- **task_repository.go** — структура пустая, `New()` без аргументов, каждый метод принимает `database.DBTX` параметром.
- **service.go** — убрал `newRepo`, добавил поле `db database.DBTX` (пул для чтения). Create/Update/Delete через `txManager.Do(tx)`, GetByID/List через `s.db`.
- **main.go** — `postgresrepo.New()` без аргументов, `NewService(taskRepo, txManager, pool)`.

## Запрос 2: Добавить в service и handler трассировку ошибок через const op

**Что сделано:**

- **service.go** — каждый метод получил `const op = "task.Service.<Method>"`. Все `return err` обёрнуты в `fmt.Errorf("%s: %w", op, err)`.

- **task_handler.go** — добавлен `"fmt"` в импорты. Каждый метод получил `const op = "handlers.TaskHandler.<Method>"`. Ошибки decodeJSON — `"%s: decode json: %w"`, остальные — `"%s: %w"`.

## Запрос 3: Рефакторинг sentinel errors

> Нужно провести рефакторинг sentinel ошибок, создать папку internal/pkg/errors, добавить туда основные ошибки и ошибки разбросанные по проекту.
> В task_handler.go дописать функцию switch case с этими ошибками.

**Что сделано:**

- Создал `internal/pkg/errors/errors.go` с четырьмя sentinel-ошибками:
  - `ErrNotFound` (был в `internal/domain/task/errors.go`)
  - `ErrInvalidInput` (был в `internal/usecase/task/errors.go`)
  - `ErrInvalidID` (был inline в хендлере: `errors.New("invalid task id")`)
  - `ErrMissingID` (был inline в хендлере: `errors.New("missing task id")`)

- Удалил старые `internal/domain/task/errors.go` и `internal/usecase/task/errors.go`.

- `task_repository.go`: `taskdomain.ErrNotFound` → `pkgErrors.ErrNotFound`.

- `service.go`: `ErrInvalidInput` → `pkgErrors.ErrInvalidInput`.

- `task_handler.go`: inline `errors.New(...)` → `pkgErrors.ErrMissingID`/`ErrInvalidID`. `writeUsecaseError` переписан на switch: `ErrNotFound` → 404, `ErrInvalidInput`/`ErrInvalidID`/`ErrMissingID` → 400, default → 500.

## Запрос 4: Создать HISTORY.md

> создай файл HISTORY.md и экспортируй туда историю сессии.

- Создал этот файл.

## Запрос 5: Вынести response-функции в отдельный пакет

> Вынеси функции writeJSON, writeError, writeUsecaseError из task_handler.go в отдельный пакет internal/transport/http/response, чтобы они были доступны во всех хендлерах (включая будущий recurrence_handler). Обнови task_handler.go.

**Что сделано:**

- Создан `internal/transport/http/response/response.go` с тремя экспортируемыми функциями:
  - `JSON(w, status, payload)` — отправляет JSON-ответ
  - `Error(w, status, err)` — отправляет JSON-ошибку `{"error": "..."}`
  - `UsecaseError(w, err)` — маппинг sentinel-ошибок на HTTP-статусы (404/400/500)
- Из `task_handler.go` удалены `writeJSON`, `writeError`, `writeUsecaseError`
- Все вызовы заменены на `response.JSON`, `response.Error`, `response.UsecaseError`
- Локальная переменная `response` в методе `List` переименована в `resp` (чтобы не затенять импорт)

## Запрос 6: Вынести декодер в http/request

> Вынеси декодер в http/request

**Что сделано:**

- Создан `internal/transport/http/request/request.go` с функцией `DecodeJSON(r, dst)`.
- Из `task_handler.go` удалена `decodeJSON`, вызовы заменены на `request.DecodeJSON`.
- Удалён неиспользуемый импорт `"encoding/json"`.

## Запрос 7: Рефакторинг DTO — запросы, ответы, валидация, маппинг

> Давай переработаем dto.go и task_handler.go, разделим запросы, ответы, валидацию и маппинг. Уберём дублирование. Сделаем CreateTaskRequest и UpdateTaskRequest, для них сделаем отдельно валидацию. Добавим две функции преобразующие DTO в доменные модели.

**Что сделано:**

- **ports.go** — удалены `CreateInput`/`UpdateInput`. `Usecase.Create`/`Update` принимают `*taskdomain.Task` напрямую.

- **service.go** — `Create`/`Update` принимают `*taskdomain.Task`, только проставляют `CreatedAt`/`UpdatedAt` и оборачивают в транзакцию. Удалены `validateCreateInput`/`validateUpdateInput` и импорт `"strings"`.

- **dto.go** — переписан полностью:
  - `CreateTaskRequest` с `Validate()` (тримминг, title required, status default=StatusNew)
  - `UpdateTaskRequest` с `Validate()` (тримминг, title required, status valid)
  - `TaskResponse` с `NewTaskResponse(task)` конструктором
  - `CreateTaskFromRequest(req)` — маппер в `*taskdomain.Task`
  - `UpdateTaskFromRequest(id, req)` — маппер в `*taskdomain.Task`

- **task_handler.go** — заменены старые `taskMutationDTO`/`taskDTO`/`newTaskDTO` на новые типы. После декодинга вызывается `req.Validate()`, перед вызовом юзкейса — маппер.

## Запрос 8: Recurrence — репозиторий, порты, сервис, DTO, main

> Добавь файл recurrence_repo.go, реализуй в нём методы Create, FindByTaskID, DeleteByTaskID. Добавь интерфейс в ports.go. Расширяем CreateTaskRequest в DTO добавь Recurrence. Обновим service.go, чтобы добавить поле recurrenceRepo, изменим Create для приема правила и сохранения в транзакции. Обнови main.go.

**Что сделано:**
- `internal/infrastructure/postgres/recurrence_repository.go` — Create, FindByTaskID (nil если нет), DeleteByTaskID
- `ports.go` — интерфейс `RecurrenceRepository`, `Create` расширен до `(ctx, task, recurrence)`
- `dto.go` — `RecurrenceRequest`, поле `Recurrence` в `CreateTaskRequest`, маппер `CreateRecurrenceFromRequest`
- `service.go` — `recurrenceRepo` в структуре, `Create` сохраняет задачу и правило в одной транзакции
- `main.go` — `postgres.NewRecurrenceRepository()` передаётся в `NewTaskService`
- `recurrence_calculator.go` — `ComputeOccurrences` для всех типов правил
- `router.go` — роуты `/tasks/upcoming` и `/tasks/{id}/occurrences`
- Хендлеры `GetUpcoming`, `GetOccurrences`

## Запрос 9: OpenAPI и README

> Давай обновим openapi.json, добавим новые пути. Расширим README, сохраним/изменим то что дано и добавим описание новых фич.

**Что сделано:**
- `openapi.json` — добавлены `GET /tasks/upcoming`, `GET /tasks/{id}/occurrences`, схемы `RecurrenceRequest`, `RecurrenceRule`, `UpcomingTask`, поле `recurrence` в `CreateTaskRequest`
- `README.md` — таблицы маршрутов (задачи + повторения), документация rule_type/params, пример JSON

## Запрос 10: Unit-тесты (mockery, репозиторий, хендлер)

> Теперь необходимо покрыть юнит тестами репозиторий и хендлер, подставляя моки через mockery.

**Что сделано:**
- Установлен `github.com/vektra/mockery/v2`
- Сгенерированы моки: `TaskRepository`, `RecurrenceRepository`, `TxManager`, `Usecase`, `DBTX`
- Написаны тесты для `postgres/task_repository.go` и `postgres/recurrence_repository.go` (stub DBTX, все методы + error path)
- Написаны тесты для `handlers/task_handler.go` (мок Usecase, все endpoint'ы + validation + error path)
- Структура `tests/unit/handler/` и `tests/unit/repository/`

## Запрос 11: E2E-тест (testcontainers)

> Теперь нужен интеграционный e2e тест с правилами создания задачи every_n_days, monthly_day, specific_dates. Используй testcontainers.

**Что сделано:**
- `tests/e2e/recurrence_test.go` — postgres:16-alpine через testcontainers, полный стек приложения
- Тесты: every_n_days interval=2, monthly_day day=28, specific_dates, сортировка upcoming, no recurrence
- `cleanDB()` — TRUNCATE между субтестами для изоляции
- Исправлен `JSONB.Value()`/`Scan()` для совместимости с pgx v5 (возвращает строку, не []byte)
- Исправлен `recurrence_repository.go` — params передаются через `json.RawMessage`
- `Dockerfile` — обновлён `golang:1.23.0-alpine` → `golang:1.25-alpine` (требование testcontainers)

## Запрос 12: Нагрузочный тест (vegeta)

> Так теперь нужен нагрузочный тест vegeta

**Что сделано:**
- `tests/load/load_test.go` — testcontainers + vegeta v12 library
- 7 субтестов: create (50rps/5s), list (30/3), get-by-id (30/3), occurrences (20/3), upcoming (20/3), update (20/3), delete (20/3)
- Каждый логирует rate, p50/p95/p99 latency, error rate
- Ассерт: success rate >= 99%

