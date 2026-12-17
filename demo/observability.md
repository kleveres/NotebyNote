# Наблюдение за БД на защите (NoteByNote)

Команды для показа SQL-запросов и состояния БД в реальном времени.
Все запускаются из каталога `NotebyNote/`.

## 0. Включить логирование всех SQL (один раз, до демо)

```shell
docker compose exec -T postgres psql -U notebynote -d notebynote \
  -c "ALTER SYSTEM SET log_statement = 'all';" \
  -c "ALTER SYSTEM SET log_parameter_max_length = 0;" \
  -c "SELECT pg_reload_conf();"
```

`log_parameter_max_length = 0` включает вывод реальных значений параметров
(`DETAIL: parameters: $1 = 'demo_user', ...`) в логе — иначе видны только `$1,$2`.

> Замечание для защиты: в логе будут видны `token_hash` сессий и IP. Это ок для демо;
> в проде `log_statement=all` не включают (безопасность + производительность).

Отключить обратно (после демо):
```shell
docker compose exec -T postgres psql -U notebynote -d notebynote \
  -c "ALTER SYSTEM SET log_statement = 'none';" \
  -c "ALTER SYSTEM SET log_parameter_max_length = -1;" \
  -c "SELECT pg_reload_conf();"
```

## 1. ПОТОК SQL-запросов в реальном времени (главное окно)

Открой ОТДЕЛЬНЫЙ терминал и оставь его — сюда сыпятся все запросы приложения:

```shell
docker compose logs -f postgres | grep -E 'statement:|execute |ERROR'
```

Что увидишь при каждом действии в UI: `begin` → `SELECT`/`INSERT`/`UPDATE` → `commit`,
с реальными параметрами (`$1=$2=...`).

## 2. СОСТОЯНИЕ ТАБЛИЦ (снимок данных)

```shell
docker compose exec -T postgres psql -U notebynote -d notebynote -c "
SELECT 'users' t, count(*) FROM users
UNION ALL SELECT 'folders', count(*) FROM folders
UNION ALL SELECT 'notes', count(*) FROM notes
UNION ALL SELECT 'note_versions', count(*) FROM note_versions
UNION ALL SELECT 'note_collaborators', count(*) FROM note_collaborators
UNION ALL SELECT 'tags', count(*) FROM tags
UNION ALL SELECT 'note_tags', count(*) FROM note_tags
UNION ALL SELECT 'sessions', count(*) FROM sessions;"
```

Заметки со всеми статусами:
```shell
docker compose exec -T postgres psql -U notebynote -d notebynote -c "
SELECT id, author_id, title, status, is_verified, block_reason, current_version
FROM notes ORDER BY id;"
```

Пользователи, страйки, бан:
```shell
docker compose exec -T postgres psql -U notebynote -d notebynote -c "
SELECT id, nickname, role, strikes_count, is_banned, registration_ip, last_login_ip
FROM users ORDER BY id;"
```

История версий конкретной заметки:
```shell
docker compose exec -T postgres psql -U notebynote -d notebynote -c "
SELECT note_id, version_number, editor_id, left(title_prev,30) title_prev, created_at
FROM note_versions ORDER BY note_id, version_number;"
```

Совместный доступ:
```shell
docker compose exec -T postgres psql -U notebynote -d notebynote -c "
SELECT note_id, user_id, permission, granted_at FROM note_collaborators ORDER BY note_id;"
```

## 3. АКТИВНЫЕ ЗАПРОСЫ / СЕССИИ (что выполняется прямо сейчас)

```shell
docker compose exec -T postgres psql -U notebynote -d notebynote -c "
SELECT pid, state, wait_event_type, wait_event,
       left(query, 80) AS query, now() - query_start AS duration
FROM pg_stat_activity
WHERE datname = 'notebynote' AND state <> 'idle'
ORDER BY query_start;"
```

## 4. БЛОКИРОВКИ / ТРАНЗАКЦИИ (демонстрация FOR UPDATE из T2/T3/T5/T6)

Показать активные блокировки строк:
```shell
docker compose exec -T postgres psql -U notebynote -d notebynote -c "
SELECT l.locktype, l.relation::regclass AS table, l.mode, l.granted,
       a.state, left(a.query, 60) AS query
FROM pg_locks l
JOIN pg_stat_activity a ON a.pid = l.pid
WHERE a.datname = 'notebynote' AND l.locktype = 'tuple'
ORDER BY l.granted;"
```

## 5. Схема БД (показать ограничения из ТЗ)

Список таблиц:
```shell
docker compose exec -T postgres psql -U notebynote -d notebynote -c "\dt"
```

Ограничения (CHECK/FK/уникальные индексы):
```shell
docker compose exec -T postgres psql -U notebynote -d notebynote -c "
SELECT conname, contype, pg_get_constraintdef(oid)
FROM pg_constraint
WHERE conrelid::regclass::text IN ('users','folders','notes','note_versions','note_collaborators','tags','note_tags','sessions')
ORDER BY conrelid::regclass::text, contype;"
```

Индексы (в т.ч. частичный индекс очереди модерации):
```shell
docker compose exec -T postgres psql -U notebynote -d notebynote -c "
SELECT tablename, indexname, indexdef FROM pg_indexes
WHERE schemaname = 'public' ORDER BY tablename, indexname;"
```

## 6. Что показывать в связке «действие в UI → запрос в логе → состояние БД»

| Действие в UI | Что искать в логе SQL | Что смотреть в БД |
|---|---|---|
| Логин | `SELECT users`, `UPDATE last_login_ip`, `INSERT sessions` | users.last_login_ip, sessions |
| Создание заметки | `SELECT users FOR UPDATE`, `INSERT notes`, `INSERT note_tags` | notes (status=private, version=1) |
| Редактирование | `SELECT notes FOR UPDATE`, `INSERT note_versions`, `UPDATE notes` | notes.current_version+1, note_versions |
| Откат версии | `INSERT note_versions` (бэкап), `UPDATE notes` | note_versions растёт |
| Выдача доступа | `SELECT notes FOR UPDATE`, `INSERT note_collaborators`, `UPDATE notes` (private→shared) | notes.status, note_collaborators |
| Отзыв последнего | `DELETE note_collaborators`, `UPDATE notes` (shared→private) | notes.status=private |
| Блокировка (модератор/MCP) | `SELECT notes FOR UPDATE`, `SELECT users FOR UPDATE`, `UPDATE notes`, `UPDATE users (strikes+1)` | notes.status=blocked, users.strikes_count |
| Снятие блокировки | `UPDATE notes`, `UPDATE users (strikes-1)` | notes.status=shared, is_verified=true |
| Бан | `UPDATE users is_banned`, `DELETE sessions` | users.is_banned, sessions |

## 7. MCP-модерация (отдельный сервис, тот же moderation-store)

```shell
cd backend
# очередь непроверенных
MCP_ADDR=127.0.0.1:8082 go run ./cmd/mcpcheck -call list_unverified_notes -args '{"limit":10}'
# проверить заметку 5
MCP_ADDR=127.0.0.1:8082 go run ./cmd/mcpcheck -call verify_note -args '{"note_id":5}'
```
При этом в логе postgres увидишь те же запросы, что и от веб-модератора.