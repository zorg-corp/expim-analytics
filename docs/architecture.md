# Архитектура expim-analytics

Документ описывает фактическую реализацию MVP: единый Go-бинарник, embedded zero-build дашборд, SQLite-хранилище и FIFO-проекцию журнала операций Ozon/Wildberries. Обязательные решения зафиксированы в ADR:

* [ADR 0001 — FIFO как детерминированная проекция журнала операций; деньги в целых копейках](adr/0001-fifo-projection-and-integer-money.md)
* [ADR 0002 — единый Go-бинарник, embedded zero-build frontend и pure-Go SQLite](adr/0002-single-go-binary-zero-build-frontend.md)

## 1. Форма поставки и стек

* Один исполняемый файл `cmd/server`: HTTP API, домен, миграции и статика собираются `go build ./cmd/server`.
* Go 1.26, стандартная библиотека `net/http` (`ServeMux` с method-patterns), `log/slog`.
* SQLite через pure-Go драйвер `modernc.org/sqlite` (без CGO), режим WAL, `busy_timeout(5000)`, `foreign_keys(1)`, `synchronous(NORMAL)`, одно соединение на запись (`SetMaxOpenConns(1)`).
* Фронтенд — HTML + CSS + Vanilla JS (ES-модули), встроен через `//go:embed static` в `internal/web`; внешних CDN и сборщиков нет.
* Node-тулинг отсутствует: нет `package.json`, `node_modules`, ESLint и `node --test`. Проверки — `go vet ./...`, `go test -race ./...` и цели `Makefile` (см. [operations-and-qa.md](operations-and-qa.md) и ADR 0002).

## 2. Компоненты и направление зависимостей

```mermaid
flowchart LR
    Browser["Браузер: zero-build dashboard"] -->|"HTTP /api/*"| API["internal/api"]
    API -->|"use cases"| Analytics["internal/analytics:<br/>Service, Ledger, Health"]
    Analytics -->|"чистые функции"| Domain["domain:<br/>FIFO Replay, деньги, валидация"]
    Analytics -->|"порты (interfaces)"| Store["internal/storage/sqlite: Store"]
    Store --> SQLite[("SQLite<br/>data/analytics.db")]
    API -->|"статика"| Web["internal/web: embedded assets"]
    API -->|"ping"| Health["analytics.Health"] --> SQLite
    Shared["internal/shared:<br/>money, apperr"] -.-> API
    Shared -.-> Analytics
```

Направление зависимостей: `api -> analytics -> shared`; `analytics` не импортирует драйвер SQLite, инфраструктура реализует его порты. `web` не знает о домене и отдаёт только статику.

## 3. Поток данных от API маркетплейсов до дашборда

В MVP реальные вызовы Ozon/WB API не выполняются: данные вводятся вручную (`POST /api/purchases`, `POST /api/sales`) и читаются из seed. Схема ниже фиксирует целевую интеграцию, под которую уже спроектированы таблицы `marketplace_documents`, `marketplace_sku_map`, `financial_operations` и `sync_state`.

```mermaid
flowchart LR
    Ozon["Ozon API"] --> Ingest["Загрузчик документов<br/>(проектируемый слой)"]
    WB["Wildberries API"] --> Ingest
    Sync[("sync_state:<br/>(marketplace, resource),<br/>cursor, status")] --> Ingest
    Ingest --> Documents[("marketplace_documents:<br/>UNIQUE(marketplace, doc_type,<br/>external_id, revision)")]
    Documents --> Mapping[("marketplace_sku_map:<br/>UNIQUE(marketplace, external_sku)")]
    Mapping --> Journal[("Журнал операций:<br/>purchase_lots, sales,<br/>returns, expenses")]
    Journal --> Replay["FIFO Replay<br/>(analytics.Recompute)"]
    Replay --> Allocations[("sale_allocations:<br/>производная проекция")]
    Journal --> Reports["Отчёты:<br/>Dashboard, Inventory,<br/>Purchases, Sales"]
    Allocations --> Reports
    Documents --> Finance[("financial_operations:<br/>UNIQUE(source, external_id)")]
    Reports --> API["HTTP API /api/*"]
    API --> UI["Дашборд собственника"]
```

