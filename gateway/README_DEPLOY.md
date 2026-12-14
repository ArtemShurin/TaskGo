# HTTPS для Google Таблиц

Необязательный вариант для отдельной Linux-ВМ с Docker Engine, Compose v2 и OpenSSL. Для локальной проверки достаточно [основного Compose](../README.md). Публичный адрес нужен при подключении Google Apps Script.

1. Направьте DNS-имя на ВМ. Разрешите входящие TCP 80 и 443. Оставьте базу, Redis и Gateway привязанными к 127.0.0.1. Порты gRPC наружу не публикуются.
2. Скопируйте проект без .env на ВМ. В корне новой установки подготовьте настройки. Замените api.example.org на собственное имя. Не запускайте генерацию заново поверх существующего тома PostgreSQL.

```bash
test ! -e .env || exit 1
umask 077
DBPASS=$(openssl rand -hex 24)
sed -e "s/^JWT_SECRET=.*/JWT_SECRET=$(openssl rand -hex 32)/" \
    -e "s/^POSTGRES_PASSWORD=.*/POSTGRES_PASSWORD=$DBPASS/" \
    -e "s/postgres:postgres@/postgres:$DBPASS@/" .env.example > .env
echo 'PUBLIC_HOST=api.example.org' >> .env
```

3. Запустите Compose с дополнительным файлом. Caddy получает сертификат для PUBLIC_HOST и пересылает запросы в Gateway. Данные сертификата сохраняются в томе caddydata.

```bash
export COMPOSE_FILE=docker-compose.yml:docker-compose.https.yml
docker compose config -q
docker compose up -d --wait --build
docker compose ps -a
docker compose logs https migrate
curl -fsS https://api.example.org/ping
```

4. Проверьте с другой машины запросы из [README](../README.md) с API=https://api.example.org. Затем [подключите таблицу](../sheets/README.md). Для остановки выполните `docker compose down` с тем же COMPOSE_FILE.

Для учебного показа используйте вымышленные данные. Регистрация открытая. Перед длительной публикацией настройте ограничение частоты запросов, резервное копирование и контроль доступа к ВМ.
