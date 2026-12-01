# Учебный Task Manager

User Service предоставляет REST и gRPC. Оба интерфейса используют общие правила работы с пользователями и собственную PostgreSQL. Контейнер `user-service` обслуживает запросы, контейнер `users-db` хранит данные. Схема компонентов и поток запроса описаны в [архитектуре](docs/architecture.md).


[Task Service](../task-service/README.md) запускается отдельным Compose-проектом после User Service. В его каталоге описаны общая приёмка и сброс демоданных обеих БД.

## Запуск

Из корня проекта запустите стенд в Docker Compose и дождитесь готовности обоих контейнеров.

```sh
docker compose up --build -d --wait
docker compose ps
```

| Интерфейс | С хоста | Из сети Compose |
|---|---|---|
| REST | `http://127.0.0.1:8081/api/v1/users` | `http://user-service:8081/api/v1/users` |
| Swagger UI | [Открыть Swagger UI](http://127.0.0.1:8081/swagger/) | `http://user-service:8081/swagger/` |
| OpenAPI | [Скачать OpenAPI](http://127.0.0.1:8081/openapi.yaml) | `http://user-service:8081/openapi.yaml` |
| gRPC без TLS | `127.0.0.1:9091` | `user-service:9091` |
| PostgreSQL | `127.0.0.1:5433` | `users-db:5432` |

GET `/healthz` проверяет доступность процесса, GET `/readyz` дополнительно проверяет подключение к БД. Обе проверки возвращают 200 после готовности. Для PostgreSQL используйте базу `users`, пользователя `users`, пароль `users_local` и SSL mode `disable`. Настройки psql, DataGrip и DBeaver, а также демопользователи указаны в [описании базы](docs/database.md).

## Проверить REST

В Swagger UI разверните операцию и нажмите **Try it out**. Для маршрута с `{id}` укажите ID нужного пользователя. Для POST, PATCH и DELETE заполните `X-User-ID` со значением `1` для начального администратора. Для POST и PATCH отредактируйте тело запроса. **Execute** покажет отправленный запрос, статус, заголовки и тело ответа. Правила чтения и записи описаны в [функциональных требованиях](docs/requirements.md).

```sh
curl -fsS 'http://127.0.0.1:8081/api/v1/users?role=employee&is_active=false'
curl -i http://127.0.0.1:8081/api/v1/users/5

curl -i -X POST http://127.0.0.1:8081/api/v1/users \
  -H 'Content-Type: application/json' -H 'X-User-ID: 1' -H 'X-Request-ID: demo-http-001' \
  -d '{"first_name":"Майя","last_name":"Орлова","email":"maya@example.test","role":"employee"}'
```

POST возвращает 201 и созданного пользователя. Используйте полученный `id` для PATCH и DELETE. Для деактивации отправьте PATCH с `{"is_active":false}`. DELETE возвращает 204 с пустым телом.

## Проверить GetUser

Для клиентских команд ниже нужен grpcurl. Сервер поддерживает reflection, поэтому клиент получает описание сервиса через открытое соединение.

```sh
grpcurl -plaintext 127.0.0.1:9091 list
grpcurl -plaintext 127.0.0.1:9091 describe users.v1.UserService
grpcurl -plaintext -emit-defaults -H 'x-request-id: demo-007' \
  -d '{"id":5}' 127.0.0.1:9091 users.v1.UserService/GetUser
docker compose logs user-service | grep -F demo-007
```

Для исходных демоданных последний RPC возвращает Елену Смирнову с ролью `ROLE_EMPLOYEE` и `isActive: false`. Флаг `-emit-defaults` включает отображение полей со значениями по умолчанию. Успешный ответ содержит ID, имя, фамилию, email, роль и активность.

В Postman создайте запрос gRPC к `127.0.0.1:9091`, отключите TLS, загрузите методы через Server Reflection и выберите `users.v1.UserService / GetUser`. Введите `{"id":1}` и нажмите Invoke. Для чтения можно обращаться без X-User-ID. Необязательная metadata `x-request-id` связывает RPC и SQL в логах. Сервер возвращает использованный ID в ответной metadata. Видимость тел управляется `LOG_BODIES`.

| Условие | gRPC-статус |
|---|---|
| Найден активный или неактивный пользователь | OK |
| ID ≤ 0, включая пустое сообщение | INVALID_ARGUMENT |
| Пользователь отсутствует или мягко удалён | NOT_FOUND |
| PostgreSQL недоступна | UNAVAILABLE |
| Истёк срок запроса | DEADLINE_EXCEEDED |
| Клиент отменил запрос | CANCELLED |
| Внутренняя ошибка сервиса | INTERNAL |

## Изменить Protobuf-контракт

Исходник — [user.proto](proto/users/v1/user.proto). После изменения выполните из корня проекта:

```sh
make proto
make test-user
```

`make proto` запускает в Docker protoc 3.21.12, protoc-gen-go v1.36.10 и protoc-gen-go-grpc v1.5.1. Сохраните вместе с исходником файлы `user.pb.go` и `user_grpc.pb.go` в `proto/users/v1/`. User Service подключает код gRPC из локального Go-модуля `training/proto` через `replace`. При обычной сборке используются сохранённые Go-файлы.

## Сборка и тесты

```sh
docker compose build user-service
make test-user
```

Сборка проверяет оба модуля Go и добавляет фиксированную версию Swagger UI в образ. При работе интерфейс загружает файлы с локального сервиса. `make test-user` дополнительно проверяет сервис на PostgreSQL из Compose. Тесты используют временные таблицы или отдельные схемы внутри БД, поэтому могут работать рядом с демоданными.

Для независимого запуска тестов создайте в корне файл `.env.user-test` со строкой `USERS_DB_PORT=15433`. Новый проект Compose получит собственный том и опубликует только порт тестовой PostgreSQL.

```sh
docker compose --env-file .env.user-test -p user-service-test \
  -f docker-compose.yml -f docker-compose.test.yml run --build --rm -T user-tests
docker compose --env-file .env.user-test -p user-service-test \
  -f docker-compose.yml -f docker-compose.test.yml down
```

## Конфигурация

Встроенные значения Compose приведены ниже и в шаблоне `.env.example`. Чтобы задать свои, скопируйте шаблон в `.env` и отредактируйте проектный файл.

| Переменная Compose | По умолчанию | Назначение |
|---|---|---|
| `USERS_HTTP_PORT` | `8081` | Порт HTTP и Swagger UI на хосте |
| `USERS_GRPC_PORT` | `9091` | Порт gRPC на хосте |
| `USERS_DB_PORT` | `5433` | Порт PostgreSQL на хосте |
| `USERS_DB_NAME`, `USERS_DB_USER`, `USERS_DB_PASSWORD` | `users`, `users`, `users_local` | Имя базы, логин и пароль при создании тома |
| `LOG_LEVEL` | `DEBUG` | Минимальный уровень DEBUG, INFO, WARN или ERROR |
| `LOG_BODIES` | `true` | Включает тела HTTP и gRPC в журнале |
| `LOG_SQL_PARAMS` | `true` | Включает значения аргументов SQL в журнале |
| `CORS_ORIGINS` | `http://localhost:3000,http://127.0.0.1:3000` | Разрешённые источники для запросов из браузера, через запятую |

Внутри контейнера сервис читает `HTTP_ADDR` (по умолчанию `:8081`), `GRPC_ADDR` (`:9091`) и `DATABASE_URL` либо параметры PostgreSQL `PGHOST`, `PGPORT`, `PGDATABASE`, `PGUSER`, `PGPASSWORD`, `PGSSLMODE`. В штатном запуске Compose передаёт параметры `PG*` для `users-db:5432`. Смена имени базы, пользователя или пароля в файле Compose сама по себе не обновляет существующий том.

## Логи и управление стендом

```sh
docker compose logs -f user-service
docker compose logs --no-log-prefix user-service | grep -F demo-http-001
docker compose logs --no-log-prefix user-service | grep -F demo-007
docker compose stop user-service
docker compose up -d --wait user-service
```

Один Request ID связывает `http.request` или `grpc.server.request` с `db.query`, `db.result` и ответом. Для SQL-событий успешного запроса включите `LOG_LEVEL=DEBUG`. Compose раз в пять секунд обращается к `/readyz`, поэтому в журнале регулярно видны HTTP-события и `SELECT 1`.

`docker compose down` останавливает стенд, сохраняя том с данными. **Деструктивный сброс** выполняйте, только когда нужно удалить все изменения в локальной учебной БД и заново загрузить пять исходных пользователей.

```sh
docker compose down --volumes
docker compose up --build -d --wait
```
