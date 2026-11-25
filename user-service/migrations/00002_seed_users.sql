-- +goose Up
LOCK TABLE users IN SHARE ROW EXCLUSIVE MODE;

INSERT INTO users (id, first_name, last_name, email, role, is_active)
VALUES
    (1, 'Анна',  'Соколова',  'anna.sokolova@example.test',  'admin',    true),
    (2, 'Иван',  'Петров',    'ivan.petrov@example.test',    'admin',    true),
    (3, 'Мария', 'Орлова',    'maria.orlova@example.test',   'employee', true),
    (4, 'Павел', 'Волков',    'pavel.volkov@example.test',   'employee', true),
    (5, 'Елена', 'Смирнова',  'elena.smirnova@example.test', 'employee', false);

-- Explicit IDs bypass identity. Preserve larger IDs and sequence values on upgrade.
SELECT setval(
    'users_id_seq',
    GREATEST((SELECT max(id) FROM users), (SELECT last_value FROM users_id_seq))
);

-- +goose Down
DELETE FROM users WHERE id IN (1, 2, 3, 4, 5);
