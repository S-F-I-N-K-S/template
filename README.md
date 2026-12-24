# TripGo — Trip Service

Сервис поездок: принимает запросы на создание, получение и завершение
поездки, сохранение и чтение координат маршрута, хранит данные в
PostgreSQL. Два равноправных транспорта — HTTP и gRPC — работают поверх
одного и того же набора сценариев (`internal/usecase`). Отдельный компонент
(`internal/worker/positions`) опрашивает через Push Service поездки, от
которых давно не было координат — подробности в разделе «Опрос устаревших
поездок» ниже. Публикация и чтение событий о поездках идут через Kafka —
подробности в разделе «Kafka» ниже.

## Запуск

Нужны: Go 1.27+, `tripgoctl`, Docker (для локального окружения).

1. Поднять окружение:

```bash
   tripgoctl cluster start
   tripgoctl environment start
   tripgoctl connect
```

   Эта команда сгенерирует `.env` в корне репозитория с актуальными адресами
   PostgreSQL, Push Service, Kafka/Redpanda и настройками OpenTelemetry —
   используйте его, а не `.env.example`. Состав окружения — в
   `environment.toml`; `tripgoctl connect` печатает ссылки на Jaeger и
   Grafana.

2. Накатить миграции:

```bash
   make migrate
```

3. Запустить сервис:

```bash
   make run
```

   HTTP слушает `HTTP_ADDR` (по умолчанию `:8080`), gRPC — `GRPC_ADDR`
   (по умолчанию `:9091`).

4. Проверить HTTP:

```bash
   curl -sS localhost:8080/health
   curl -sS localhost:8080/ready

   TRIP_ID=$(curl -sS -X POST localhost:8080/api/v1/trips \
     -H 'content-type: application/json' \
     -d '{"user_id":"5cb72c04-7650-45c9-a79b-bcdba0631e0c",
          "driver_id":"8860b315-ec86-42eb-a17c-7c163d721ff5",
          "start_point":{"latitude":59.9398,"longitude":30.3146},
          "end_point":{"latitude":59.9290,"longitude":30.3626},
          "price":1450}' | tee /dev/stderr | jq -r '.id')

   curl -sS -X POST "localhost:8080/api/v1/trips/$TRIP_ID/positions" \
     -H 'content-type: application/json' \
     -d '{"coordinates":{"latitude":59.9350,"longitude":30.3200},
          "recorded_at":"2026-10-27T12:00:00Z"}' | jq

   curl -sS "localhost:8080/api/v1/trips/$TRIP_ID/positions" | jq
```

   Проверить gRPC:

```bash
   grpcurl -plaintext localhost:9091 list
   grpcurl -plaintext localhost:9091 grpc.health.v1.Health/Check
   grpcurl -plaintext -d '{"user_id":"...","driver_id":"...","start_point":{...},"end_point":{...},"price":1000}' \
     localhost:9091 tripgo.trip.v1.TripService/CreateTrip
```

## Makefile

`.env` подхватывается автоматически (`-include .env` + `export`).

| Цель | Что делает |
|---|---|
| `make generate` | генерирует типы и серверный интерфейс из `contracts/openapi/trip-service.openapi.yaml`, protobuf/gRPC-код из `contracts/proto` (`generate-proto`), затем `go generate ./...` (моки) |
| `make generate-proto` | только protobuf/gRPC-код; `protoc-gen-go`/`protoc-gen-go-grpc` — tool-зависимости в `go.mod` (как `mockgen`/`goose`), версии плагинов берутся из `go.mod`/`go.sum`, а не прибиты в Makefile; собираются в `./bin` (не коммитится) |
| `make migrate` | накатывает миграции (алиас `migrate-up`) |
| `make migrate-down` | откатывает последнюю миграцию |
| `make migrate-status` | статус миграций |
| `make run` | запускает сервис локально |
| `make fmt` | форматирование (`golangci-lint fmt`) |
| `make lint` | `golangci-lint run ./...` (нужен golangci-lint v2) |
| `make test` | unit-тесты с `-race` и покрытие `usecase` + `domain` |
| `make test-integration` | интеграционные тесты (`-tags integration`), нужны накатанные миграции и `.env` |

## Переменные окружения

