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
