# Auth

[Запуск и переменные](../README.md) · [gRPC-контракт](../proto/auth/v1/auth.proto)

Методы Register и Login принимают email и пароль. internal/account нормализует адрес, проверяет ввод и хеш bcrypt, выпускает JWT HS256 с идентификатором пользователя в sub. internal/pg хранит уникальные адреса и хеши в PostgreSQL. internal/rpc переводит ошибки в статусы gRPC. Секрет JWT_SECRET общий с Gateway. При смене ключа ранее выданные токены перестают проходить проверку.