Порядок преобразования: сырой документ маркетплейса сохраняется идемпотентно по внешнему идентификатору и ревизии, маппится на внутренний SKU, превращается в неизменяемые операции журнала, после чего FIFO-реплей пересчитывает `sale_allocations`, а отчёты читают журнал и проекцию.

## 4. Последовательность расчёта FIFO

```mermaid
sequenceDiagram
    autonumber
    participant Client as Клиент
    participant API as HTTP API
    participant Ledger as analytics.Ledger
    participant Replay as analytics.Recompute
    participant Store as SQLite Store
    Client->>API: POST /api/sales
    API->>API: decode JSON, validate поля
    API->>Ledger: AddSale(sale, expenses)
    Ledger->>Store: InTransaction
    Ledger->>Store: load product
    Ledger->>Store: insert sales + expenses
    Ledger->>Replay: Recompute(product_id)
    Replay->>Store: list purchase_lots, sales, returns
    Replay->>Replay: simulate событий<br/>(received_at,id) / (sold_at,id)
    alt остатка достаточно
        Replay->>Store: replace sale_allocations
        Ledger->>Store: commit
        API-->>Client: 201 Created
    else остатка недостаточно
        Replay-->>Ledger: ErrInsufficientStock
        Ledger->>Store: rollback
        API-->>Client: 422 insufficient_stock
    end
```

Инварианты реплея: сумма аллокаций продажи равна её `qty`; по партии списано не больше `qty`; партия доступна продаже только при `received_at <= sold_at`; остаток неотрицателен; `выручка − COGS − расходы = чистая прибыль`. Возврат с `restock = 1` создаёт приход в точке `returned_at`. При полном совпадении дат порядок задаёт `id`, поэтому результат воспроизводим.

## 5. Схема базы данных

Миграции применяются раннером `internal/storage/sqlite/migrate.go` в одной транзакции и записываются в `schema_migrations`. Исходные файлы: [`0001_bootstrap.sql`](../internal/storage/sqlite/migrations/0001_bootstrap.sql), [`0002_core_schema.sql`](../internal/storage/sqlite/migrations/0002_core_schema.sql).

### 5.1. Полный DDL

