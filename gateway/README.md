# Gateway

[Запуск и примеры curl](../README.md) · [OpenAPI](../docs/openapi.json) · [HTTPS](README_DEPLOY.md)

При старте Gateway создаёт gRPC-клиенты по LEDGER_ADDR и AUTH_ADDR. Маршруты и DTO находятся в internal/api. После проверки подписи, срока, издателя, аудитории и идентификатора JWT Gateway передаёт пользователя в метаданных gRPC. Внешний заголовок x-user-id игнорируется.

Ошибки InvalidArgument дают HTTP 400, Unauthenticated — 401, AlreadyExists, Aborted и FailedPrecondition — 409, DeadlineExceeded и Canceled — 504. Остальные ошибки дают 500. Успешная выгрузка CSV имеет тип text/csv, остальные ответы — application/json.
