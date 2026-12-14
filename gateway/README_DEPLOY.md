# Запуск TaskGo на подготовленной ВМ

Проверка команд Compose выполнена локально. Для развёртывания подойдёт Linux с 2 vCPU, 2 ГБ RAM, SSH, Docker Compose v2, GNU Make, Goose и curl. На машине должна быть копия проекта с обоими модулями и сгенерированным кодом. В примерах каталог проекта — `~/TaskGo`.

## Подготовка

Подключитесь к машине по SSH. Ограничьте входящий TCP 8080 в сетевых правилах ВМ адресом проверяющего. У учебного HTTP API нет авторизации. Порт gRPC не публикуется, PostgreSQL и Redis привязаны к localhost.

```sh
ssh user@VM_IP
cd ~/TaskGo
docker compose version
make --version
goose -version
```

При первом запуске создайте файл настроек.

```sh
cp .env.example .env
chmod 600 .env
```

Задайте собственный пароль PostgreSQL в `POSTGRES_PASSWORD` и обновите `DATABASE_URL` для Goose. Убедитесь, что `LEDGER_ADDR=ledger:50051` и `USE_COMPOSE_DB=1`. При повторном запуске сохраните существующий файл.

## Запуск и проверка

```sh
make migrate-up
make compose-up
docker compose ps
docker compose logs --tail 20 ledger gateway
curl -i http://localhost:8080/ping
```

С разрешённого внешнего адреса замените VM_IP на адрес машины.

```sh
curl -i http://VM_IP:8080/ping
curl -i http://VM_IP:8080/api/transactions
```

Ожидается HTTP 200 и ответы `"pong"` и `[]` для новой базы. Для остановки на ВМ выполните `make compose-down` в корне проекта. Том PostgreSQL сохранится.