```sql
CREATE TABLE IF NOT EXISTS app_meta (
	key TEXT PRIMARY KEY,
	value TEXT NOT NULL
);

INSERT INTO app_meta (key, value) VALUES ('schema_version', '1')
ON CONFLICT (key) DO NOTHING;

CREATE TABLE IF NOT EXISTS schema_migrations (
	version TEXT PRIMARY KEY,
	applied_at TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS products (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	sku TEXT NOT NULL UNIQUE,
	name TEXT NOT NULL,
	created_at TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS marketplace_sku_map (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	product_id INTEGER NOT NULL REFERENCES products(id) ON DELETE RESTRICT,
	marketplace TEXT NOT NULL CHECK (marketplace IN ('ozon', 'wb')),
	external_sku TEXT NOT NULL,
	created_at TEXT NOT NULL,
	UNIQUE (marketplace, external_sku)
);

CREATE INDEX IF NOT EXISTS idx_marketplace_sku_map_product ON marketplace_sku_map (product_id);
CREATE INDEX IF NOT EXISTS idx_marketplace_sku_map_marketplace ON marketplace_sku_map (marketplace);

CREATE TABLE IF NOT EXISTS purchase_lots (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	product_id INTEGER NOT NULL REFERENCES products(id) ON DELETE RESTRICT,
	qty INTEGER NOT NULL CHECK (qty > 0),
	unit_cost_cents INTEGER NOT NULL CHECK (unit_cost_cents >= 0),
	received_at TEXT NOT NULL CHECK (received_at GLOB '[0-9][0-9][0-9][0-9]-[0-9][0-9]-[0-9][0-9]'),
	supplier TEXT,
	external_document TEXT,
	created_at TEXT NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_purchase_lots_product_received ON purchase_lots (product_id, received_at);
CREATE INDEX IF NOT EXISTS idx_purchase_lots_received_at ON purchase_lots (received_at);

CREATE TABLE IF NOT EXISTS sales (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	product_id INTEGER NOT NULL REFERENCES products(id) ON DELETE RESTRICT,
	marketplace TEXT NOT NULL CHECK (marketplace IN ('ozon', 'wb')),
	qty INTEGER NOT NULL CHECK (qty > 0),
	unit_price_cents INTEGER NOT NULL CHECK (unit_price_cents >= 0),
	sold_at TEXT NOT NULL CHECK (sold_at GLOB '[0-9][0-9][0-9][0-9]-[0-9][0-9]-[0-9][0-9]'),
	external_id TEXT,
	created_at TEXT NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_sales_product_sold ON sales (product_id, sold_at);
CREATE INDEX IF NOT EXISTS idx_sales_sold_at ON sales (sold_at);
CREATE INDEX IF NOT EXISTS idx_sales_marketplace ON sales (marketplace);

CREATE TABLE IF NOT EXISTS returns (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	sale_id INTEGER NOT NULL REFERENCES sales(id) ON DELETE RESTRICT,
	qty INTEGER NOT NULL CHECK (qty > 0),
	refund_cents INTEGER NOT NULL DEFAULT 0 CHECK (refund_cents >= 0),
	returned_at TEXT NOT NULL CHECK (returned_at GLOB '[0-9][0-9][0-9][0-9]-[0-9][0-9]-[0-9][0-9]'),
	restock INTEGER NOT NULL DEFAULT 1 CHECK (restock IN (0, 1)),
	external_id TEXT,
	created_at TEXT NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_returns_sale ON returns (sale_id);
CREATE INDEX IF NOT EXISTS idx_returns_returned_at ON returns (returned_at);

CREATE TABLE IF NOT EXISTS sale_allocations (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	sale_id INTEGER NOT NULL REFERENCES sales(id) ON DELETE CASCADE,
	lot_id INTEGER REFERENCES purchase_lots(id) ON DELETE RESTRICT,
	qty INTEGER NOT NULL CHECK (qty > 0),
	unit_cost_cents INTEGER NOT NULL CHECK (unit_cost_cents >= 0)
);

CREATE INDEX IF NOT EXISTS idx_sale_allocations_sale ON sale_allocations (sale_id);
CREATE INDEX IF NOT EXISTS idx_sale_allocations_lot ON sale_allocations (lot_id);

CREATE TABLE IF NOT EXISTS expenses (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	sale_id INTEGER REFERENCES sales(id) ON DELETE SET NULL,
	product_id INTEGER REFERENCES products(id) ON DELETE RESTRICT,
	marketplace TEXT CHECK (marketplace IS NULL OR marketplace IN ('ozon', 'wb')),
	category TEXT NOT NULL CHECK (category IN ('commission', 'logistics', 'ads', 'storage', 'acquiring', 'other')),
	amount_cents INTEGER NOT NULL CHECK (amount_cents >= 0),
	occurred_at TEXT NOT NULL CHECK (occurred_at GLOB '[0-9][0-9][0-9][0-9]-[0-9][0-9]-[0-9][0-9]'),
	external_id TEXT,
	created_at TEXT NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_expenses_sale ON expenses (sale_id);
CREATE INDEX IF NOT EXISTS idx_expenses_product ON expenses (product_id);
CREATE INDEX IF NOT EXISTS idx_expenses_occurred_at ON expenses (occurred_at);
CREATE INDEX IF NOT EXISTS idx_expenses_marketplace ON expenses (marketplace);

CREATE TABLE IF NOT EXISTS financial_operations (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	operation_type TEXT NOT NULL CHECK (operation_type IN ('revenue', 'payout', 'expense', 'refund', 'tax', 'other')),
	source TEXT NOT NULL,
	external_id TEXT NOT NULL,
	amount_cents INTEGER NOT NULL,
	occurred_at TEXT NOT NULL CHECK (occurred_at GLOB '[0-9][0-9][0-9][0-9]-[0-9][0-9]-[0-9][0-9]'),
	sale_id INTEGER REFERENCES sales(id) ON DELETE SET NULL,
	expense_id INTEGER REFERENCES expenses(id) ON DELETE SET NULL,
	payload TEXT,
	created_at TEXT NOT NULL,
	UNIQUE (source, external_id)
);

CREATE INDEX IF NOT EXISTS idx_financial_operations_occurred_at ON financial_operations (occurred_at);
CREATE INDEX IF NOT EXISTS idx_financial_operations_sale ON financial_operations (sale_id);

CREATE TABLE IF NOT EXISTS marketplace_documents (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	marketplace TEXT NOT NULL CHECK (marketplace IN ('ozon', 'wb')),
	doc_type TEXT NOT NULL,
	external_id TEXT NOT NULL,
	revision INTEGER NOT NULL DEFAULT 1 CHECK (revision > 0),
	payload TEXT,
	status TEXT NOT NULL DEFAULT 'received' CHECK (status IN ('received', 'processed', 'failed')),
	event_at TEXT,
	received_at TEXT NOT NULL,
	processed_at TEXT,
	UNIQUE (marketplace, doc_type, external_id, revision)
);

CREATE INDEX IF NOT EXISTS idx_marketplace_documents_marketplace ON marketplace_documents (marketplace, doc_type);
CREATE INDEX IF NOT EXISTS idx_marketplace_documents_status ON marketplace_documents (status);

CREATE TABLE IF NOT EXISTS sync_state (
	marketplace TEXT NOT NULL CHECK (marketplace IN ('ozon', 'wb')),
	resource TEXT NOT NULL,
	cursor TEXT,
	status TEXT NOT NULL DEFAULT 'idle' CHECK (status IN ('idle', 'running', 'error')),
	last_synced_at TEXT,
	error TEXT,
	PRIMARY KEY (marketplace, resource)
);
```