| Переменная | Обязательна | По умолчанию | Что означает |
|---|---|---|---|
| `HTTP_ADDR` | нет | `:8080` | адрес, на котором слушает HTTP-сервер |
| `GRPC_ADDR` | нет | `:9091` | адрес, на котором слушает gRPC-сервер |
| `LOG_LEVEL` | нет | `info` | уровень логирования (`debug`, `info`, `warn`, `error`); неверное значение — ошибка старта |
| `SHUTDOWN_TIMEOUT` | да | — | сколько ждать активные запросы/фоновые процессы при graceful shutdown |
| `HTTP_READ_TIMEOUT` | нет | `5s` | таймаут чтения запроса |
| `HTTP_READ_HEADER_TIMEOUT` | нет | `3s` | таймаут чтения заголовков |
| `HTTP_WRITE_TIMEOUT` | нет | `10s` | таймаут записи ответа |
| `HTTP_IDLE_TIMEOUT` | нет | `60s` | таймаут простаивающего keep-alive соединения |
| `DATABASE_URL` | да | — | строка подключения к PostgreSQL, подставляется `tripgoctl` |
| `DATABASE_MAX_CONNS` | да | — | максимальный размер пула соединений |
| `DATABASE_MIN_CONNS` | да | — | минимальный размер пула соединений |
| `DATABASE_MAX_CONN_LIFETIME` | да | — | максимальное время жизни соединения в пуле |
| `DATABASE_CONNECT_TIMEOUT` | да | — | таймаут установления соединения с БД при старте |
| `DATABASE_QUERY_TIMEOUT` | да | — | таймаут на каждый отдельный запрос к БД |
| `SERVICE_VERSION` | нет | `dev` | значение атрибута ресурса `service.version` |
| `OTEL_SERVICE_NAME` | нет | — | имя сервиса в телеметрии (читает SDK) |
| `OTEL_EXPORTER_OTLP_ENDPOINT` | да | — | адрес OTLP-коллектора, подставляется `tripgoctl` |
| `OTEL_EXPORTER_OTLP_PROTOCOL` | нет | `http/protobuf` | протокол экспорта; поддержан только `http/protobuf` |
| `OTEL_RESOURCE_ATTRIBUTES` | нет | — | дополнительные атрибуты ресурса (`service.namespace`, `deployment.environment`) |
| `OTEL_TRACES_SAMPLER` | нет | — | сэмплер трейсов (читает SDK) |
| `POSITION_CHECK_INTERVAL` | нет | `30s` | период тикера сканера устаревших поездок |
| `POSITION_STALE_AFTER` | нет | `60s` | после какого простоя без координат поездка считается устаревшей |
| `POSITION_WORKERS` | нет | `4` | число воркеров, опрашивающих Push Service |
| `POSITION_QUEUE_SIZE` | нет | `100` | размер буфера очереди опроса |
| `PUSH_GRPC_ADDR` | да | — | адрес Push Service (gRPC), подставляется `tripgoctl` |
| `PUSH_REQUEST_TIMEOUT` | нет | `1s` | таймаут одного запроса к Push Service (без ретраев) |
| `BROKER_BROKERS` | да | — | список брокеров Kafka/Redpanda через запятую |
| `TRIP_EVENTS_TOPIC` | нет | `trip.events.v1` | топик для `TripCompletedEvent` |
| `EVENT_PUBLISH_TIMEOUT` | нет | `2s` | таймаут публикации `TripCompletedEvent`; не зависит от дедлайна исходного запроса — недоступный брокер не должен подвешивать ответ на `FinishTrip` |
| `TRIP_COMMANDS_TOPIC` | нет | `trip.commands.v1` | топик с командами на создание поездки |
| `TRIP_COMMANDS_DLQ_TOPIC` | нет | `trip.commands.v1.dlq` | DLQ для `trip.commands.v1` |
| `CONSUMER_GROUP` | нет | `trip-service` | consumer-группа для `trip.commands.v1` |
| `CONSUMER_LAG_INTERVAL` | нет | `15s` | период пересчёта метрики лага консьюмера |

## gRPC

Второй транспорт поверх тех же usecase, что и HTTP (`tripgo.trip.v1.TripService`,
`contracts/proto/trip/v1/trip_service.proto`): `CreateTrip`, `GetTrip`,
`FinishTrip`, `AddPosition`, `ListPositions`. `ListPositions` дополнительно
поддерживает `from`/`to`/`limit` — фильтрация сделана на транспортном уровне
(`internal/grpc/trip/listpositions`), сам usecase не знает ни про HTTP, ни про
gRPC.

Ошибки маппятся в gRPC-коды в одном месте, `internal/grpc/grpcerror`:

