# TaskGo

Два Go-модуля для учёта расходов и бюджетов.

- **[Ledger](ledger/README.md)** содержит модели, бизнес-правила, реализацию хранения в PostgreSQL, кеш Redis и демонстрационную программу.
- **[Gateway](gateway/README.md)** предоставляет HTTP API на порту 8080. Модуль подключает Ledger через `replace ledger => ../ledger`.

```
HTTP → Gateway → app.Service → интерфейсы domain → repository/pg → PostgreSQL
                        └──→ интерфейс Cache → Redis
```

При старте Gateway вызывает `app.Open(ctx)`, регистрирует `defer closeFn()` и передаёт сервис в `api.NewRouterWithTimeout(svc, timeout)`. Сервис работает внутри процесса Gateway. PostgreSQL обязателен, Redis опционален. Миграции выполняются отдельно.

## Быстрый старт

Команды для Git Bash из корня репозитория (в PowerShell переменные задаются
через `$env:NAME = "..."`).

1. PostgreSQL и Redis в Docker:

   ```
   docker compose -f ledger/docker-compose.yml up -d --wait
   ```

2. Переменные окружения:

   ```
   export DATABASE_URL="postgres://postgres:postgres@localhost:5432/cashapp?sslmode=disable"
   export REDIS_ADDR=localhost:6379 REDIS_DB=0
   ```

3. Миграции (goose: `go install github.com/pressly/goose/v3/cmd/goose@latest`):

   ```
   goose -dir ./ledger/migrations postgres "$DATABASE_URL" up
   ```

   Откатить последнюю: `goose -dir ./ledger/migrations postgres "$DATABASE_URL" down`.

4. После успешного `goose up` можно запустить демо Ledger для загрузки бюджетов из JSON:

   ```
   cd ledger && go run .
   ```

5. Gateway из корня проекта и проверка из второго терминала:

   ```
   cd gateway && go run .
   curl http://localhost:8080/ping
   ```

Подробности, переменные окружения и примеры cURL (включая двойной запрос
`GET /api/reports/summary` для проверки кеша) — в README сервисов.

## Пакетный импорт

`POST /api/transactions/bulk?workers=4` принимает JSON-массив трат. У каждого элемента те же поля, что у `POST /api/transactions`. Параметр `workers` задаёт число параллельных обработчиков одного запроса. По умолчанию их 4, допустимы целые числа от 1 до 64.

Пример для Git Bash при отсутствии бюджета в категории `bus`

```sh
curl -i 'http://localhost:8080/api/transactions/bulk?workers=4' \
  -H 'Content-Type: application/json' \
  -d '[{"amount":10,"category":"bus","description":"ticket","date":"2025-03-02"},{"amount":-1,"category":"bus","date":"2025-03-02"}]'
```

Ответ `200 OK`

```json
{"accepted":1,"rejected":1,"errors":[{"index":1,"error":"transaction amount must be positive (at least 0.01)"}]}
```

Индексы в `errors` начинаются с нуля. Импорт сохраняет успешные записи независимо от отказов по другим элементам. [Подробнее о порядке обработки и отмене](gateway/README.md#пакетный-импорт).

## Таймауты запросов

По умолчанию Gateway даёт каждому запросу 2 секунды. Переменная `REQUEST_TIMEOUT` принимает длительность Go, например `500ms` или `3s`. При отмене или истечении времени API возвращает HTTP 504 и `{"error":"request timed out or canceled"}`.

## Отчёт по категориям

```sh
curl "http://localhost:8080/api/reports/summary?from=2025-03-01&to=2025-03-31"
```

Пример ответа за март с учётом обеих границ периода

```json
{"from":"2025-03-01","to":"2025-03-31","total":19,"by_category":[{"category":"bus","total":5},{"category":"food","total":14}]}
```

При отсутствии записи в кеше Ledger вычисляет суммы параллельно. [Описание расчёта](ledger/README.md#конкурентный-расчёт-отчёта) и [настройка таймаута](gateway/README.md#таймауты-запросов).

## Тесты и покрытие

Нужны запущенные PostgreSQL и Redis. Тесты используют отдельную базу
`cashapp_test` и Redis db `15`, рабочие данные не трогают. Модули
запускаются по очереди:

```
(cd ledger && go test ./... -v)
(cd gateway && go test ./... -v)
```

Отчёт о покрытии (в каждом модуле; для Ledger добавьте `-coverpkg=./...`,
потому что интеграционные тесты лежат в пакете `main`, а код — в подпакетах):

```
go test ./... -cover -coverprofile=cover.out
go tool cover -html=cover.out -o cover.html
```

При недоступности тестовых баз часть проверок получает статус `SKIP`. Для полной проверки убедитесь, что в выводе нет пропусков.
