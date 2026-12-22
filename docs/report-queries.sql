WITH period_sales AS (
	SELECT
		s.id AS sale_id,
		s.qty * s.unit_price_cents AS revenue_cents
	FROM sales s
	WHERE s.sold_at BETWEEN '2026-12-01' AND '2026-12-31'
),
revenue_total AS (
	SELECT COALESCE(SUM(revenue_cents), 0) AS revenue_cents
	FROM period_sales
),
cogs_total AS (
	SELECT COALESCE(SUM(a.qty * a.unit_cost_cents), 0) AS cogs_cents
	FROM sale_allocations a
	JOIN sales s ON s.id = a.sale_id
	WHERE s.sold_at BETWEEN '2026-12-01' AND '2026-12-31'
),
expenses_total AS (
	SELECT COALESCE(SUM(e.amount_cents), 0) AS expenses_cents
	FROM expenses e
	WHERE e.occurred_at BETWEEN '2026-12-01' AND '2026-12-31'
)
SELECT
	revenue_total.revenue_cents AS revenue_cents,
	cogs_total.cogs_cents AS cogs_cents,
	expenses_total.expenses_cents AS expenses_cents,
	revenue_total.revenue_cents - cogs_total.cogs_cents - expenses_total.expenses_cents AS net_profit_cents,
	ROUND(
		(revenue_total.revenue_cents - cogs_total.cogs_cents - expenses_total.expenses_cents) * 100.0
		/ NULLIF(revenue_total.revenue_cents, 0),
		2
	) AS margin_percent
FROM revenue_total, cogs_total, expenses_total;

WITH sales_by_product_marketplace AS (
	SELECT
		s.product_id,
		s.marketplace,
		SUM(s.qty * s.unit_price_cents) AS revenue_cents
	FROM sales s
	WHERE s.sold_at BETWEEN '2026-12-01' AND '2026-12-31'
	GROUP BY s.product_id, s.marketplace
),
cogs_by_product_marketplace AS (
	SELECT
		s.product_id,
		s.marketplace,
		SUM(a.qty * a.unit_cost_cents) AS cogs_cents
	FROM sale_allocations a
	JOIN sales s ON s.id = a.sale_id
	WHERE s.sold_at BETWEEN '2026-12-01' AND '2026-12-31'
	GROUP BY s.product_id, s.marketplace
),
expenses_by_product_marketplace AS (
	SELECT
		COALESCE(e.product_id, s.product_id) AS product_id,
		COALESCE(e.marketplace, s.marketplace) AS marketplace,
		SUM(e.amount_cents) AS expenses_cents
	FROM expenses e
	LEFT JOIN sales s ON s.id = e.sale_id
	WHERE e.occurred_at BETWEEN '2026-12-01' AND '2026-12-31'
	GROUP BY COALESCE(e.product_id, s.product_id), COALESCE(e.marketplace, s.marketplace)
)
SELECT
	p.sku AS sku,
	p.name AS product_name,
	sm.marketplace AS marketplace,
	sm.revenue_cents AS revenue_cents,
	COALESCE(cm.cogs_cents, 0) AS cogs_cents,
	COALESCE(em.expenses_cents, 0) AS expenses_cents,
	sm.revenue_cents - COALESCE(cm.cogs_cents, 0) - COALESCE(em.expenses_cents, 0) AS net_profit_cents,
	ROUND(
		(sm.revenue_cents - COALESCE(cm.cogs_cents, 0) - COALESCE(em.expenses_cents, 0)) * 100.0
		/ NULLIF(sm.revenue_cents, 0),
		2
	) AS margin_percent
FROM sales_by_product_marketplace sm
JOIN products p ON p.id = sm.product_id
LEFT JOIN cogs_by_product_marketplace cm
	ON cm.product_id = sm.product_id AND cm.marketplace = sm.marketplace
LEFT JOIN expenses_by_product_marketplace em
	ON em.product_id = sm.product_id AND em.marketplace = sm.marketplace
ORDER BY p.sku, sm.marketplace;