Все денежные поля — `INTEGER` в копейках (`*_cents`), даты операций — `TEXT` в формате `YYYY-MM-DD`. `schema_migrations` создаётся раннером, `app_meta` — миграцией `0001_bootstrap.sql`.

### 5.2. Связи сущностей

```mermaid
erDiagram
    PRODUCTS ||--o{ MARKETPLACE_SKU_MAP : "маппинги SKU"
    PRODUCTS ||--o{ PURCHASE_LOTS : "партии"
    PRODUCTS ||--o{ SALES : "продажи"
    PRODUCTS ||--o{ EXPENSES : "расходы товара"
    SALES ||--o{ SALE_ALLOCATIONS : "FIFO-списания"
    PURCHASE_LOTS ||--o{ SALE_ALLOCATIONS : "источник себестоимости"
    SALES ||--o{ RETURNS : "возвраты"
    SALES ||--o{ EXPENSES : "расходы продажи"
    SALES ||--o{ FINANCIAL_OPERATIONS : "финансовые операции"
    EXPENSES ||--o{ FINANCIAL_OPERATIONS : "финансовые операции"
```

`purchase_lots`, `sales` и `returns` — неизменяемый журнал (append-only). `sale_allocations` — производная проекция, которая полностью пересчитывается для затронутого товара. `financial_operations` и `marketplace_documents` хранят внешние финансовые и сырые документы с уникальностью для идемпотентности.

Таблица `returns` присутствует в схеме как задел: API и UI возвратов в MVP отсутствуют. Возврат, возвращённый в остаток, участвует в FIFO-реплее и в остатках, но не меняет KPI выручки/COGS текущей реализации отчётов (см. раздел 7.3).

## 6. Интеграция с API Ozon/WB

### 6.1. Идемпотентность по внешним идентификаторам

