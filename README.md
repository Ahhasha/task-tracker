# Task Service

Сервис для управления задачами с HTTP API на Go.

## Требования

- Go `1.25+`
- Docker и Docker Compose (для e2e/load тестов)

## Быстрый запуск через Docker Compose

```bash
docker compose up --build
```

После запуска сервис будет доступен по адресу `http://localhost:8080`.

Если `postgres` уже запускался ранее со старой схемой, пересоздай volume:

```bash
docker compose down -v
docker compose up --build
```

Причина в том, что SQL-файл из `migrations/0001_create_tasks.up.sql` монтируется в `docker-entrypoint-initdb.d` и применяется только при инициализации пустого data volume.

## Swagger

Swagger UI:

```text
http://localhost:8080/swagger/
```

OpenAPI JSON:

```text
http://localhost:8080/swagger/openapi.json
```

## API

Базовый префикс API:

```text
/api/v1
```

## Маршруты

### Задачи

|  Метод  |          Путь        |                       Описание                     |
|---------|----------------------|----------------------------------------------------|
|  `POST` |   `/api/v1/tasks`    | Создать задачу (опционально с правилом повторения) |
|  `GET`  |   `/api/v1/tasks`    |                 Список всех задач                  |
|  `GET`  | `/api/v1/tasks/{id}` |               Получить задачу по ID                |
|  `PUT`  | `/api/v1/tasks/{id}` |                   Обновить задачу                  |
| `DELETE`| `/api/v1/tasks/{id}` |                    Удалить задачу                  |

### Повторения (Recurrence)

| Метод |               Путь                 |                           Описание                         |
|-------|------------------------------------|------------------------------------------------------------|
| `GET` | `/api/v1/tasks/upcoming?from=&to=` | Список вхождений recurring-задач в диапазоне дат (RFC3339) |
| `GET` |  `/api/v1/tasks/{id}/occurrences`  |   Ближайшие вхождения для конкретной задачи (6 месяцев)    |

### Recurrence rules

При создании задачи можно передать объект `recurrence`:

```json
{
  "title": "Daily standup",
  "status": "new",
  "recurrence": {
    "rule_type": "every_n_days",
    "params": { "interval_days": 1 },
    "start_date": "2026-05-01",
    "end_date": "2026-12-31"
  }
}
```

Поддерживаемые типы правил:

|    `rule_type`   |               `params`                  |           Описание             |
|------------------|-----------------------------------------|--------------------------------|
|  `every_n_days`  | `{ "interval_days": N }`                | Каждые N дней                  |
|  `monthly_day`   | `{ "day_of_month": D }`                 | Ежемесячно в D-й день          |
|  `specific_dates`| `{ "dates": ["2026-05-10T00:00:00Z"] }` | Конкретные даты (RFC3339)      |
|  `odd_even`      | `{ "parity": "odd" \| "even" }`         | По чётным/нечётным дням месяца |

Задачи с правилом повторения отображаются в `/tasks/upcoming` с рассчитанными датами выполнения и в `/tasks/{id}/occurrences`.

## Тестирование

### Unit-тесты

```bash
go test -count=1 ./tests/unit/...
```

|            Пакет        | Тестов |                Покрытие                 |
|-------------------------|--------|-----------------------------------------|
| `tests/unit/handler`    |   32   | ~100% хендлеров, ~71–100% DTO           |
| `tests/unit/repository` |   22   | 100% repository + recurrence_repository |

### E2E-тест (требуется Docker)

```bash
go test -count=1 -v ./tests/e2e/...
```

Поднимает postgres:16-alpine через testcontainers, запускает HTTP-сервер, тестирует recurrence endpoints.

### Нагрузочный тест (требуется Docker)

```bash
go test -count=1 -v ./tests/load/...
```

Использует vegeta v12 для стрельбы по всем endpoint'ам:

|              Endpoint       |RPS | Длительность | Допуск ошибок |
|-----------------------------|----|--------------|---------------|
| POST /tasks                 | 50 |       5s     | ≤1%           |
| GET /tasks                  | 30 |       3s     | ≤1%           |
| GET /tasks/{id}             | 30 |       3s     | ≤1%           |
| GET /tasks/{id}/occurrences | 20 |       3s     | ≤1%           |
| GET /tasks/upcoming         | 20 |       3s     | ≤1%           |
| PUT /tasks/{id}             | 20 |       3s     | ≤1%           |
| DELETE /tasks/{id}          | 20 |       3s     | ≤1%           |

