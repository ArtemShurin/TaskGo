# TaskGo · Аналитика личных расходов

**Автор проекта — Воробьёв Артём Константинович**

TaskGo помогает вести расходы в Google Таблицах. Пользователь задаёт месячные лимиты, записывает покупки и получает отчёт за выбранные даты. Если покупка превышает остаток бюджета, сервис отклоняет её и показывает причину в таблице.

[Быстрый запуск](#быстрый-запуск) · [Как пользоваться](#как-пользоваться-приложением) · [Копия Google Таблицы](https://docs.google.com/spreadsheets/d/1FSaFwm_tSvsW9CO9_3ejww0PFyagx1KMLCE9xycUbWg/copy) · [Проверка API](#проверка-api) · [Redis](#работа-с-нереляционной-базой-данных-redis) · [OpenAPI 3.0.3](docs/openapi.json) · [Частые проблемы](#частые-проблемы)

## Возможности

- Учёт расходов по категориям с датой, суммой и описанием. У каждого пользователя свои данные.
- Месячные бюджеты, проверка остатка и отчёт с суммами и процентом использования лимита.
- Импорт и экспорт CSV, параллельная загрузка JSON с результатом по каждой отклонённой строке.

## Архитектура

```mermaid
flowchart LR
    Sheets["Google Таблицы"] --> Script["Apps Script"]
    Script -->|HTTPS| Gateway
    Client["curl / HTTP-клиент"] -->|HTTP| Gateway
    Gateway -->|gRPC| Auth
    Gateway -->|gRPC| Ledger
    Auth --> DB[(PostgreSQL)]
    Ledger --> DB
    Ledger --> Cache[(Redis)]
```

| Компонент | Задача |
|---|---|
| [Gateway](gateway/README.md) | Принимает HTTP-запросы, проверяет JWT, разбирает JSON, передаёт CSV в Ledger и задаёт таймауты |
| [Auth](auth/README.md) | Регистрирует пользователей, хеширует пароли с bcrypt, проверяет вход и выдаёт JWT |
| [Ledger](ledger/README.md) | Проверяет лимиты, хранит расходы и бюджеты, разбирает и формирует CSV, рассчитывает отчёты параллельно по категориям |
| PostgreSQL | Хранит пользователей, бюджеты и расходы в таблицах `users`, `budgets` и `expenses` |
| Redis | Кеширует отчёты на 30 секунд и бюджеты на 20 секунд отдельно для каждого пользователя |

[Контракты gRPC](proto) общие для сервисов. В каждом Go-модуле есть сгенерированный клиент или сервер. Compose запускает одну реплику Ledger. Блокировка при проверке бюджета действует в пределах этого процесса.

## Быстрый запуск

Скачайте проект и откройте терминал в каталоге с корневым `docker-compose.yml`. Нужны Docker с Linux-контейнерами и Docker Compose с поддержкой `--wait`. Проверьте, что свободны порты `8080`, `5432` и `6379`. Go, Node.js и аккаунт Google для запуска контейнеров не требуются.

Выберите один блок команд. При первом запуске он подготовит `.env` и случайный ключ JWT. Не публикуйте этот файл.

**Windows PowerShell**

```powershell
powershell -NoProfile -ExecutionPolicy Bypass -File .\scripts\init-env.ps1
docker compose up -d --wait --build
docker compose ps -a
curl.exe http://127.0.0.1:8080/ping
```

**Linux или macOS** (Bash, OpenSSL)

```bash
if [ ! -f .env ]; then
  umask 077
  sed "s/^JWT_SECRET=.*/JWT_SECRET=$(openssl rand -hex 32)/" .env.example > .env
fi
docker compose up -d --wait --build
docker compose ps -a
curl http://127.0.0.1:8080/ping
```

**Признак успешного запуска** — ответ `"pong"`. В `docker compose ps -a` сервисы `db`, `redis`, `auth`, `ledger` и `gateway` должны иметь статус `healthy`. Статус `Exited (0)` у `migrate` означает, что Goose успешно применил миграции до запуска Auth и Ledger.

### Как проверить результат

| Способ | Что понадобится | Ожидаемый результат |
|---|---|---|
| [Проверить API локально](#проверка-api) | PowerShell либо Bash с Node.js | Одна покупка на 600 ₽, следующая отклонена с HTTP 409 |
| [Повторить сценарий Google Таблиц](#временный-https-для-google-таблиц) | Аккаунт Google и временный туннель на вашем компьютере | Три покупки на 720 ₽, четвёртая отклонена |
| Запустить `node scripts/sheets-demo.mjs` | Node.js 22+ и работающий Gateway | Скрипт выполняет Code.gs с ячейками в памяти и проверяет итог 720 ₽ через настоящий API |

Это независимые сценарии. Каждый создаёт свой учебный аккаунт. Для локальных проверок открывать доступ из интернета не требуется.

**Для остановки** выполните `docker compose stop`. Команда `docker compose down` также удаляет контейнеры и сеть. Обе сохраняют том PostgreSQL. Для повторного запуска выполните `docker compose up -d --wait`.

## Как пользоваться приложением

После запуска проекта все повседневные операции доступны в меню **TaskGo** в Google Таблицах. Выберите режим работы перед первой отправкой данных.

| Цель | Пункт меню TaskGo | Что произойдёт при повторном входе |
|---|---|---|
| Попробовать приложение на примерах | Подключить демоаккаунт | Каждое подключение создаёт новый пустой аккаунт |
| Вести свои расходы | Войти или зарегистрироваться | Вход с той же почтой и паролем на том же сервере вернёт доступ к сохранённым данным |

### 1. Подключите личную таблицу

1. Для регулярной работы подготовьте [постоянный HTTPS-адрес Gateway](gateway/README_DEPLOY.md). Для учебной демонстрации подойдёт [временный туннель](#временный-https-для-google-таблиц).
2. [Создайте личную копию Google Таблицы](https://docs.google.com/spreadsheets/d/1FSaFwm_tSvsW9CO9_3ejww0PFyagx1KMLCE9xycUbWg/copy). В новой копии **до первой отправки** очистите примеры на листах «Бюджеты» (`B6:C7`) и «Расходы» (`B6:E8`) или замените их своими данными. Для демонстрации оставьте примеры.
3. Выберите **TaskGo → Войти или зарегистрироваться**. Разрешите выполнение скрипта, укажите адрес Gateway без `/ping`, почту и пароль. Выберите регистрацию при первом подключении или вход, если аккаунт уже есть.

### 2. Задайте месячные лимиты

На листе **«Бюджеты»** заполните столбцы B и C, начиная со строки 6. Вводите суммы числами без знака валюты.

| Категория | Лимит |
|---|---:|
| Продукты | 20 000 ₽ |
| Транспорт | 5 000 ₽ |
| Развлечения | 10 000 ₽ |

Выберите **TaskGo → Отправить новые строки и обновить отчёт**. В столбце D появится «Сохранено». Чтобы изменить лимит, добавьте новую строку с тем же названием категории и новой суммой.

### 3. Записывайте покупки

На листе **«Расходы»** добавляйте каждую покупку в свободную строку столбцов B–E. Пишите категорию так же, как в бюджете, включая регистр букв.

| Дата | Категория | Описание | Сумма |
|---|---|---|---:|
| 01.03.2026 | Продукты | Супермаркет | 1 500 ₽ |
| 02.03.2026 | Транспорт | Такси | 450 ₽ |

Снова выберите **TaskGo → Отправить новые строки и обновить отчёт**. В столбце F появится номер записи или причина отказа. Если покупка превышает остаток лимита, она не попадёт в отчёт.

Скрипт пропускает строки со статусом. **Не стирайте номер сохранённой покупки** — повторная отправка создаст дубликат. Чтобы повторить отклонённую операцию, исправьте данные и очистите статус только у этой строки.

### 4. Получите отчёт

На листе **«Отчёт»** задайте начало периода в `C5` и конец в `E5`. Выберите **TaskGo → Обновить отчёт**. Обе даты входят в период. Для примера выше с 1 по 31 марта 2026 года итог составит **1 950 ₽**. На продукты потрачено 7,5% лимита, на транспорт — 9%.

### 5. Продолжите работу позже

Откройте ту же копию таблицы и убедитесь, что сервер запущен. Бюджеты и покупки сохраняются в PostgreSQL. Когда сеанс истечёт (по умолчанию через час), снова выберите **TaskGo → Войти или зарегистрироваться** и войдите в существующий аккаунт. Если изменился HTTPS-адрес, укажите новый адрес при входе.

## Временный HTTPS для Google Таблиц

Apps Script выполняется на серверах Google и не может обратиться к `localhost` вашего компьютера. Для демонстрации запустите туннель на той же машине, где работает проект. Пока он активен, Gateway и регистрация доступны из интернета. Используйте только учебные данные.

```bash
docker compose --profile demo up -d tunnel
docker compose --profile demo logs -f --tail=30 tunnel
```

1. Дождитесь нового адреса вида `https://….trycloudflare.com`. Это может занять несколько секунд. Нажмите Ctrl+C, чтобы выйти из просмотра логов. Туннель продолжит работать.
2. Откройте этот адрес с добавленным `/ping`. Когда появится `"pong"`, [создайте личную копию таблицы](https://docs.google.com/spreadsheets/d/1FSaFwm_tSvsW9CO9_3ejww0PFyagx1KMLCE9xycUbWg/copy) в своём аккаунте Google. [Посмотреть шаблон](https://docs.google.com/spreadsheets/d/1FSaFwm_tSvsW9CO9_3ejww0PFyagx1KMLCE9xycUbWg/edit?usp=sharing) можно без входа.
3. В копии выберите **TaskGo → Подключить демоаккаунт**. Подтвердите разрешения и вставьте адрес туннеля **без `/ping`**. Затем выберите **TaskGo → Отправить новые строки и обновить отчёт**.
4. Сверьте результат с [демонстрацией](#демонстрация-работы-в-google-таблицах). Для повторного показа на новом аккаунте создайте чистую копию. Скрипт пропускает строки с непустым статусом.

После проверки выполните `docker compose --profile demo stop tunnel`. Для остановки всего стенда вместе с туннелем используйте `docker compose --profile demo down`. При следующем запуске адрес может измениться.

[Инструкция для Google и запасной XLSX](sheets/README.md) · [Исходный Apps Script](sheets/Code.gs) · [Постоянный HTTPS на отдельном сервере](gateway/README_DEPLOY.md)

## Демонстрация работы в Google Таблицах

### 1. Установка месячных лимитов

На листе «Бюджеты» пользователь выделяет 1 000 ₽ на еду и 600 ₽ на транспорт. После отправки через меню TaskGo у обеих строк появляется статус «Сохранено».

![Два сохранённых месячных бюджета на еду и транспорт](docs/screenshots/budgets.png)

### 2. Запись расходов и проверка лимита

Пользователь вносит покупки на лист «Расходы» и выбирает «TaskGo → Отправить новые строки и обновить отчёт». Apps Script отправляет данные в Gateway. На снимке обед, кофе и поездка на метро получили номера 21–23. В вашей базе номера могут отличаться.

На еду осталось 400 ₽. Пользователь добавляет ужин за 401 ₽ от 3 марта. Ledger отклоняет расход, Gateway возвращает HTTP 409 и `{"error":"budget exceeded"}`. В строке 9 появляется статус «Отклонено: превышен бюджет». В PostgreSQL остаются три покупки.

<details>
<summary>Открыть снимок журнала с отклонённой покупкой</summary>

![Журнал расходов с тремя записанными покупками и отклонённым ужином за 401 ₽](docs/screenshots/expenses.png)

</details>

### 3. Отчёт за март

На листе «Отчёт» пользователь выбирает период с 1 по 31 марта 2026 года и нажимает «TaskGo → Обновить отчёт». Команда запрашивает сводку без повторной отправки покупок.

| Категория | Покупки | Расходы | Лимит | Использовано |
|---|---|---:|---:|---:|
| еда | Обед 450 ₽, кофе 150 ₽ | 600 ₽ | 1 000 ₽ | 60% |
| транспорт | Метро 120 ₽ | 120 ₽ | 600 ₽ | 20% |

**Итого за март — 720 ₽.** Под итогом появляется отметка «Данные API за 2026-03-01 — 2026-03-31». Она подтверждает, что данные получены с сервера.

![Отчёт из API за март на 720 ₽. Израсходовано 60% бюджета на еду и 20% на транспорт](docs/screenshots/report.png)

## Проверка API

Базовый адрес — `http://127.0.0.1:8080`. Для защищённых запросов передавайте заголовок `Authorization: Bearer <JWT>`. Схемы полей, параметры и коды ошибок приведены в [OpenAPI](docs/openapi.json).

| Метод | Путь | Действие | JWT |
|---|---|---|---|
| GET | `/ping` | Проверить связь Gateway с Ledger | Нет |
| POST | `/api/auth/register` | Создать аккаунт и получить токен | Нет |
| POST | `/api/auth/login` | Войти и получить новый токен | Нет |
| POST | `/api/budgets` | Установить или изменить лимит | Да |
| GET | `/api/budgets` | Получить бюджеты | Да |
| POST | `/api/transactions` | Записать расход | Да |
| GET | `/api/transactions` | Получить историю расходов | Да |
| POST | `/api/transactions/bulk` | Загрузить массив покупок, параметр `workers` | Да |
| POST | `/api/transactions/import.csv` | Импортировать CSV | Да |
| GET | `/api/transactions/export.csv` | Выгрузить историю в CSV | Да |
| GET | `/api/reports/summary` | Получить отчёт за период `from` и `to` | Да |

Выберите **один** пример и выполняйте команды в одной сессии терминала. В обоих вариантах создаётся новый пользователь с лимитом 1 000 ₽ на еду. После обеда за 600 ₽ остаётся 400 ₽. Покупка за 401 ₽ должна вернуть **HTTP 409**. В истории останется одна операция, итог отчёта — **600 ₽**.

### Windows PowerShell

```powershell
$api = 'http://127.0.0.1:8080'
function Send-TaskGoJson($path, $data, $headers = @{}) {
    $body = [Text.Encoding]::UTF8.GetBytes(($data | ConvertTo-Json -Compress))
    Invoke-RestMethod -Method Post -Uri "$api$path" -Headers $headers -ContentType 'application/json; charset=utf-8' -Body $body
}

$account = @{
    email = "demo-$([guid]::NewGuid())@example.org"
    password = [guid]::NewGuid().ToString()
}
$session = Send-TaskGoJson '/api/auth/register' $account
$session = Send-TaskGoJson '/api/auth/login' $account
$auth = @{ Authorization = "Bearer $($session.access_token)" }

Send-TaskGoJson '/api/budgets' @{ category='еда'; limit=1000 } $auth | ConvertTo-Json
(Invoke-WebRequest -UseBasicParsing "$api/api/budgets" -Headers $auth).Content
Send-TaskGoJson '/api/transactions' @{ category='еда'; amount=600; description='Обед'; date='2026-03-01' } $auth | ConvertTo-Json
try {
    Send-TaskGoJson '/api/transactions' @{ category='еда'; amount=401; date='2026-03-02' } $auth
    throw 'Ожидался отказ по лимиту'
} catch {
    if ([int]$_.Exception.Response.StatusCode -ne 409) { throw }
    'HTTP 409 — превышен бюджет'
}
(Invoke-WebRequest -UseBasicParsing "$api/api/transactions" -Headers $auth).Content
$report = "$api/api/reports/summary?from=2026-03-01&to=2026-03-31"
1..2 | ForEach-Object { Invoke-RestMethod $report -Headers $auth | ConvertTo-Json -Depth 5 }
```

### Bash на Linux, macOS или Windows

Нужны curl, OpenSSL и Node.js 22+ для чтения токена. В Git Bash на Windows сохраните кодировку терминала UTF-8. Функция `post_json` передаёт тело через стандартный ввод, чтобы curl сохранил кириллицу.

```bash
API=http://127.0.0.1:8080
EMAIL="demo-$(openssl rand -hex 8)@example.org"
PASSWORD=$(openssl rand -hex 16)
BODY=$(printf '{"email":"%s","password":"%s"}' "$EMAIL" "$PASSWORD")

post_json() {
  local path="$1" body="$2"
  shift 2
  printf '%s' "$body" | curl -sS "$API$path" -H 'Content-Type: application/json' --data-binary @- "$@"
}

post_json /api/auth/register "$BODY" -f -o /dev/null -w 'HTTP %{http_code}\n'
TOKEN=$(post_json /api/auth/login "$BODY" -f | node -pe "JSON.parse(require('fs').readFileSync(0)).access_token")
AUTH="Authorization: Bearer $TOKEN"

post_json /api/budgets '{"category":"еда","limit":1000}' -H "$AUTH" -i
curl -fsS "$API/api/budgets" -H "$AUTH"
post_json /api/transactions '{"amount":600,"category":"еда","description":"Обед","date":"2026-03-01"}' -H "$AUTH" -i
post_json /api/transactions '{"amount":401,"category":"еда","date":"2026-03-02"}' -H "$AUTH" -i
curl -fsS "$API/api/transactions" -H "$AUTH"
REPORT="$API/api/reports/summary?from=2026-03-01&to=2026-03-31"
curl -fsS "$REPORT" -H "$AUTH"
curl -fsS "$REPORT" -H "$AUTH"
```

### Пример отчёта

Оба запроса отчёта должны вернуть одинаковые данные. Проверьте последние записи командой `docker compose logs --tail=20 ledger`.

```json
{"from":"2026-03-01","to":"2026-03-31","total":600,"by_category":[{"category":"еда","total":600,"budget_limit":1000,"budget_percent":60}]}
```

### Правила учёта

Сумма и лимит положительные, меньше 10¹², с точностью до копейки. Gateway сохраняет десятичную запись числа до проверки в Ledger. При проверке лимита суммы сравниваются в целых копейках. Пробелы по краям категории удаляются во всех способах ввода, регистр важен. Категория содержит от 1 до 100 символов, описание — до 2048. Нулевой символ запрещён. Даты задаются в формате YYYY-MM-DD с годом от 0001 до 9999.

Лимит действует в каждом календарном месяце по дате покупки. Повторный POST бюджета обновляет лимит. При равенстве лимиту запись разрешена. Период отчёта включает обе даты. Для нескольких месяцев текущий лимит умножается на число затронутых календарных месяцев, включая неполные. В ответ попадают категории с расходами. Без бюджета поля лимита и процента отсутствуют.

Для списка расходов и CSV Gateway запрашивает у Ledger по 128 записей за вызов gRPC, продолжая с даты и идентификатора последней покупки. Клиент получает один HTTP-ответ. Gateway собирает его в памяти до отправки, поэтому для очень больших историй действуют ограничения памяти и таймаута.

## Работа с нереляционной базой данных Redis

PostgreSQL хранит расходы и бюджеты. Ledger использует Redis как кеш «ключ — значение» по схеме Cache-Aside. [Клиент Redis](ledger/cache/cache.go) использует `github.com/redis/go-redis/v9`. Docker Compose запускает `redis:7-alpine` и проверяет готовность командой `PING`. При подключении [Ledger](ledger/app/app.go) пишет в журнал `connected to redis` с адресом и номером базы.

| Данные | Ключ Redis | TTL | Когда Ledger удаляет ключ |
|---|---|---|---|
| Список бюджетов | `user:<id>:budgets:all` | 20 секунд | После сохранения бюджета |
| Отчёт за период | `user:<id>:report:summary:<from>:<to>` | 30 секунд | После сохранения бюджета или расхода для всех периодов пользователя |

Идентификатор пользователя разделяет данные разных аккаунтов. Даты в ключе имеют формат `YYYY-MM-DD`. При попадании (`cache hit`) Ledger читает JSON через `GET` и возвращает результат без продления TTL. При промахе (`cache miss`) он получает данные из PostgreSQL и сохраняет JSON через `SET` со сроком действия. Если чтение из Redis завершается ошибкой, Ledger обращается к PostgreSQL. Если при инициализации Ledger подключиться не удалось, кеш отключён до перезапуска Ledger.

### Как проверить кеш

Сначала выполните пример из раздела [Проверка API](#проверка-api). В том же терминале повторите запросы дважды. Чтобы увидеть сначала промах, а затем попадание, подождите 31 секунду перед запуском блока.

**PowerShell**

```powershell
1..2 | ForEach-Object {
    Invoke-RestMethod "$api/api/budgets" -Headers $auth | Out-Null
    Invoke-RestMethod $report -Headers $auth | Out-Null
}
docker compose logs --tail=20 ledger
```

**Bash**

```bash
for i in 1 2; do
  curl -fsS "$API/api/budgets" -H "$AUTH" >/dev/null
  curl -fsS "$REPORT" -H "$AUTH" >/dev/null
done
docker compose logs --tail=20 ledger
```

Пример журнала для пользователя 7

```text
cache miss: user:7:budgets:all
cache miss: user:7:report:summary:2026-03-01:2026-03-31
cache hit: user:7:budgets:all
cache hit: user:7:report:summary:2026-03-01:2026-03-31
```

Сразу после запросов проверьте значения и оставшееся время в секундах. Подставьте номер пользователя из журнала и номер базы из `REDIS_DB`. Команды ниже рассчитаны на настройки по умолчанию.

```sh
docker compose exec -T redis redis-cli -n 0 --scan --pattern 'user:7:*'
docker compose exec -T redis redis-cli -n 0 GET user:7:budgets:all
docker compose exec -T redis redis-cli -n 0 TTL user:7:budgets:all
docker compose exec -T redis redis-cli -n 0 TTL user:7:report:summary:2026-03-01:2026-03-31
```

При заданном пароле откройте `docker compose exec redis sh`, выполните внутри контейнера `export REDISCLI_AUTH="$REDIS_PASSWORD"` и вводите команды начиная с `redis-cli`. Для выхода выполните `exit`.

Если `TTL` вернул `-2`, ключа уже нет. Повторите запросы и до истечения TTL снова выполните только POST бюджета из примера API с тем же лимитом. В журнале появится `cache invalidated: user:7:budgets:all`. Оба ключа исчезнут, а следующие запросы заново заполнят кеш.

## CSV и пакетный импорт

Продолжайте в той же сессии после проверки API. Команды загружают одну покупку на 150 ₽ и одну строку с ошибкой, затем добавляют поездку на 120 ₽ из [example.csv](docs/example.csv). При однократном выполнении итог за март вырастет с 600 ₽ до **870 ₽**. Файл `transactions.csv` в текущем каталоге будет перезаписан.

**PowerShell**

```powershell
$batch = @(
    @{ category='еда'; amount=150; date='2026-03-02' }
    @{ category='еда'; amount=-1; date='2026-03-03' }
)
Send-TaskGoJson '/api/transactions/bulk?workers=4' $batch $auth | ConvertTo-Json -Depth 5
Invoke-RestMethod "$api/api/transactions/import.csv" -Method Post -Headers $auth -ContentType 'text/csv' -InFile './docs/example.csv' | ConvertTo-Json
Invoke-RestMethod "$api/api/transactions/export.csv" -Headers $auth -OutFile './transactions.csv'
(Invoke-RestMethod $report -Headers $auth).total
```

**Bash**

```bash
post_json '/api/transactions/bulk?workers=4' '[{"amount":150,"category":"еда","date":"2026-03-02"},{"amount":-1,"category":"еда","date":"2026-03-03"}]' -H "$AUTH" -f
curl -fsS "$API/api/transactions/import.csv" -H "$AUTH" -H 'Content-Type: text/csv' --data-binary @docs/example.csv
curl -fsS "$API/api/transactions/export.csv" -H "$AUTH" -o transactions.csv
curl -fsS "$REPORT" -H "$AUTH"
```

Формат CSV — UTF-8, возможен BOM, заголовок `amount,category,description,date`, разделитель запятая или точка с запятой. Даты в формате YYYY-MM-DD. Для десятичной запятой используйте точку с запятой между полями или кавычки. При экспорте строки с формулами получают защитный апостроф.

Для bulk и CSV тело до 2 МиБ. В bulk от 1 до 64 воркеров, по умолчанию 4. Успешный разбор даёт HTTP 200 даже с отказами. Индекс отсчитывается от нуля без заголовка. Ответ на пакет из двух покупок

```json
{"accepted":1,"rejected":1,"errors":[{"index":1,"error":"transaction amount must be positive (at least 0.01)"}]}
```

Уже сохранённые строки остаются при отмене. После таймаута сначала сверьте список расходов. Повтор импорта создаёт новые записи.

## Таймауты запросов и ошибки

Gateway задаёт `context.WithTimeout` на каждый запрос и передаёт контекст через gRPC до SQL. По умолчанию REQUEST_TIMEOUT=2s. После изменения .env выполните `docker compose up -d gateway`. Для проверки временно установите `REQUEST_TIMEOUT=1ms`, пересоздайте Gateway и запросите отчёт за новый период. Если обработка займёт больше 1 мс, ожидается HTTP 504. Затем верните `REQUEST_TIMEOUT=2s` и снова выполните `docker compose up -d gateway`.

| HTTP | Смысл |
|---|---|
| 200 / 201 | Чтение, вход, импорт / регистрация, создание расхода, установка лимита |
| 400 | Неверные параметры, формат, даты или сумма |
| 401 | Нет действующего токена или вход отклонён |
| 409 | Бюджет превышен или адрес уже зарегистрирован |
| 500 | Внутренняя ошибка |
| 504 | Таймаут или отмена |

Формат ошибок единый, например `{"error":"budget exceeded"}` и `{"error":"request timed out or canceled"}`.

## Переменные окружения

| Переменные | Назначение |
|---|---|
| JWT_SECRET, JWT_TTL | Общий случайный ключ Auth и Gateway от 32 байт и срок токена (1h) |
| POSTGRES_USER, POSTGRES_PASSWORD, POSTGRES_DB | Локальные значения postgres, postgres, cashapp. Compose формирует внутренний DSN с хостом db |
| DATABASE_URL, USE_COMPOSE_DB | DSN для Goose на хосте и локального запуска. При 1 make migrate-up поднимает db |
| DB_PORT, REDIS_PORT | Локальные порты PostgreSQL и Redis, по умолчанию 5432 и 6379 |
| REDIS_ADDR | Адрес Redis для Ledger. В Compose `redis:6379`, при запуске без переменной на хосте `localhost:6379` |
| REDIS_DB | Номер базы кеша, по умолчанию 0 |
| REDIS_PASSWORD | Необязательный пароль. По умолчанию пуст. После изменения в `.env` выполните `docker compose up -d --wait redis ledger` |
| GATEWAY_BIND, GATEWAY_PORT, REQUEST_TIMEOUT | 127.0.0.1, 8080, 2s |
| AUTH_PORT, AUTH_ADDR | 50052, auth:50052 |
| LEDGER_PORT, LEDGER_ADDR | 50051, ledger:50051 |

Меняйте порт сервиса вместе с адресом его клиента. Для запуска Go-процессов с хоста экспортируйте переменные в терминал, замените хосты в AUTH_ADDR, LEDGER_ADDR и REDIS_ADDR на localhost. Поднимите `docker compose up -d --wait db redis`, выполните `make migrate-up`, затем `go run .` из auth, ledger и gateway в отдельных терминалах.

После миграции 00003 строки из версии без авторизации остаются с user_id=0. Они не видны новым аккаунтам. Откат этой миграции блокируется при наличии аккаунтов или личных данных.

## Частые проблемы

| Симптом | Что проверить |
|---|---|
| Compose сообщает об отсутствии JWT_SECRET | Запустите блок подготовки для своей ОС. Если в Bash уже есть `.env` с пустым ключом, вставьте в `JWT_SECRET` результат `openssl rand -hex 32`. |
| Порт занят | Проверьте `docker ps`. Измените в `.env` нужный порт и повторите запуск. При изменении `GATEWAY_PORT` замените 8080 в примерах и в `BASE_URL` для скриптов. |
| Gateway не запускается | Выполните `docker compose ps -a` и `docker compose logs --tail=50 migrate auth ledger gateway`. Проверьте готовность PostgreSQL и Redis. |
| HTTP 401 | Войдите заново и замените токен. По умолчанию сеанс длится час. |
| Туннель пока не отвечает | Дождитесь адреса в логах, проверьте локальный `/ping` и повторите проверку с новым HTTPS-адресом. В таблицу вводите только адрес без пути. |
| В таблице нет меню TaskGo | Откройте редактируемую копию в Google Таблицах и обновите страницу. При необходимости [установите скрипт вручную](sheets/README.md#ручная-установка-из-xlsx). |
| После смены аккаунта отчёт пуст | Проверьте период, затем создайте новую копию шаблона. Старые статусы блокируют повторную отправку. |

## Разработка и тесты

Go 1.27, Make, для ручных миграций Goose. Сгенерированный Go-код уже включён. Для обновления контрактов нужны protoc и два плагина в PATH.

<details>
<summary>Повторная генерация gRPC после изменения .proto</summary>

```bash
go install google.golang.org/protobuf/cmd/protoc-gen-go@latest
go install google.golang.org/grpc/cmd/protoc-gen-go-grpc@latest
make proto
```

</details>

Запустите базы и выполните команды в Bash. **Проверьте тестовые базы до запуска** — тесты очищают данные. Подробности ниже.

```bash
docker compose up -d --wait db redis
make build
export TEST_STRICT=1
make test
make coverage
go tool cover -func=cover.out
(cd ledger && go tool cover -func=cover.out)
```

`make coverage` создаёт cover.out в каждом модуле и сводный файл в корне. Файл go.work объединяет модули для просмотра покрытия. Для полного прогона запустите PostgreSQL и Redis. В PowerShell строгий режим включается командой `$env:TEST_STRICT='1'`. Без строгого режима при недоступности зависимостей по умолчанию интеграционные проверки могут быть пропущены.

Используйте только отдельные тестовые базы. Тесты очищают таблицы расходов и бюджетов и выбранную базу Redis. TEST_DATABASE_URL по умолчанию ведёт в cashapp_test на localhost:5432 с postgres/postgres. Допустимы имена с окончанием `_test` или `_test_race`. TEST_REDIS_ADDR по умолчанию равен localhost:6379, TEST_REDIS_DB — 15, допускается также 14. Если Redis требует пароль, задайте `TEST_REDIS_PASSWORD`. При изменении портов или учётных данных задайте тестовые переменные в терминале.

Для проверки гонок нужны CGO и C-компилятор. Для двух сценариев Node.js 22+ запустите весь стенд из раздела [«Быстрый запуск»](#быстрый-запуск).

```bash
for module in auth ledger gateway; do (cd "$module" && go test -count=1 -race ./...) || exit 1; done
node scripts/smoke.mjs
node scripts/sheets-demo.mjs
```

Сценарии создают тестовые аккаунты и записи. Первый проверяет защиту, изоляцию, лимиты, отчёт, bulk и CSV. Второй выполняет Code.gs с локальной заменой сервисов Google и настоящим API. [Подключение Google Таблиц и ожидаемый результат](sheets/README.md).

Для дополнительной проверки на отдельном стенде выполните `node scripts/smoke.mjs --large-history`. Сценарий добавит 2 400 расходов и проверит полноту списка и CSV размером более 4 МиБ.

`make compose-up`, `make compose-down`, `make logs` управляют стендом. `make migrate-up` и `make migrate-down` запускают Goose вручную для применения миграций или отката одного шага.