| Ошибка домена | gRPC код |
|---|---|
| `ValidationError` | `INVALID_ARGUMENT` |
| `ErrTripNotFound` | `NOT_FOUND` |
| `ErrTripCompleted` (повторный finish/position на завершённой поездке) | `FAILED_PRECONDITION` |
| `ErrDriverBusy` (конфликт — активная поездка у водителя) | `ALREADY_EXISTS` |
| что угодно ещё | `INTERNAL` (текст наружу не уходит, только в лог) |

Health (`grpc.health.v1.Health`) и server reflection включены — команды для
проверки см. в разделе «Запуск» выше.

Метрики gRPC (`internal/infra/telemetry/metrics_grpc.go`) — по
`docs/observability.md` §4: `rpc.server.duration` (histogram, секунды),
лейблы `rpc.method` и `rpc.grpc.status_code` (числовой код, не строка).
Контракт не заводит отдельного `rpc.service` — сервис и метод остаются одной
строкой в `rpc.method` (у TripGo сейчас всё равно только один gRPC-сервис).

### Push-гейтвей

`internal/gateway/push` — gRPC-клиент к Push Service (`RequestPosition`),
одно соединение на всё время жизни процесса. `UNAVAILABLE`/
`DEADLINE_EXCEEDED`/`RESOURCE_EXHAUSTED` трактуются как «сервис недоступен»
(`ErrUnavailable`), остальное — как «запрос отклонён» (`ErrRejected`); коды
различаются в логах и метрике `tripgo.push.requested{result}`.

## Kafka: события и команды

### `trip.events.v1` — `TripCompletedEvent`

Публикуется из `usecase/trip/finish` (`internal/events`), **после** коммита
транзакции — то есть только за реально завершённую поездку. Ключ — `trip_id`.
Публикация всегда укладывается в `EVENT_PUBLISH_TIMEOUT`, независимо от
дедлайна исходного запроса. Ошибка публикации не возвращается клиенту (ни
HTTP, ни gRPC): логируется, считается в `tripgo.events.published{event_type,
result}` (`result` = `ok`/`error`) и на этом всё.

**Честно о гарантиях.** Это не exactly-once и даже не гарантированное
at-least-once: если процесс упадёт между коммитом транзакции и вызовом
`Producer.Publish`, либо публикация не уложится в таймаут, событие
потеряется безвозвратно — повторной отправки нет. Закрывает это
transactional outbox (класть событие в БД в той же транзакции, что и финиш
поездки, и публиковать отдельным процессом) — это следующий шаг, которого
пока нет.

### `trip.commands.v1` → поездка

`internal/consumer/tripcommands` читает команды на создание поездки и
переиспользует тот же `usecase/trip/create`, которым пользуется HTTP и
gRPC — никакой отдельной копии бизнес-логики. Ключ — `driver_id`: команды
одного водителя всегда попадают в одну партицию и обрабатываются по порядку
одним консьюмером, это и делает безопасной простую схему идемпотентности
ниже.

**Идемпотентность.** Таблица `processed_commands` (`command_id → trip_id`) —
инбокс. В одной транзакции с созданием поездки: если `command_id` уже
встречался — поездка не создаётся повторно (`result=duplicate`); если нет —
создаём поездку и тут же фиксируем `command_id` за ней.

**Обработка ошибок.** Ретраев нет: любая ошибка (невалидный JSON, отсутствие
`command_id`, конфликт — водитель уже занят другой поездкой, любая другая
ошибка) отправляет исходное сообщение в `trip.commands.v1.dlq` as-is, плюс
заголовки `dlq.reason`, `dlq.error`, `dlq.original_topic/partition/offset`,
`dlq.occurred_at`. Оффсет коммитится вручную и только после того, как
сообщение обработано **или** успешно уехало в DLQ — иначе оно не теряется и
придёт повторно. Партиции обрабатываются независимо (горутина на партицию в
каждой пачке), внутри одной партиции — строго по порядку.

Если конкретную запись не получилось ни обработать-и-закоммитить, ни
отправить в DLQ, ни закоммитить уже после DLQ — `return` внутри обработки
партиции останавливает её на этой записи, но сам по себе не перематывает
позицию чтения: `PollFetches` уже отдал нам эту запись (и всё, что шло за
ней в этой же пачке) и просто не станет вычитывать их заново только потому,
что мы их не закоммитили. Поэтому такая запись явно "отматывается" назад —
`kgo.Client.SetOffsets` переставляет позицию чтения партиции на её offset,
чтобы следующий `PollFetches` вычитал её заново, — в рамках текущего запуска
процесса, а не только после рестарта или ребаланса. Делается это не из
конкурентных per-partition горутин и не одновременно с коммитом, как прямо
просит документация `franz-go`: все отмотки по пачке собираются и
применяются одним вызовом `SetOffsets` в `Run`, уже после того как вся пачка
обработана и закоммичена.

