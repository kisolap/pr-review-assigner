# PR Auto Reviewer

Микросервис на Go для автоматического назначения ревьюверов на Pull Request'ы внутри команды. Поддерживает создание/получение команд, включение/выключение пользователей, автоматическое назначение до 2 ревьюверов, переназначение ревьюверов, мердж PR (идемпотентно) и простой endpoint статистики.

---

## Кратко

* Язык: Go (>= 1.25)
* БД: PostgreSQL
* Запуск: `docker compose up --build` (порт сервиса: `8080`)
* Миграции: `internal/infrastructure/postgres/migrations/*.sql`

---

## Быстрый старт (Docker)

1. Убедитесь, что Docker запущен.
2. В корне проекта выполните:

```bash
docker compose up --build
```

3. Откройте `http://localhost:8080/healthz` — должен вернуть `ok`.

---

## Локальная сборка и запуск (без Docker)

1. Собрать бинарник:

```bash
go build -o pr-autoreviewer ./cmd/app
````

2. Запустить (предварительно убедитесь, что БД доступна и миграции применены):

```bash
DATABASE_URL="postgres://postgres:postgres@localhost:5432/pr_auto?sslmode=disable" ./pr-autoreviewer
```

---

## Где миграции

Миграции SQL лежат в:

```
internal/infrastructure/postgres/migrations/
```

При старте через `docker-compose` эти файлы монтируются в `/docker-entrypoint-initdb.d` контейнера Postgres и выполняются автоматически.

---

## API — примеры запросов (curl)

Сервис слушает `http://localhost:8080`.

1. Создать команду:

```bash
curl -s -X POST http://localhost:8080/team/add \
  -H "Content-Type: application/json" \
  -d '{
    "team_name": "backend",
    "members": [
      {"user_id":"u1","username":"Alice","is_active":true},
      {"user_id":"u2","username":"Bob","is_active":true}
    ]
  }' | jq
```

2. Получить команду:

```bash
curl -s "http://localhost:8080/team/get?team_name=backend" | jq
```

3. Деактивировать пользователя:

```bash
curl -s -X POST http://localhost:8080/users/setIsActive \
  -H "Content-Type: application/json" \
  -d '{"user_id":"u2","is_active":false}' | jq
```

4. Создать PR (назначение ревьюверов автоматически):

```bash
curl -s -X POST http://localhost:8080/pullRequest/create \
 -H "Content-Type: application/json" \
 -d '{"pull_request_id":"pr-1001","pull_request_name":"Add login","author_id":"u1"}' | jq
```

5. Merge PR:

```bash
curl -s -X POST http://localhost:8080/pullRequest/merge \
 -H "Content-Type: application/json" \
 -d '{"pull_request_id":"pr-1001"}' | jq
```

6. Переназначить ревьювера:

```bash
curl -s -X POST http://localhost:8080/pullRequest/reassign \
 -H "Content-Type: application/json" \
 -d '{"pull_request_id":"pr-1001","old_user_id":"u2"}' | jq
```

7. Получить PR'ы у ревьювера:

```bash
curl -s "http://localhost:8080/users/getReview?user_id=u2" | jq
```

8. Получить статистику:

```bash
curl -s "http://localhost:8080/pullRequest/stats" | jq
```

---

## Интеграционные тесты

Тесты используют Docker для поднятия временного контейнера Postgres (например, через `testcontainers` или `dockertest`). Для запуска:

```bash
go test ./... -v
# или, если вы хотите запускать только интеграционные тесты:
go test ./tests/integration -v
```