* `marketplace_documents` защищена `UNIQUE(marketplace, doc_type, external_id, revision)`: повторная доставка того же документа с той же ревизией не создаёт дубль.
* `financial_operations` защищена `UNIQUE(source, external_id)`: повторная финансовая операция из отчёта маркетплейса распознаётся по паре «источник + внешний идентификатор».
* `marketplace_sku_map` защищена `UNIQUE(marketplace, external_sku)`: один внешний SKU маркетплейса маппится на один внутренний товар.
* `sales.external_id`, `returns.external_id`, `expenses.external_id` и `purchase_lots.external_document` сохраняют внешние ключи для сверки и повторной загрузки.
* `sync_state` хранит курсор и состояние по `(marketplace, resource)`; повторный запуск синхронизации продолжает с сохранённого курсора, а не перечитывает всё заново.

### 6.2. Ретро-обновления и ревизии

Документ маркетплейса может прийти позже даты операции или быть обновлён маркетплейсом. Ревизия (`revision`) позволяет хранить несколько версий одного документа, а `status` (`received`, `processed`, `failed`) фиксирует обработку. Ретро-операция меняет журнал (`purchase_lots`, `sales`, `returns`), после чего FIFO-реплей товара пересчитывает `sale_allocations` целиком в одной транзакции. Исторические отчёты остаются воспроизводимыми: они строятся из журнала и проекции, а не из инкрементального «остатка на месте».

### 6.3. Курсоры `sync_state`

`sync_state(marketplace, resource)` — точка продолжения синхронизации: `cursor` хранит позицию ресурса (например, дату или идентификатор последней страницы), `status` — состояние (`idle`, `running`, `error`), `last_synced_at` — время успешной синхронизации, `error` — текст последней ошибки. Курсор обновляется только после успешной обработки пачки документов, чтобы сбой не приводил к потере данных.

### 6.4. Маппинг SKU

Внешние SKU Ozon и WB не совпадают с внутренним `products.sku`. Маппинг хранится в `marketplace_sku_map` и используется загрузчиком для преобразования документов маркетплейса во внутренние операции. Внутренний SKU уникален в `products`; внешний SKU уникален в рамках маркетплейса.

## 7. Семантика расчётов и периодов

### 7.1. Периоды отчётов

* Фильтры `from` и `to` включительные (`>=` и `<=`) и сравниваются как строки `YYYY-MM-DD`.
* Период по умолчанию для дашборда, журналов и остатков — календарный месяц seed: `2026-12-01 … 2026-12-31`.
* **Выручка и COGS** дашборда и журнала продаж относятся к дате продажи (`sales.sold_at`).
* **Расходы** дашборда относятся к дате возникновения расхода (`expenses.occurred_at`). Поэтому расход, возникший в периоде, может относиться к продаже другого периода.
* **Остатки** строятся на дату `to` (`as_of` для `/api/inventory`); параметр `from` на остатки не влияет.
* Маржинальность считается как `чистая прибыль / выручка × 100`, округляется до двух знаков; при нулевой выручке — `0`.

### 7.2. Деньги и округление

Все суммы на пути БД → домен → API → UI — целые `int64` в копейках (`*_cents`). `float` для денег запрещён; в JSON денежные поля — целые числа. Маржинальность — единственное производное значение с плавающей точкой, и она не используется в денежных расчётах. Ввод рублей в UI и `shared/money` парсится в копейки целочисленно.

### 7.3. Возвраты

Схема `returns` поддерживает `qty`, `refund_cents`, `returned_at` и `restock`. Возврат с `restock = 1` возвращает количество в остаток в точке `returned_at` и учитывается FIFO-реплеем. Возврат с `restock = 0` не меняет остаток. В MVP нет endpoint и UI возвратов; возвраты не уменьшают выручку и COGS дашборда и не отражаются в `financial_operations` автоматически. Это осознанное ограничение, зафиксированное в [operations-and-qa.md](operations-and-qa.md).

## 8. HTTP API

### 8.1. Endpoints