Клиент создан с `kgo.BlockRebalanceOnPoll` — ребаланс группы стоит на паузе,
пока явно не вызван `AllowRebalance()` (после `SetOffsets`, то есть ровно
тогда, когда пачка полностью обработана: каждая запись либо закоммичена,
либо явно отмотана назад). Без этого ребаланс мог бы забрать у нас партицию
посреди обработки сообщения, и коммит (или `SetOffsets`) ушёл бы уже не за
ту партицию, которой мы владеем, — либо отклонился бы брокером, либо
закоммитил офсет поверх того, что параллельно обрабатывает другой инстанс.

Остановка чтения и завершение текущего сообщения — два разных по смыслу
таймаута, и смешивать их нельзя. Отмена `ctx` останавливает только чтение:
проверяется перед тем, как взять следующую запись или вызвать очередной
`PollFetches`, — новое сообщение из уже полученной пачки не начинается, а
следующий `PollFetches` не вызывается вовсе. Но уже начатая обработка
(`Handle`, запись в DLQ, коммит офсета) не должна при этом оборваться
на середине: если отдать ей тот же отменённый `ctx`, нормальная обработка
может прерваться и уйти в DLQ как ошибочная просто потому, что сервис
останавливается, — а это не ошибка обработки. Поэтому текущая запись
обрабатывается на контексте, отвязанном от отмены родителя, но ограниченном
собственным таймаутом (тот же `SHUTDOWN_TIMEOUT`, которым ограничен весь
graceful shutdown): команда и её коммит должны успеть завершиться в его
пределах — не быть оборванными мгновенно, но и не виснуть бесконечно, если
обработка где-то застряла.

Метрики: `tripgo.commands.consumed{result}` (`result` = `ok`/`duplicate`/
`dlq` — более тонкая причина ухода в DLQ видна в логе и в заголовках самого
DLQ-сообщения, не в лейбле метрики), `tripgo.consumer.lag` (сумма
непрочитанных сообщений по партициям, через `kadm`, раз в
`CONSUMER_LAG_INTERVAL`), `messaging.publish.duration{messaging.destination.name}`
(публикация в любой топик — и `trip.events.v1`, и DLQ, оба идут через один
`internal/infra/kafka.Producer`).

`result="dlq"` считает не `tripcommands.Handler` (в момент, когда он решил,
что сообщение нужно отправить в DLQ — то есть ещё до самой отправки), а
generic `internal/infra/kafka.Consumer`, и только после того, как публикация
в DLQ реально подтвердилась. Если отправка в DLQ не удастся, оффсет не
коммитится, Handle будет вызван заново при редоставке — инкремент в момент
решения дал бы либо ложный счёт без реальной доставки, либо задвоение при
повторе.

Все имена и лейблы метрик лабораторной работы 4 — по `docs/observability.md`
§4: серверные и клиентские gRPC-вызовы меряются одним и тем же
`rpc.server.duration`/`rpc.client.duration` с лейблами `rpc.method` и
`rpc.grpc.status_code` (клиентский — на соединении к Push Service, через
`grpcinterceptor.ClientMetrics`). Дополнительно к контракту заведены
`rpc.server.active_requests` (как `http.server.active_requests` у
HTTP-метрик) и `tripgo.push.requested{result}` (более дробная причина отказа
исходящего вызова к Push Service: `unavailable`/`deadline_exceeded`/
`resource_exhausted`/`rejected`) — контракт явно разрешает свои
дополнительные сигналы.


## Решения

### Уровень изоляции транзакций

Выбран `READ COMMITTED` (задаётся явно в `Manager.Do`). Его достаточно:
инвариант «у водителя не больше одной активной поездки» обеспечивается не
уровнем изоляции, а частичным уникальным индексом
`trips_one_active_per_driver_idx` на `(driver_id) WHERE status = 'active'` —
конкурентная вставка гарантированно даёт одну успешную запись и одну ошибку
`23505` независимо от уровня изоляции. Более строгий уровень
(`REPEATABLE READ`/`SERIALIZABLE`) добавил бы риск serialization failure и
необходимость ретраев, не давая здесь дополнительных гарантий.

