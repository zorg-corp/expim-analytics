# Документация проекта: expim-analytics

Навигационный индекс архитектурной документации, контрактов взаимодействия, эксплуатации и принятых решений.

## Обзор архитектуры
* [README.md](../README.md) — стек, запуск в 1–2 команды, состав seed и ограничения MVP.
* [docs/architecture.md](architecture.md) — компоненты, Mermaid-диаграммы, полный DDL, связи сущностей, интеграция с Ozon/WB (идемпотентность, ревизии, ретро, курсоры) и расширяемость.
* [docs/operations-and-qa.md](operations-and-qa.md) — эксплуатация интеграций, оптимизация отчётов при деградации до 40 с, CI/CD и защита финансов, работа с ИИ-агентами, пропущенные бизнес-требования и риски.
* [docs/report-queries.sql](report-queries.sql) — SQL-запросы управленческой отчётности (KPI за период и прибыльность по товарам/маркетплейсам) с проверкой на seed-БД.

## Модули системы (`app_id`)
* `shared` — общие компоненты: деньги в целых копейках (`internal/shared/money`), единый формат ошибок (`internal/shared/apperr`).
* `api` — HTTP-слой: маршрутизация, DTO, единый формат ошибок и код `method_not_allowed` (`internal/api`).
* `analytics` — домен и use cases: FIFO-реплей, отчёты, команды записи, валидация и health-check (`internal/analytics`).
* `web` — embedded zero-build дашборд: статика и `//go:embed` (`internal/web`).

## Контракты и схемы данных
* Контракты HTTP API: [docs/architecture.md](architecture.md#8-http-api) — `GET /api/health`, `GET /api/products`, `GET /api/dashboard`, `GET /api/inventory`, `GET /api/purchases`, `POST /api/purchases`, `GET /api/sales`, `POST /api/sales`; суммы в копейках, ошибки в формате `{error:{code,message,details}}`, включая `405 method_not_allowed`; endpoint и UI возвратов отсутствуют. Исходный код: [`internal/api/analytics.go`](../internal/api/analytics.go).
* Схема БД: [docs/architecture.md](architecture.md#5-схема-базы-данных) — полный DDL `products`, `marketplace_sku_map`, `purchase_lots`, `sales`, `returns`, `sale_allocations`, `expenses`, `financial_operations`, `marketplace_documents`, `sync_state`, `app_meta`, `schema_migrations`. Миграции: [`internal/storage/sqlite/migrations/`](../internal/storage/sqlite/migrations/).
* Семантика периодов: [docs/architecture.md](architecture.md#7-семантика-расчётов-и-периодов) — выручка и COGS по дате продажи (`sold_at`), расходы по `occurred_at`, остатки на дату `to`.

## Эксплуатация и качество
* Запуск, конфигурация и данные: [README.md](../README.md), [docs/operations-and-qa.md](operations-and-qa.md#1-запуск-и-конфигурация).
* Производительность и деградация до 40 с: [docs/operations-and-qa.md](operations-and-qa.md#3-производительность-отчётов-и-деградация-до-40-с).
* CI/CD и защита финансовых расчётов: [docs/operations-and-qa.md](operations-and-qa.md#4-cicd-и-защита-финансовых-расчётов).
* Работа с ИИ-агентами и риски: [docs/operations-and-qa.md](operations-and-qa.md#5-организация-работы-с-ии-агентами), [docs/operations-and-qa.md](operations-and-qa.md#6-пропущенные-бизнес-требования-и-риски).
* Node-тулинг отсутствует: проверки — `go vet ./...`, `go test -race ./...` и цели `make` (ADR 0002).

## Архитектурные решения (ADR) и аудиты
* [docs/adr/0001-fifo-projection-and-integer-money.md](adr/0001-fifo-projection-and-integer-money.md) — FIFO как детерминированная проекция журнала операций; деньги только в целых копейках.
* [docs/adr/0002-single-go-binary-zero-build-frontend.md](adr/0002-single-go-binary-zero-build-frontend.md) — единый Go-бинарник с embedded zero-build фронтендом, pure-Go SQLite и осознанным отказом от Node-тулинга.
* `docs/adr/` — фиксируются через `/core-workflow:adr-writer` по мере принятия ключевых решений.
* `docs/audits/` — отчеты архитектурных и security-аудитов.