| Метод и путь | Назначение |
| :--- | :--- |
| `GET /api/health` | Проверка доступности БД (`{"status":"ok"}` или `503`). |
| `GET /api/products` | Справочник товаров. |
| `GET /api/dashboard?from=&to=` | KPI, разбивки по товарам и маркетплейсам, структура расходов, стоимость остатков на `to`. |
| `GET /api/inventory?as_of=` | Партии с остатком и стоимостью на дату. |
| `GET /api/purchases?from=&to=` | Журнал поступлений с остатками партий. |
| `POST /api/purchases` | Добавление партии с пересчётом FIFO. |
| `GET /api/sales?from=&to=` | Журнал продаж с FIFO-аллокациями и составом прибыли. |
| `POST /api/sales` | Продажа с комиссией, логистикой и рекламой; пересчёт FIFO, KPI и остатков. |

Тело запросов ограничено 1 МиБ, неизвестные поля запрещены (`DisallowUnknownFields`). Суммы передаются в копейках, даты — `YYYY-MM-DD`, маркетплейс — `ozon` или `wb`. Endpoint и UI возвратов отсутствуют.

### 8.2. Ошибки и код `method_not_allowed`

Единый формат ошибки: `{"error":{"code":"...","message":"...","details":{...}}}`.

| HTTP | `code` | Когда возникает |
| :--- | :--- | :--- |
| `422` | `validation_error` | Невалидное тело, дата, маркетплейс, категория или сумма. |
| `422` | `insufficient_stock` | Продажа превышает доступный остаток; `details` содержит `product_id`, `requested_qty`, `available_qty`. |
| `404` | `not_found` | Неизвестный товар, продажа или `/api/...` ресурс. |
| `405` | `method_not_allowed` | Известный путь API вызван неподдерживаемым методом (например, `DELETE /api/dashboard`). |
| `500` | `internal` | Внутренняя ошибка без раскрытия причины. |

Код `method_not_allowed` (`405`) используется в дополнение к списку кодов `validation_error`, `insufficient_stock`, `not_found`, `internal`. Он появляется только для зарегистрированных путей API при неподдерживаемом методе; неизвестный путь `/api/...` отдаёт `404 not_found`. Остальные запросы обслуживаются статикой дашборда.

## 9. Расширяемость

* Новые модули добавляются под `/api/<module>`; `ServeMux` уже отделяет `/api/` от статики, поэтому ядро дашборда не перерабатывается.
* Новый маркетплейс добавляется расширением `CHECK`-ограничений `marketplace` и типа `Marketplace`, без изменения FIFO-ядра.
* Новые категории расходов добавляются в `CHECK`-ограничение `expenses.category` и в порядок вывода структуры расходов.
* Новые внешние документы и финансовые операции используют уже существующие таблицы `marketplace_documents` и `financial_operations` с идемпотентными ключами.
* Доменные порты (`analytics.Repositories`, `analytics.Store`) позволяют заменить SQLite другой реализацией хранилища без изменения домена и API.
* Миграции аддитивны: новые файлы `NNNN_*.sql` применяются раннером поверх существующих; уже применённые миграции не редактируются.

## 10. Ограничения MVP

* Single-user: нет аутентификации и авторизации; сервер по умолчанию слушает `127.0.0.1:8080`.
* SQLite — один писатель; запись сериализуется, чтение идёт через WAL.
* Полный FIFO-пересчёт товара на каждую запись — O(числа событий товара); при росте объёма потребуются снапшоты и материализованные агрегаты (см. [operations-and-qa.md](operations-and-qa.md)).
* Реальная синхронизация с Ozon/WB API не реализована; интеграция описана в разделе 6.
* Возвраты, налоги, СПП/акции и автоматическое начисление хранения/эквайринга выходят за рамки MVP и перечислены как риски в [operations-and-qa.md](operations-and-qa.md).

## 11. Связанные документы

* [README.md](../README.md) — запуск в 1–2 команды, состав seed и стек.
* [docs/operations-and-qa.md](operations-and-qa.md) — эксплуатация, производительность, CI/CD, работа с ИИ-агентами и риски.
* [docs/report-queries.sql](report-queries.sql) — рабочие SQL-запросы управленческой отчётности.
* [docs/index.md](index.md) — индекс документации.
* [ADR 0001](adr/0001-fifo-projection-and-integer-money.md), [ADR 0002](adr/0002-single-go-binary-zero-build-frontend.md) — принятые архитектурные решения.