### Менеджер транзакций

`internal/infra/postgres/transaction.Manager.Do(ctx, fn)`:

- открывает транзакцию (`BeginTx` с `IsoLevel: ReadCommitted`) и кладёт её в
  контекст под приватным ключом;
- вызывает `fn` с этим контекстом; вложенный вызов `Do` находит транзакцию в
  контексте и переиспользует её, не открывая вторую — это используют, в
  частности, `tripcommands`-консьюмер и `usecase/trip/create`, вызываемый
  из него;
- `fn` вернула `nil` → `COMMIT`; вернула ошибку → `ROLLBACK`, ошибка
  пробрасывается вызывающему; паника → `ROLLBACK`, паника пробрасывается
  дальше;
- репозитории (`internal/repository/trip`) достают исполнителя
  запроса через `transaction.QuerierFromContext(ctx, pool)`: есть транзакция в
  контексте — работают через неё, нет — через пул напрямую. Транзакция не
  передаётся аргументом метода репозитория, бизнес-код про `pgx` не знает.

Создание поездки (usecase `internal/usecase/trip/create`) выполняется одним
`Do`: `INSERT` в `trips` и `INSERT` в `trip_status_history`. Проверено
вручную: если уронить второй `INSERT`, откатывается и первый — в `trips`
ничего не остаётся.

### Запрет двух активных поездок у одного водителя

Ограничение закреплено в БД, а не в коде:

```sql
CREATE UNIQUE INDEX trips_one_active_per_driver_idx
    ON trips (driver_id)
    WHERE status = 'active';
```

Нарушение уникальности при конкурентной вставке возвращает код ошибки
PostgreSQL `23505`, который `Repository.Save` превращает в доменную
ошибку `trip.ErrDriverBusy` → HTTP `409 driver_busy` / gRPC `ALREADY_EXISTS`.
При 20 параллельных попытках создать поездку одному водителю ровно одна
получает успех, остальные — конфликт.

### Защита от гонки при завершении поездки

`Finish` использует условный `UPDATE`:

```sql
UPDATE trips SET status = 'completed', finished_at = $1, updated_at = now()
WHERE id = $2 AND status = 'active';
```

Если `RowsAffected() == 0`, это либо «поездки нет», либо «уже завершена» — эти
случаи различаются дополнительным чтением по `id`, чтобы вернуть правильный
код (`404`/`NOT_FOUND` или `409`/`FAILED_PRECONDITION`). При двух конкурентных
`finish` только один запрос находит строку в статусе `active` и обновляет её
(PostgreSQL держит блокировку строки и переоценивает `WHERE` после её
получения); второй видит 0 затронутых строк и получает конфликт. `finished_at`
не перезаписывается.

### Сохранение координаты: атомарность и устойчивость к опозданиям

`AdvanceLastPositionAt` (`internal/repository/trip/positions.go`) и
`Repository.Save` (`internal/repository/position`) выполняются одним `Do`
(usecase `internal/usecase/trip/position/save`):

```sql
UPDATE trips
SET last_position_at = CASE
        WHEN last_position_at IS NULL OR last_position_at < $2 THEN $2
        ELSE last_position_at
    END,
    updated_at = now()
WHERE id = $1 AND status = 'active';
```

Это условный `UPDATE` того же вида, что и у `Finish`: `WHERE status = 'active'`
за один запрос отличает «поездки нет» от «поездка завершена» (0 затронутых
строк → дополнительное чтение по `id`, как в `Finish`, различает коды), а
сравнение времени — `CASE WHEN ... < $2` — сделано в самом запросе, а не
чтением значения в Go с последующей записью. Поэтому опоздавшая координата,
пришедшая позже уже сохранённой свежей, не может «состарить» поездку:
проверено интеграционным тестом
(`TestRepository_AdvanceLastPositionAt_IgnoresOlderTimestamp`). `UPDATE`
удерживает блокировку строки `trips` до конца транзакции, поэтому
конкурентный `Finish` той же поездки ждёт её коммита — `INSERT` в
`trip_positions`, который выполняется следом в той же транзакции, не может
попасть в уже завершённую поездку (а при откате транзакции не остаётся и
сама координата — `TestSavePosition_RolledBackWhenTripCompleted`).

### Опрос устаревших поездок (сканер + worker pool)

