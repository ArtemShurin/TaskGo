# TaskGo

Сервис учёта расходов и бюджетов. [Gateway](gateway/README.md) принимает HTTP-запросы и передаёт их по gRPC в [Ledger](ledger/README.md). Ledger проверяет лимиты, сохраняет расходы и строит отчёты. У каждого процесса свой модуль Go и свой Dockerfile.

```text
curl → Gateway :8080 → gRPC → Ledger :50051 → PostgreSQL :5432
                                           → Redis :6379
```

Контракт находится в [ledger.proto](proto/ledger/v1/ledger.proto). В Gateway нет подключения к базе, клиенту Redis или модулю Ledger. Срок обработки запроса передаётся через gRPC до SQL-запросов.

## Запуск через Docker Compose

Нужны Docker с Compose v2, GNU Make и Goose. Для установки Goose через Go используйте `go install github.com/pressly/goose/v3/cmd/goose@v3.29.0`. Убедитесь, что каталог бинарных файлов Go есть в PATH. Команды запускаются из корня TaskGo. Для готового стенда генерация protobuf не требуется.

При первом запуске скопируйте шаблон в `.env` и проверьте настройки. В PowerShell используйте `Copy-Item .env.example .env`. В Git Bash или Linux выполните следующую последовательность.

```sh
cp .env.example .env
make migrate-up
make compose-up
docker compose ps
curl http://localhost:8080/ping
curl http://localhost:8080/api/transactions
```

С настройками из шаблона `make migrate-up` сначала запускает PostgreSQL и ждёт статуса `healthy`. Goose применяет миграции с хоста. После этого `make compose-up` собирает образы и поднимает четыре контейнера. На новой базе ответы равны `"pong"` и `[]`. Старт приложений не загружает демонстрационные данные.

Для пошаговой проверки вместо двух команд Make выполните

```sh
docker compose up -d --wait db
make migrate-up USE_COMPOSE_DB=0
docker compose up -d --build ledger
docker compose logs ledger
docker compose up -d --build --wait gateway
docker compose logs gateway
docker compose exec -T gateway wget -qO- http://127.0.0.1:8080/ping
```

В логах ожидаются `Ledger gRPC listening on 0.0.0.0:50051` и `connected to Ledger gRPC at ledger:50051`. Проверка Gateway обращается к Ledger через RPC Ping. В Compose порт 50051 доступен только внутри сети. Порты базы и кеша привязаны к 127.0.0.1.

## Настройки

Значения для разработки приведены в [.env.example](.env.example). Файл `.env` исключён из Git. Используйте простые строки `NAME=value` без кавычек, чтобы их одинаково читали Make и Compose.

| Переменная | Значение по умолчанию | Назначение |
|---|---|---|
| `POSTGRES_USER`, `POSTGRES_PASSWORD`, `POSTGRES_DB` | `postgres`, `postgres`, `cashapp` | Инициализация нового тома PostgreSQL и подключение Ledger |
| `DATABASE_URL` | `postgres://postgres:postgres@localhost:5432/cashapp?sslmode=disable` | Goose на хосте и локальный процесс Ledger |
| `USE_COMPOSE_DB` | `1` в шаблоне | При `0` команда migrate-up использует уже запущенную БД |
| `DB_PORT`, `REDIS_PORT` | `5432`, `6379` | Порты на хосте |
| `REDIS_DB` | `0` | Номер базы кеша Ledger |
| `LEDGER_PORT` | `50051` | Порт сервера gRPC |
| `LEDGER_ADDR` | `ledger:50051` в Compose, `localhost:50051` локально | Адрес для Gateway |
| `GATEWAY_PORT` | `8080` | Порт HTTP внутри и снаружи контейнера |
| `REQUEST_TIMEOUT` | `2s` | Общий срок обработки HTTP и RPC |

Compose формирует `DATABASE_URL` внутри Ledger из `POSTGRES_*` с адресом `db:5432`, а `REDIS_ADDR` равен `redis:6379`. При изменении реквизитов или порта хоста обновите также строку для Goose. Для нового пароля подойдёт случайная строка из букв и цифр. При изменении `LEDGER_PORT` укажите тот же порт в `LEDGER_ADDR`.

## Makefile

| Команда | Действие |
|---|---|
| `make build` | Сборка обоих бинарных файлов в `bin/` с Go 1.27 |
| `make test` | Последовательная проверка Ledger и Gateway |
| `make migrate-up` | Применение миграций Goose |
| `make migrate-down` | Откат одной миграции на запущенной базе. Может удалить таблицу с данными |
| `make compose-up` | Сборка и запуск после миграций |
| `make compose-down` | Остановка и удаление контейнеров с сохранением тома `pgdata` |
| `make logs` | Поток логов Gateway, Ledger и PostgreSQL. Выход по Ctrl+C |
| `make proto` | Генерация клиента и сервера в каждом модуле |

## Генерация protobuf

Установите `protoc` с каталогом стандартных .proto, включая `google/protobuf/empty.proto`. Для воспроизводимой генерации использованы protoc 31.1 и следующие версии плагинов.

```sh
go install google.golang.org/protobuf/cmd/protoc-gen-go@v1.36.12
go install google.golang.org/grpc/cmd/protoc-gen-go-grpc@v1.6.2
make proto
```

Команда использует `-I proto` и `paths=source_relative`. После изменения схемы обновите обе копии в `ledger/ledger/v1` и `gateway/ledger/v1`. Каждый процесс импортирует только свою копию.

## Локальный запуск без контейнеров приложений

Остановите прежний стенд командой `make compose-down`. С настройками из шаблона выполните `make migrate-up`, `docker compose up -d --wait redis` и `make build`. В двух терминалах запустите сначала `./bin/ledger`, затем `./bin/gateway` (в Windows с расширением `.exe`). При локальном запуске программы читают окружение процесса. Значения из `.env` автоматически загружают только Make и Compose. Для локального клиента используйте `localhost:50051`.

## Проверка API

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

Для отдельных сборок Docker из корня выполните `docker build -t taskgo-ledger ./ledger` и `docker build -t taskgo-gateway ./gateway`. [Чек-лист для подготовленной виртуальной машины](gateway/README_DEPLOY.md).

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
