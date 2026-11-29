# PerkBack

**Бэкенд программы кешбэка на Go.** Подбирает выгодный вариант покупки с учётом акций, выбранных категорий и остатка месячного лимита. Кешбэк можно зарезервировать, начислить или отменить; пользователь может посмотреть лимит и историю заказов.

**Стек:** Go, gRPC/Protobuf, PostgreSQL, Kafka, Docker Compose, GitHub Actions.

## Локальный запуск

Нужны Go **1.26.6** ([`go.mod`](go.mod)), Make, Docker с Compose и CLI [`migrate`](https://github.com/golang-migrate/migrate) с поддержкой PostgreSQL. Go-сервисы запускаются на хосте, PostgreSQL и Kafka — в Docker.

### 1. Поднять PostgreSQL и Kafka

Для чистого запуска создай `.env` в корне проекта. Ниже локальные тестовые значения; если окружение уже настроено, не перезаписывай свой `.env`.

```dotenv
POSTGRES_USER=perkback
POSTGRES_PASSWORD=perkback
POSTGRES_DB=perkback_rules
RULES_DATABASE_URL=postgres://perkback:perkback@127.0.0.1:5433/perkback_rules?sslmode=disable
BENEFIT_DATABASE_URL=postgres://perkback:perkback@127.0.0.1:5433/benefit?sslmode=disable
USER_DATABASE_URL=postgres://perkback:perkback@127.0.0.1:5433/user_service?sslmode=disable
```

```bash
docker compose up -d --wait db kafka

docker compose exec -T db sh -c 'PGPASSWORD="$POSTGRES_PASSWORD" exec psql -h 127.0.0.1 -U "$POSTGRES_USER" -d "$POSTGRES_DB" -v ON_ERROR_STOP=1' <<'SQL'
SELECT format('CREATE DATABASE %I', name)
FROM (VALUES ('benefit'), ('user_service')) AS databases(name)
WHERE NOT EXISTS (SELECT 1 FROM pg_database WHERE datname = name)
\gexec
SQL

make migrate-up benefit-migrate-up user-migrate-up

docker compose exec -T kafka /opt/kafka/bin/kafka-topics.sh \
  --bootstrap-server kafka:29092 --create --if-not-exists \
  --topic promotions.event --partitions 3 --replication-factor 1
```


### 2. Запустить Go-сервисы

Из корня проекта, в трёх отдельных терминалах. **Benefit запускай после rules и user.**

```bash
# Терминал 1 — rules-service, gRPC :9091
set -a
. ./.env
set +a
go run ./services/rules-service/cmd/server -config services/rules-service/configs/local.yaml
```

```bash
# Терминал 2 — user-service, gRPC :9094
set -a
. ./.env
set +a
go run ./services/user-service/cmd/server -config services/user-service/configs/local.yaml
```

```bash
# Терминал 3 — benefit-service, gRPC :9090
set -a
. ./.env
set +a
make run
```

## Демо: два заказа, один лимит

Когда сервисы запущены, из корня проекта:

```bash
make demo
```

Демо создаёт тестового пользователя и выбирает категорию с кешбэком 5%. Подготовительный заказ оставляет **60 ₽** доступного лимита. Затем два заказа одновременно пытаются получить по **50 ₽**: один резервирует **50 ₽**, другой — **10 ₽**. В каком порядке — зависит от того, какой запрос первым получит блокировку.

Повтор заказа возвращает прежнюю сумму. В конце доступно **0 ₽**, а в истории ровно три записи: подготовительный резерв и два новых. Демо обращается к gRPC API, не пишет напрямую в БД и не требует `grpcurl` или `jq`. При расхождении с ожидаемым результатом команда завершается с ошибкой. Каждый запуск использует новый ID, тестовые записи остаются в локальной БД.

Проверить историю отдельно можно через `grpcurl`: подставь ID, который напечатало демо.

```bash
grpcurl -plaintext -import-path api/proto -proto benefit/v1/benefit.proto \
  -d '{"user_id":"<ID из make demo>","page_size":2}' \
  localhost:9090 benefit.v1.BenefitService/ListCashbackReservations
```

Для следующей страницы передай полученный `nextPageToken` в поле `page_token`. Пустой или отсутствующий токен в ответе означает конец истории.

## API и порты

| Сервис | Локальный gRPC | Методы |
|---|---|---|
| [`benefit-service`](api/proto/benefit/v1/benefit.proto) | `localhost:9090` | `CalculateBenefit`, `ReserveCashback`, `ConfirmCashback`, `CancelCashback`, `GetMonthlyLimit`, `ListCashbackReservations` |
| [`rules-service`](api/proto/rules/v1/rules.proto) | `localhost:9091` | `CreatePromotion`, `GetAllPromotions` |
| [`user-service`](api/proto/user/v1/user.proto) | `localhost:9094` | `GetProfile`, `SetSelectedCategories` |

PostgreSQL доступен с хоста на `localhost:5433`, Kafka — на `localhost:9092`. В benefit есть HTTP-ручка `http://localhost:8080/health`. Kafka UI можно запустить отдельно: `docker compose up -d kafka-ui`, затем открыть `http://localhost:8082`.

## Бизнес-правила

- **Ставки.** Базовый кешбэк — **1%**. Пользователь может выбрать до пяти категорий. Для покупки в выбранной категории ставка каждого варианта повышается до **5%** в локальной конфигурации, если она была ниже. Более высокая ставка акции сохраняется; ставки не складываются.
- **Расчёт.** Кешбэк считается от суммы после скидки, дробная часть копейки отбрасывается. При резервировании сравнивается `скидка + min(кешбэк, доступный остаток)`.
- **Лимит.** По умолчанию **1 000 ₽** на пользователя за календарный месяц в UTC. Доступный остаток — общий лимит минус зарезервированный и начисленный кешбэк.
- **Состояния.** `reserved` занимает часть лимита; `credited` означает начисление и не меняет доступный остаток; `canceled` освобождает резерв. Сумма отменённой записи в истории не означает начисление.
- **Деньги в API.** Суммы передаются целыми числами в копейках (`int64` в Protobuf, строки в JSON от `grpcurl`). Рубли для отображения форматирует клиент.

## Архитектура

```mermaid
flowchart LR
    C["Клиент / make demo"] -->|gRPC| B["benefit-service"]
    C -->|gRPC| U["user-service"]
    B -->|Выбранные категории, gRPC| U
    B -->|Загрузка акций при старте, gRPC| R["rules-service"]
    R -->|События из outbox| K["Kafka: promotions.event"]
    K -->|Обновления акций| B
    R --> RD[("perkback_rules")]
    U --> UD[("user_service")]
    B --> BD[("benefit")]
```

Это три отдельные базы данных в одном локальном контейнере PostgreSQL. gRPC-контракты лежат в [`api/proto`](api/proto), миграции — рядом с каждым сервисом в `services/*/migrations`.

- **Rules** хранит акции. Акция и запись в transactional outbox сохраняются в одной транзакции; воркер публикует событие в Kafka. Доставка — *at least once*: повторная доставка безопасна для кэша акций, потому что benefit обновляет правило по ID.
- **User** хранит выбранные категории и отдаёт профиль через gRPC.
- **Benefit** считает варианты покупки. При резервировании блокирует строку месячного лимита (`FOR UPDATE`), выбирает выгодный вариант с учётом остатка и сохраняет результат в одной транзакции. Повтор по `order_id` возвращает сохранённые суммы без нового резерва. Подтверждение переносит сумму из резерва в начисления, отмена освобождает лимит.
- **Сбой user-service.** Предварительный расчёт возвращает обычную ставку со статусом `UNAVAILABLE`. Новый резерв в этом случае не создаётся; повтор уже сохранённого резерва, подтверждение и отмена от user-service не зависят.

## Проверки

```bash
make check

# С запущенными локальными PostgreSQL и Kafka:
. ./.env
TEST_DATABASE_URL="$BENEFIT_DATABASE_URL" make test-postgres
TEST_KAFKA_BROKERS=localhost:9092 make test-kafka
```

PostgreSQL-тесты используют временные схемы и проверяют конкурентные резервы, откаты, идемпотентные повторы и пагинацию истории. Kafka-тесты используют отдельные топики и группы потребителей. В [GitHub Actions](.github/workflows/ci.yaml) интеграционные тесты запускаются с `-race` на чистых контейнерах.

## Известные ограничения

- API предназначен для локального запуска и внутренней интеграции: `user_id` в запросе не заменяет аутентификацию. Не выставляй сервис напрямую в интернет.
- Неиспользованные резервы не истекают автоматически: заказ нужно подтвердить или отменить.
- `CalculateBenefit` даёт предварительную оценку без месячного лимита. Итоговый выбор с учётом остатка происходит в `ReserveCashback`.
- Кэш акций хранится в памяти каждого экземпляра benefit. Kafka распределяет разделы топика между участниками одной consumer group, поэтому при запуске нескольких экземпляров в общей группе не все получат каждое обновление. Текущая конфигурация рассчитана на один экземпляр benefit.
- HTTP `/health` показывает, что HTTP-обработчик отвечает, но не проверяет доступность gRPC, PostgreSQL и Kafka.