`internal/worker/positions.Pool` — отдельный компонент с собственным
жизненным циклом (`Start`/`Stop`), без зависимости от `pgx`/`chi`/HTTP:
интерфейсы `lister` (выборка устаревших поездок) и `pusher` (гейтвей в Push
Service) объявлены в его `contract.go`, конкретные реализации подставляет
`container.go`.

Схема потока — сканер → дедуп → очередь → воркеры → гейтвей:

```
сканер (тик POSITION_CHECK_INTERVAL)
  → ListStaleActive(POSITION_STALE_AFTER, now) по trips
  → dedup-структура (map + mutex): уже в очереди/обработке? — да: duplicate
  → очередь (буферизованный канал, POSITION_QUEUE_SIZE)          — полна: dropped
  → POSITION_WORKERS воркеров разбирают очередь
  → gateway/push → Push Service (gRPC, 1 попытка, свой PUSH_REQUEST_TIMEOUT)
```

Ключевые решения:

- **Выборка.** `SELECT ... WHERE status = 'active' AND COALESCE(last_position_at,
  started_at) < now() - StaleAfter ORDER BY since ASC` — покрыта частичным
  индексом `trips_active_stale_since_idx` (по тому же выражению
  `COALESCE(...)`, `WHERE status = 'active'`), так что фильтр и сортировка
  используют один index scan, а завершённые поездки индекс вообще не видит.
  Индекс построен `CREATE INDEX CONCURRENTLY` (с `-- +goose NO TRANSACTION`):
  `trips` — таблица с данными, обычный `CREATE INDEX` держал бы её под
  `ACCESS EXCLUSIVE` на всё время построения. Первыми возвращаются поездки,
  которые молчат дольше всех. Проверено `EXPLAIN (ANALYZE, BUFFERS)` на
  тестовых данных — план содержит `Bitmap Index Scan on
  trips_active_stale_since_idx`.
- **Очередь и дедупликация.** Горутины на поездку не создаются: одна
  горутина-сканер раскладывает задачи по буферизованному каналу
  (`POSITION_QUEUE_SIZE`), фиксированное число воркеров (`POSITION_WORKERS`)
  его разбирает. `map[uuid.UUID]uint64` под мьютексом хранит, какие поездки
  сейчас в очереди или в обработке — значение это токен (`seq`) конкретной
  постановки, а не просто факт присутствия: это защищает от ситуации, когда
  задачу отменили и переставили заново, пока предыдущая попытка ещё "летит"
  к Push Service — её завершение не должно стереть отметку уже новой задачи
  (`TestProcess_StaleCompletionDoesNotClearNewerClaim`). Повторный тик по той
  же поездке, пока предыдущая попытка не завершилась, даёт `duplicate`, а не
  вторую задачу в канале (`tripgo.stale_checks{result=duplicate}`). Если
  канал переполнен, задача не теряется — её просто отбрасывает текущий тик
  (`tripgo.stale_checks{result=dropped}` и, отдельно,
  `tripgo.position_requests{result=dropped}` — запрос к Push Service в этом
  случае не уходил вовсе, но дроп всё равно должен быть виден в дашбордах,
  построенных по `position_requests`; уровень лога `Warn`): `last_position_at`
  не менялся, и поездка снова попадёт в выборку на следующем тике. Размер
  очереди (`tripgo.position_requests.queue.size`) и число активных воркеров
  (`tripgo.position_requests.workers.active`) публикуются как `Int64Gauge` —
  пул сам знает актуальное абсолютное значение (`len(канала)`, атомарный
  счётчик) в момент изменения и просто записывает его, а не дельту.
- **Пауза между запросами по одной поездке** — это и есть
  `POSITION_CHECK_INTERVAL`: отдельного `sleep` после отправки нет, период
  тикера сам ограничивает частоту повторных попыток по одной и той же
  поездке (следующий тик её просто не возьмёт, пока предыдущая обработка не
  освободила запись в dedup-структуре).
- **Отмена.** Пришедшая координата (`usecase/trip/position/save`) вызывает
  `Pool.Cancel(tripID)` — поездка убирается из dedup-структуры. Если задача
  уже лежит в канале, воркер при обработке видит, что поездки там больше
  нет, и в Push Service не идёт (`TestProcess_CancelledBeforeDequeue_SkipsPush`,
  белый ящик без гонки с реальным воркером).
- **Тикер за интерфейсом.** `positions.Ticker` — обёртка над `time.Ticker` в
  проде, управляемая `fakeTicker` в тестах (`pool_test.go`): тесты шлют тики
  вручную, не дожидаясь реального `POSITION_CHECK_INTERVAL`.
