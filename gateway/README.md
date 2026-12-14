# Gateway

HTTP API на порту `8080`. Gateway подключает соседний модуль через
`replace ledger => ../ledger` и использует публичный пакет `ledger/app`.

В `main.go` функция `run` получает сервис и передаёт его обработчикам.

```go
svc, closeFn, err := app.Open(ctx)
if err != nil {
    return err
}
defer closeFn()
return http.ListenAndServe(":8080", api.NewRouterWithTimeout(svc, timeout))
```

Обработчики передают `r.Context()` в методы `app.Service`, преобразуют DTO и сопоставляют ошибки сервиса с HTTP-статусами. Подключениями и сборкой зависимостей занимается Ledger.

## Запуск в Docker

Из корня TaskGo следуйте [инструкции по Compose](../README.md#запуск-через-docker-compose). После запуска базы и применения миграций Goose выполните `docker compose up -d --build --wait gateway`. Проверьте `docker compose ps` и `curl http://localhost:8080/ping`. Внутри сети Gateway обращается к `db:5432` и `redis:6379`. Остановка из корня проекта — `docker compose down`.

## Локальный запуск без контейнера Gateway

Этот вариант использует отдельный Compose для инфраструктуры. Остановите корневой Compose перед запуском.

Из папки `gateway` запустите PostgreSQL и Redis, затем примените миграции PostgreSQL
(см. [ledger/README.md](../ledger/README.md)):

```
docker compose -f ../ledger/docker-compose.yml up -d --wait
export DATABASE_URL="postgres://postgres:postgres@localhost:5432/cashapp?sslmode=disable"
goose -dir ../ledger/migrations postgres "$DATABASE_URL" up
```

Запуск Gateway:

```
export DATABASE_URL="postgres://postgres:postgres@localhost:5432/cashapp?sslmode=disable"
export REDIS_ADDR=localhost:6379 REDIS_DB=0
go run .
```

Переменные окружения те же, что у Ledger: `DATABASE_URL` (или `DB_HOST`,
`DB_PORT`, `DB_USER`, `DB_PASS`, `DB_NAME`), `REDIS_ADDR`, `REDIS_DB`,
`REDIS_PASSWORD`. Лог при старте:

```
connected to database postgres://postgres:xxxxx@localhost:5432/cashapp?sslmode=disable
connected to redis localhost:6379 (db 0)
Gateway service started on :8080 (timeout 2s)
```

Без PostgreSQL Gateway завершается с понятной ошибкой. Без Redis он
работает, но отчёт каждый раз считается в базе.

## Таймауты запросов

Middleware устанавливает `context.WithTimeout` для всех маршрутов, включая `/ping`. По умолчанию действует лимит **2 секунды**. Задайте положительное значение `REQUEST_TIMEOUT` перед запуском. При неверном значении Gateway завершится с ошибкой.

Пример для PowerShell из каталога `gateway`

```powershell
$env:REQUEST_TIMEOUT = "50ms"
go run .
```

После остановки процесса выполните `Remove-Item Env:REQUEST_TIMEOUT` и снова `go run .` для возврата к 2 секундам. В Git Bash можно запустить один процесс командой `REQUEST_TIMEOUT=50ms go run .`.

При истечении времени или отмене контекста Gateway возвращает **504 Gateway Timeout** с телом `{"error":"request timed out or canceled"}`. Если клиент уже разорвал соединение, доставить ответ невозможно. Middleware накапливает ответ обработчика в памяти, чтобы при таймауте клиент не получил часть успешного ответа. Отмена передаётся до SQL-запросов Ledger.

## Эндпоинты

| Метод | Путь                   | Описание                    | Успех            |
|-------|------------------------|-----------------------------|------------------|
| GET   | `/ping`                | проверка доступности        | `200` `"pong"`   |
| POST  | `/api/transactions`    | создать трату               | `201` трата      |
| POST | `/api/transactions/bulk?workers=4` | импорт массива трат | `200` сводка |
| GET   | `/api/transactions`    | список трат                 | `200` массив     |
| POST  | `/api/budgets`         | создать или обновить бюджет | `201` бюджет     |
| GET   | `/api/budgets`         | список бюджетов             | `200` массив     |
| GET   | `/api/reports/summary?from=YYYY-MM-DD&to=YYYY-MM-DD` | сумма трат по категориям за период (обе даты включительно) | `200` отчёт |

Транзакции читаются из PostgreSQL, бюджеты — из PostgreSQL или из кеша
`budgets:all` (TTL 20 секунд, сбрасывается сразу после `POST /api/budgets`).
Если данных нет — пустой массив `[]`. Транзакции отсортированы по дате и `id`
от новых к старым, бюджеты — по категории.

Все ответы имеют заголовок `Content-Type: application/json; charset=utf-8`,
ошибки — формат `{"error": "описание"}`:

| Статус | Когда |
|--------|-------|
| `400`  | невалидный JSON, ошибка `Validate()`, нет или неверные `from`/`to` |
| `404`  | неизвестный путь |
| `405`  | неподдерживаемый метод |
| `409`  | трата превышает бюджет категории (`budget exceeded`), запись не добавляется |
| `504`  | истёк таймаут или запрос отменён |
| `500`  | ошибка базы или другая внутренняя ошибка |

Каждый запрос логируется: метод, путь, статус и длительность.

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

- `accepted` показывает число сохранённых трат, `rejected` — число отклонённых. Список `errors` отсортирован по исходному индексу с нуля. Если ошибок нет, возвращается `[]`.
- Ошибки валидации и превышения бюджета относятся к отдельным элементам. Даже если отклонены все записи, завершённый импорт возвращает `200`. Для пустого массива оба счётчика равны нулю.
- При нескольких воркерах порядок записи может отличаться от исходного. Если остатка бюджета хватает только на часть трат и порядок важен, используйте `?workers=1`.
- Неверное значение `workers`, повреждённый JSON или тело, которое нельзя прочитать как массив транзакций, дают `400`. Другие HTTP-методы на этом маршруте дают `405`.
- При отмене действует общий таймаут Gateway. Ответ — `504` и `{"error":"request timed out or canceled"}`. Уже записанные траты сохраняются. Перед повтором проверьте `GET /api/transactions`, чтобы не создать дубликаты.

## Примеры cURL

Создать бюджет — `201`, строка появляется в `budgets`:

```
curl -X POST http://localhost:8080/api/budgets \
  -H "Content-Type: application/json" \
  -d '{"category":"спорт","limit":1000}'
```

Трата в пределах лимита — `201`, строка появляется в `expenses`:

```
curl -X POST http://localhost:8080/api/transactions \
  -H "Content-Type: application/json" \
  -d '{"amount":700,"category":"спорт","description":"абонемент","date":"2025-09-15"}'
```

Трата сверх лимита (700 + 400 > 1000) — `409`, в `expenses` ничего не
добавляется:

```
curl -X POST http://localhost:8080/api/transactions \
  -H "Content-Type: application/json" \
  -d '{"amount":400,"category":"спорт","description":"кроссовки","date":"2025-09-16"}'
```

Ошибка валидации — `400`:

```
curl -X POST http://localhost:8080/api/transactions \
  -H "Content-Type: application/json" \
  -d '{"amount":-5,"category":"еда","date":"2025-09-10"}'
```

Списки из базы:

```
curl http://localhost:8080/api/transactions
curl http://localhost:8080/api/budgets
```

### Отчёт по категориям

Обе даты обязательны. Неверный формат, несуществующая дата или `from > to` дают HTTP 400. Суммы считаются параллельно по категориям. Для проверки таймаута выбирайте период без записи в кеше. Быстрый запрос может завершиться даже за 50 мс.

Выполните отчёт дважды подряд:

```
curl -w "\n%{time_total}s\n" "http://localhost:8080/api/reports/summary?from=2025-09-01&to=2025-09-30"
curl -w "\n%{time_total}s\n" "http://localhost:8080/api/reports/summary?from=2025-09-01&to=2025-09-30"
```

Ответы одинаковые:

```json
{"from":"2025-09-01","to":"2025-09-30","total":700,"by_category":[{"category":"спорт","total":700}]}
```

а в логе Gateway видно, что первый запрос посчитан в базе, а второй взят из
Redis:

```
cache miss: report:summary:2025-09-01:2025-09-30
GET /api/reports/summary 200 3.0015ms
cache hit: report:summary:2025-09-01:2025-09-30
GET /api/reports/summary 200 1.0002ms
```

Если в течение 30 секунд добавить трату, отчёт за тот же период её ещё не
покажет — он берётся из кеша до истечения TTL.

На Windows в Git Bash curl может отправить кириллицу не в UTF-8. Тогда
передавайте тело из файла: `--data-binary @body.json`.

## Проверка сохранности данных

После запросов выше перезапустите Ledger (`go run .` в папке `ledger`) и
Gateway и снова выполните `GET /api/transactions` и `GET /api/budgets` —
данные на месте, потому что хранятся в PostgreSQL. Проверить таблицы
напрямую:

```
docker exec ledger-postgres psql -U postgres -d cashapp -c "SELECT * FROM budgets" -c "SELECT * FROM expenses"
```

## Структура

`internal/api`:

- `dto.go` — DTO запросов и ответов и функции преобразования в доменные
  модели из `ledger/app`;
- `bulk.go` — пакетный импорт и преобразование ошибок по элементам в JSON;
- `handlers.go` — обработчики и запись JSON-ответов;
- `middleware.go` — таймаут, логирование запросов и заголовок `Content-Type`;
- `router.go` — маршруты и подключение middleware.

## Тесты

```
go test ./... -v
```

`internal/api/handlers_test.go` — интеграционные тесты через `httptest` на
настоящих PostgreSQL (`cashapp_test`) и Redis (db `15`): все эндпоинты,
статусы 201/200/400/404/405/409, формат ошибок, `Content-Type`, отчёт и его
кеширование.

`internal/api/middleware_test.go` проверяет лимит в 2 секунды, отмену и отбрасывание позднего ответа без подключения к базе.

`internal/api/bulk_test.go` проверяет смешанный пакет, сохранённые записи, пустой массив, параметры, метод запроса и таймаут.
