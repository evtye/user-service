# База пользователей

User Service хранит пользователей в таблице `public.users` базы `users`. При первом запуске goose создаёт таблицу, затем миграция `00002_seed_users.sql` добавляет пять вымышленных пользователей. Их фиксированные ID используются в учебных запросах и демонстрационных задачах.

| ID | Имя | Фамилия | Email | Роль | Активен |
|---:|---|---|---|---|---|
| 1 | Анна | Соколова | anna.sokolova@example.test | admin | Да |
| 2 | Иван | Петров | ivan.petrov@example.test | admin | Да |
| 3 | Мария | Орлова | maria.orlova@example.test | employee | Да |
| 4 | Павел | Волков | pavel.volkov@example.test | employee | Да |
| 5 | Елена | Смирнова | elena.smirnova@example.test | employee | Нет |

Для действий от имени начального администратора используйте заголовок `X-User-ID: 1`. ID 5 предназначен для проверки ограничений неактивного пользователя. На свежей базе первая вставка без явного ID получает 6.

Goose записывает применённую версию в `goose_db_version`. При обычном перезапуске контейнеров PostgreSQL использует прежний том, поэтому внесённые изменения имён, ролей и активности сохраняются.

Проверить фактические данные можно из корня проекта при стандартных настройках Compose.

```sh
docker compose exec users-db psql -U users -d users \
  -c 'SELECT id, first_name, last_name, email, role, is_active FROM users ORDER BY id'
```
