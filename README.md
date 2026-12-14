# TaskGo

Два Go-модуля для учёта расходов и бюджетов.

- **[Ledger](ledger/README.md)** содержит модели, бизнес-правила, реализацию хранения в PostgreSQL, кеш Redis и демонстрационную программу.
- **[Gateway](gateway/README.md)** предоставляет HTTP API на порту 8080. Модуль подключает Ledger через `replace ledger => ../ledger`.

```
HTTP → Gateway → app.Service → интерфейсы domain → repository/pg → PostgreSQL
                        └──→ интерфейс Cache → Redis
```

При старте Gateway вызывает `app.Open(ctx)`, регистрирует `defer closeFn()` и передаёт сервис в `api.NewRouterWithTimeout(svc, timeout)`. Сервис работает внутри процесса Gateway. PostgreSQL обязателен, Redis опционален. Миграции выполняются отдельно.

## Запуск через Docker Compose

Команды выполняются из корня TaskGo. Нужны Docker с Compose v2 и утилита Goose на хосте. Если Goose ещё не установлен, выполните `go install github.com/pressly/goose/v3/cmd/goose@v3.29.0` и добавьте каталог бинарных файлов Go в PATH.

Корневой `docker-compose.yml` запускает PostgreSQL, Redis и Gateway. Ledger подключён как библиотека. Для локальной разработки с `go run` оставлен [отдельный Compose](ledger/docker-compose.yml). Не запускайте оба варианта одновременно, они используют порты 5432 и 6379 и разные тома PostgreSQL.

### 1. Запуск базы

```sh
docker compose up -d --wait db
docker compose ps
```

Дождитесь статуса `healthy` у `db`. Флаг `--wait` делает это автоматически.

### 2. Миграции до запуска Gateway

В PowerShell выполните

```powershell
$env:DATABASE_URL = "postgres://postgres:postgres@localhost:5432/cashapp?sslmode=disable"
goose -dir ./ledger/migrations postgres $env:DATABASE_URL up
goose -dir ./ledger/migrations postgres $env:DATABASE_URL status
```

В Git Bash используйте

```sh
export DATABASE_URL="postgres://postgres:postgres@localhost:5432/cashapp?sslmode=disable"
goose -dir ./ledger/migrations postgres "$DATABASE_URL" up
goose -dir ./ledger/migrations postgres "$DATABASE_URL" status
```

Goose подключается с хоста через опубликованный порт 5432. Обе миграции должны иметь дату применения. Повторите этот шаг при добавлении миграций. Проверка готовности PostgreSQL не проверяет наличие таблиц.

### 3. Сборка и запуск Gateway

```sh
docker compose up -d --build --wait gateway
docker compose ps
docker compose logs gateway
curl http://localhost:8080/ping
docker compose exec -T gateway wget -qO- http://127.0.0.1:8080/ping
```

Compose запускает Redis и ждёт готовности `db`. В `docker compose ps` у всех трёх сервисов ожидается `healthy`. Обе проверки возвращают `"pong"`. Внутри Gateway проверка выполняется каждые 5 секунд. При повторном запуске без изменений кода достаточно `docker compose up -d gateway`.

### Переменные окружения

| Сервис | Переменные | Значения для локального запуска |
|---|---|---|
| db | `POSTGRES_USER`, `POSTGRES_PASSWORD`, `POSTGRES_DB` | `postgres`, `postgres`, `cashapp` |
| gateway | `DATABASE_URL` | `postgres://postgres:postgres@db:5432/cashapp?sslmode=disable` |
| gateway | `REDIS_ADDR`, `REDIS_DB` | `redis:6379`, `0` |
| gateway | `REQUEST_TIMEOUT` | `2s` по умолчанию, можно изменить в окружении перед запуском Compose |

Значения заданы в Compose. Внутренние имена `db` и `redis` доступны в сети проекта. При смене реквизитов базы согласуйте настройки PostgreSQL, Gateway и строку для Goose. PostgreSQL использует переменные инициализации при создании пустого тома.

### Проверка API

Пример для Git Bash на пустой базе. Повторные POST-запросы добавляют новые расходы.

```sh
api=http://localhost:8080/api
curl -i -H 'Content-Type: application/json' -d '{"category":"food","limit":1000}' "$api/budgets"
curl -i "$api/budgets"
curl -i -H 'Content-Type: application/json' -d '{"amount":100,"category":"food","date":"2025-03-01"}' "$api/transactions"
curl -i -H 'Content-Type: application/json' -d '[{"amount":30,"category":"food","date":"2025-03-02"},{"amount":20,"category":"bus","date":"2025-03-02"}]' "$api/transactions/bulk?workers=4"
curl -i "$api/transactions"
curl -i "$api/reports/summary?from=2025-03-01&to=2025-03-31"
```

Ожидаются два ответа `201` для бюджета и одиночной траты, `200` для импорта и всех GET-запросов. Импорт принимает две записи. Итог за март равен 150, из них 130 по категории `food` и 20 по `bus`.

### Сборка образов отдельно

Оба Dockerfile используют контекст корня репозитория. Так сборщик Gateway видит модуль `../ledger`. На первом этапе Go 1.27 загружает зависимости и собирает бинарный файл с `CGO_ENABLED=0` и `-ldflags="-s -w"`. На втором этапе приложение запускается в Alpine от непривилегированного пользователя.

```sh
docker build -f gateway/Dockerfile -t taskgo-gateway:local .
docker build -f ledger/Dockerfile -t taskgo-ledger:local .
```

Для отдельного запуска образа Gateway после шагов 1 и 2 остановите сервис Gateway, если он занимает порт 8080. Пример для Git Bash получает имя сети от контейнера базы.

```sh
docker compose stop gateway
docker compose up -d --wait redis
network=$(docker inspect -f '{{range $name, $_ := .NetworkSettings.Networks}}{{$name}}{{end}}' "$(docker compose ps -q db)")
docker run --rm -d --name taskgo-manual --network "$network" -p 8080:8080 \
  -e DATABASE_URL='postgres://postgres:postgres@db:5432/cashapp?sslmode=disable' \
  -e REDIS_ADDR=redis:6379 taskgo-gateway:local
curl --retry 5 --retry-connrefused http://localhost:8080/ping
docker stop taskgo-manual
```

### Остановка

`docker compose stop` останавливает сервисы, а `docker compose down` удаляет контейнеры и сеть. Именованный том `pgdata` сохраняет бюджеты, траты и историю миграций. Не добавляйте `-v`, если данные нужны.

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