- **Остановка** (`Pool.Stop`, вызывается из `Container.Shutdown` между
  остановкой транспортов и закрытием пула БД): сначала останавливается
  сканер (новые задачи не появляются), затем закрывается канал очереди —
  воркеры дорабатывают то, что уже в буфере, в пределах `ctx`
  (`SHUTDOWN_TIMEOUT`), и только потом закрываются клиент гейтвея
  (`pushClient.Close()`) и пул БД. Проверено `TestPool_StopDrainsBufferedQueueWithinDeadline`
  и `TestMain`/`goleak.VerifyTestMain` — ни один тест пакета не оставляет
  после себя горутины.
- **Трассировка.** Каждый тик сканера — свой спан (`positions.scan_tick`).
  Обработка задачи воркером (`positions.process_task`) асинхронна и может
  пережить тик, который её поставил, поэтому связана с его спаном через
  `trace.Link`, а не как дочерний. Вызов Push Service — отдельный спан
  (`push.request_position`), дочерний по отношению к спану обработки
  задачи: туда ведёт обычное распространение `context.Context`, а не `Link`.
- **Упрощение, оставленное сознательно:** сканер складывает в очередь *весь*
  результат выборки за один тик, без пакетной обработки (батчами) и без
  приоритизации внутри самой очереди сверх сортировки на уровне SQL. При
  текущих `POSITION_WORKERS`/`POSITION_QUEUE_SIZE` по умолчанию это
  достаточно; батчинг добавил бы сложности больше, чем пользы на этом
  масштабе.

## Архитектура

### Слои и направление зависимостей

```
     ┌───────────────┐  ┌───────────────┐      ┌───────────────────┐
     │   internal/    │  │   internal/   │      │     internal/      │
     │     http/      │  │     grpc/     │      │   repository/trip  │
     │ (хендлеры,     │  │ (хендлеры,    │      │  (Postgres,         │
     │  роутер,       │  │  convert,     │      │   squirrel)         │
     │  domainerror)  │  │  grpcerror)   │      │                     │
     └───────┬────────┘  └───────┬───────┘      └─────────┬───────────┘
             │                   │                         │
             │          зависят от интерфейсов              │
             ▼                   ▼                         ▼
             ┌─────────────────────────────────────────────┐
             │           internal/usecase/trip/*             │
             │   (create, get, finish, position/* — сценарии) │
             └───────────────────────┬─────────────────────────┘
                                     │
                                     ▼
                          ┌─────────────────────┐
                          │  internal/domain/trip │
                          │  (Trip, Status,       │
                          │   доменные ошибки)     │
                          └─────────────────────┘
```

Зависимости направлены строго внутрь: `http`, `grpc` и `repository` знают про
`usecase` (точнее — про интерфейсы, которые `usecase` объявляет для себя как
потребитель), `usecase` знает только про `domain`, а `domain/trip` не
импортирует ничего из проекта вообще (`internal/domain/trip/*.go` зависит
только от стандартной библиотеки и `github.com/google/uuid`). Обратных
импортов нет: домен не знает про `usecase`, `usecase` не знает про
`http`/`grpc`/`repository`/`pgx`/`chi`/protobuf — это закреплено не только
соглашением, но и правилами `depguard` в `.golangci.yml` (секции `domain`,
`usecase`, `http`), так что нарушение направления зависимостей падает на
`make lint`. Асинхронные входы и выходы (`internal/consumer`, `internal/events`)
устроены так же: `consumer/tripcommands` зависит от `usecase/trip/create`
через собственный узкий интерфейс, а не наоборот.

Слой `internal/infra` (`postgres` — пул соединений, `transaction` — менеджер
транзакций, `telemetry` — трейсы/метрики/логи, `kafka` — клиент и consumer
loop) — это инфраструктурные детали, на которые ссылается только
`repository`/`consumer`/`events` и `container`; `usecase` их не видит
напрямую, а работает через собственные узкие интерфейсы (`txManager`,
`metrics`, `events` и т. п.).

### Где объявлены интерфейсы и почему

Интерфейсы объявлены **на стороне потребителя**, а не поставщика — в
`contract.go` того пакета, которому они нужны:

- `internal/usecase/trip/create/contract.go` (и аналогично у `finish`, `get`)
  объявляет `txManager`, `tripRepository`, `historyRepository`, `clock`,
  `idGenerator`, `metrics`, `logger` (у `finish` — ещё и `events`) —
  минимальные интерфейсы, которые требуются именно этому usecase, а не весь
  API `*pgxpool.Pool` или `*repository.Repository` целиком.
- `internal/http/trip/create/contract.go` и `internal/grpc/trip/create`
  аналогично объявляют интерфейс usecase-слоя, который нужен каждому из
  транспортов, — независимо друг от друга.
- `internal/consumer/tripcommands/contract.go` объявляет свои узкие
  интерфейсы, включая `createTrip` (то, что реально вызывается из
  `usecase/trip/create`).

Такое расположение даёт две вещи: во-первых, `usecase` не зависит от
конкретной реализации репозитория (`internal/repository/trip`) и от `pgx` —
зависимость идёт от конкретного к абстрактному, а не наоборот; во-вторых,
интерфейс потребителя узкий и описывает только то, что реально вызывается
(`Save`, `AppendHistory`, `Do` и т. п.), что упрощает генерацию моков через
`go:generate go tool mockgen -source ${GOFILE}` — моки по `contract.go`
usecase-пакета используются в `*_test.go` рядом (`mocks_test.go`).

Реализации этих интерфейсов (`internal/repository/trip.Repository`,
`internal/infra/transaction.Manager`, `internal/infra/telemetry.Logger`,
`internal/events.TripEvents` и т. д.) ничего не знают о том, что они
удовлетворяют какому-то конкретному интерфейсу потребителя — связь
проверяется только на этапе сборки в контейнере.

### Где собираются зависимости

Всё собирается в одном месте — `internal/container/container.go`
(`container.New`, вызывается из `cmd/trip-service/main.go`). Порядок
инициализации: телеметрия (`telemetry.Setup`) → пул Postgres
(`postgres.NewPool`, с пингом на старте) → менеджер транзакций
(`transaction.New`) → репозитории → инструменты метрик → gRPC-клиент Push
Service → usecase-ы → Kafka producer/consumer/lag-gauge → HTTP-роутер →
gRPC-сервер (health, reflection, interceptor'ы). Остановка
(`Container.Shutdown`) идёт в обратном порядке: HTTP (`graceful`) → gRPC
(`GracefulStop`) → worker pool → остановка consumer'а (отменой контекста —
он доработает текущее сообщение) → закрытие Kafka-клиентов → закрытие
gRPC-соединения к Push Service → пул БД → `telemetry.Shutdown` (чтобы
последние трейсы/метрики/логи успели экспортироваться). Глобальных
синглтонов приложения нет: всё, что нужно компонентам, передаётся явно через
конструкторы (`New(...)`), а не достаётся из пакетных переменных.

### Ошибки

Доменные ошибки (`ErrTripNotFound`, `ErrTripCompleted`, `ErrDriverBusy`,
`ValidationError`) объявлены в `internal/domain/trip/errors.go` — один
источник истины для обоих транспортов. Перевод «ошибка → HTTP Problem»
сделан в `internal/http/domainerror/domainerror.go` (`Problem()` +
`Writer.Write`), перевод «ошибка → gRPC-код» — в
`internal/grpc/grpcerror/grpcerror.go` (`Status()`): оба используют
`errors.Is`/`errors.As` по одной и той же таблице известных ошибок, а всё
остальное отдаётся наружу как generic `500 internal_error` / `INTERNAL` с
логированием исходной ошибки внутри сервиса — детали внутренних ошибок
(например, текст ошибки Postgres) клиенту не передаются.

## Тесты и линтер

- `make test` — unit-тесты (`domain`, `usecase`, HTTP- и gRPC-хендлеры,
  `domainerror`/`grpcerror`, `middleware`/`interceptor`, `gateway/push`,
  `worker/positions`, `consumer/tripcommands`, `events`, `infra/kafka`).
  Пакет `worker/positions` запускается и с `-race`: там же
  `goleak.VerifyTestMain` проверяет, что тесты не оставляют после себя
  горутины сканера/воркеров.
- `make test-integration` — репозиторий и менеджер транзакций на реальной БД
  (перед запуском: `make migrate`, `.env` от `tripgoctl`); включает
  `AdvanceLastPositionAt`/`ListStaleActive`/`EXPLAIN`-сценарии из раздела про
  опрос устаревших поездок выше.
- `make lint` — golangci-lint v2, конфиг `.golangci.yml` (включает правила слоёв `depguard`).
