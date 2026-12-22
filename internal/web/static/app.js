import { ApiError, getJSON, postJSON } from "./api.js";
import { formatCents, formatDate, formatPercent, rublesToCents } from "./money.js";

const MARKETPLACE_LABELS = { ozon: "Ozon", wb: "Wildberries" };
const EXPENSE_LABELS = {
  commission: "Комиссия",
  logistics: "Логистика",
  ads: "Реклама",
  storage: "Хранение",
  acquiring: "Эквайринг",
  other: "Прочее",
};
const FIELD_LABELS = {
  product_id: "Товар",
  marketplace: "Маркетплейс",
  qty: "Количество",
  unit_cost_cents: "Цена за единицу",
  unit_price_cents: "Цена продажи",
  received_at: "Дата поступления",
  sold_at: "Дата продажи",
  commission_cents: "Комиссия",
  logistics_cents: "Логистика",
  ads_cents: "Реклама",
  from: "Начало периода",
  to: "Конец периода",
};

const state = { period: { from: "", to: "" } };

const byId = (id) => document.getElementById(id);

function setText(id, value) {
  byId(id).textContent = value;
}

function createCell(text, className = "") {
  const cell = document.createElement("td");
  cell.textContent = text;
  if (className) {
    cell.className = className;
  }
  return cell;
}

function createRow(cells) {
  const row = document.createElement("tr");
  row.append(...cells);
  return row;
}

function emptyRow(tbody, columns, message) {
  const cell = createCell(message, "empty");
  cell.colSpan = columns;
  tbody.append(createRow([cell]));
}

function detailButton() {
  const button = document.createElement("button");
  button.type = "button";
  button.className = "detail-toggle";
  button.textContent = "Детали";
  button.setAttribute("aria-expanded", "false");
  return button;
}

function actionCell(button) {
  const cell = document.createElement("td");
  cell.className = "action";
  cell.append(button);
  return cell;
}

function detailRow(columns) {
  const row = document.createElement("tr");
  row.className = "details-row";
  row.hidden = true;
  const cell = document.createElement("td");
  cell.colSpan = columns;
  row.append(cell);
  return { row, cell };
}

function toggleDetails(button, row) {
  row.hidden = !row.hidden;
  button.setAttribute("aria-expanded", String(!row.hidden));
  button.textContent = row.hidden ? "Детали" : "Скрыть";
}

function addDefinition(list, term, value) {
  const dt = document.createElement("dt");
  dt.textContent = term;
  const dd = document.createElement("dd");
  dd.textContent = value;
  list.append(dt, dd);
}

function sectionTitle(text) {
  const title = document.createElement("h3");
  title.textContent = text;
  return title;
}

function buildTable(headers, rows, numericFrom) {
  const table = document.createElement("table");
  table.className = "detail-table";
  const thead = document.createElement("thead");
  const headRow = document.createElement("tr");
  headers.forEach((header, index) => {
    const cell = document.createElement("th");
    cell.textContent = header;
    if (index >= numericFrom) {
      cell.className = "num";
    }
    headRow.append(cell);
  });
  thead.append(headRow);
  const tbody = document.createElement("tbody");
  for (const values of rows) {
    const row = document.createElement("tr");
    values.forEach((value, index) => {
      row.append(createCell(value, index >= numericFrom ? "num" : ""));
    });
    tbody.append(row);
  }
  table.append(thead, tbody);
  return table;
}

function renderKpi(kpi) {
  setText("kpi-revenue", formatCents(kpi.revenue_cents));
  setText("kpi-cogs", formatCents(kpi.cogs_cents));
  setText("kpi-expenses", formatCents(kpi.expenses_cents));
  setText("kpi-net-profit", formatCents(kpi.net_profit_cents));
  setText("kpi-margin", formatPercent(kpi.margin_percent));
  setText("kpi-inventory", formatCents(kpi.inventory_value_cents));
}

function renderProductBreakdown(items) {
  const tbody = byId("product-breakdown-body");
  tbody.replaceChildren();
  if (!items.length) {
    emptyRow(tbody, 7, "Товары не найдены");
    return;
  }
  for (const item of items) {
    tbody.append(createRow([
      createCell(`${item.name} (${item.sku})`),
      createCell(formatCents(item.revenue_cents), "num"),
      createCell(formatCents(item.cogs_cents), "num"),
      createCell(formatCents(item.expenses_cents), "num"),
      createCell(formatCents(item.net_profit_cents), "num strong"),
      createCell(formatPercent(item.margin_percent), "num"),
      createCell(formatCents(item.inventory_value_cents), "num"),
    ]));
  }
}

function renderMarketplaceBreakdown(items) {
  const tbody = byId("marketplace-breakdown-body");
  tbody.replaceChildren();
  if (!items.length) {
    emptyRow(tbody, 6, "Нет данных по маркетплейсам");
    return;
  }
  for (const item of items) {
    tbody.append(createRow([
      createCell(MARKETPLACE_LABELS[item.marketplace] ?? item.marketplace),
      createCell(formatCents(item.revenue_cents), "num"),
      createCell(formatCents(item.cogs_cents), "num"),
      createCell(formatCents(item.expenses_cents), "num"),
      createCell(formatCents(item.net_profit_cents), "num strong"),
      createCell(formatPercent(item.margin_percent), "num"),
    ]));
  }
}

function renderExpenseStructure(items) {
  const container = byId("expense-structure");
  container.replaceChildren();
  if (!items.length) {
    const message = document.createElement("p");
    message.className = "muted";
    message.textContent = "Расходов за период нет";
    container.append(message);
    return;
  }
  const maximum = items.reduce((value, item) => Math.max(value, item.amount_cents), 0);
  const total = items.reduce((value, item) => value + item.amount_cents, 0);
  for (const item of items) {
    const row = document.createElement("div");
    row.className = "expense-row";
    const isMaximum = maximum > 0 && item.amount_cents === maximum;
    if (isMaximum) {
      row.classList.add("is-max");
    }
    const head = document.createElement("div");
    head.className = "expense-head";
    const label = document.createElement("span");
    label.className = "expense-label";
    label.textContent = EXPENSE_LABELS[item.category] ?? item.category;
    if (isMaximum) {
      const badge = document.createElement("span");
      badge.className = "badge";
      badge.textContent = "максимум";
      label.append(" ", badge);
    }
    const share = total > 0 ? Math.round((item.amount_cents * 1000) / total) / 10 : 0;
    const value = document.createElement("span");
    value.className = "expense-value";
    value.textContent = `${formatCents(item.amount_cents)} · ${formatPercent(share)}`;
    head.append(label, value);
    const track = document.createElement("div");
    track.className = "expense-track";
    const bar = document.createElement("div");
    bar.className = "expense-bar";
    bar.style.width = `${maximum > 0 ? Math.max((item.amount_cents / maximum) * 100, 2) : 0}%`;
    track.append(bar);
    row.append(head, track);
    container.append(row);
  }
}

function renderInventory(report) {
  setText("inventory-as-of", report.as_of ? `на ${formatDate(report.as_of)}` : "");
  setText("inventory-total-qty", `${report.total_qty} шт.`);
  setText("inventory-total-value", formatCents(report.total_value_cents));
  const tbody = byId("inventory-body");
  tbody.replaceChildren();
  if (!report.products.length) {
    emptyRow(tbody, 4, "Остатков на дату нет");
    return;
  }
  for (const product of report.products) {
    const lots = document.createElement("ul");
    lots.className = "lot-list";
    for (const lot of product.lots) {
      const item = document.createElement("li");
      item.textContent = `Партия #${lot.lot_id} от ${formatDate(lot.received_at)}: ${lot.remaining_qty} из ${lot.qty} шт. по ${formatCents(lot.unit_cost_cents)} = ${formatCents(lot.remaining_value_cents)}`;
      lots.append(item);
    }
    const lotsCell = document.createElement("td");
    lotsCell.append(lots);
    tbody.append(createRow([
      createCell(`${product.name} (${product.sku})`),
      createCell(`${product.qty} шт.`, "num"),
      createCell(formatCents(product.value_cents), "num"),
      lotsCell,
    ]));
  }
}

function renderPurchases(journal) {
  const tbody = byId("purchases-journal-body");
  tbody.replaceChildren();
  if (!journal.purchases.length) {
    emptyRow(tbody, 8, "Поступлений за период нет");
    return;
  }
  for (const entry of journal.purchases) {
    const toggle = detailButton();
    const row = createRow([
      createCell(formatDate(entry.received_at)),
      createCell(`${entry.product_name} (${entry.sku})`),
      createCell(`${entry.qty} шт.`, "num"),
      createCell(formatCents(entry.unit_cost_cents), "num"),
      createCell(formatCents(entry.total_cents), "num"),
      createCell(entry.supplier || "—"),
      createCell(`${entry.remaining_qty} шт. · ${formatCents(entry.remaining_value_cents)}`, "num"),
      actionCell(toggle),
    ]);
    tbody.append(row);
    const detail = detailRow(row.children.length);
    const list = document.createElement("dl");
    list.className = "detail-list";
    addDefinition(list, "Партия", `#${entry.id}`);
    addDefinition(list, "Поставщик", entry.supplier || "—");
    addDefinition(list, "Документ", entry.external_document || "—");
    addDefinition(list, "Остаток партии", `${entry.remaining_qty} шт. на ${formatCents(entry.remaining_value_cents)}`);
    detail.cell.append(list);
    tbody.append(detail.row);
    toggle.addEventListener("click", () => toggleDetails(toggle, detail.row));
  }
}

function renderSaleDetails(container, entry) {
  container.append(sectionTitle("Списание себестоимости по партиям FIFO"));
  if (!entry.allocations.length) {
    const message = document.createElement("p");
    message.className = "muted";
    message.textContent = "Нет данных о списании";
    container.append(message);
  } else {
    const rows = entry.allocations.map((allocation) => [
      `#${allocation.lot_id}`,
      `${allocation.qty} шт.`,
      formatCents(allocation.unit_cost_cents),
      formatCents(allocation.cost_cents),
    ]);
    container.append(buildTable(["Партия", "Кол-во", "Цена за шт.", "Себестоимость"], rows, 1));
  }
  container.append(sectionTitle("Состав прибыли"));
  const list = document.createElement("dl");
  list.className = "detail-list profit-list";
  addDefinition(list, "Выручка", formatCents(entry.revenue_cents));
  addDefinition(list, "Себестоимость FIFO", `−${formatCents(entry.cogs_cents)}`);
  for (const expense of entry.expenses) {
    const label = EXPENSE_LABELS[expense.category] ?? expense.category;
    addDefinition(list, `Расходы: ${label}`, `−${formatCents(expense.amount_cents)}`);
  }
  addDefinition(list, "Чистая прибыль", formatCents(entry.net_profit_cents));
  container.append(list);
}

function renderSales(journal) {
  const tbody = byId("sales-journal-body");
  tbody.replaceChildren();
  if (!journal.sales.length) {
    emptyRow(tbody, 11, "Продаж за период нет");
    return;
  }
  for (const entry of journal.sales) {
    const toggle = detailButton();
    const row = createRow([
      createCell(formatDate(entry.sold_at)),
      createCell(MARKETPLACE_LABELS[entry.marketplace] ?? entry.marketplace),
      createCell(`${entry.product_name} (${entry.sku})`),
      createCell(`${entry.qty} шт.`, "num"),
      createCell(formatCents(entry.unit_price_cents), "num"),
      createCell(formatCents(entry.revenue_cents), "num"),
      createCell(formatCents(entry.cogs_cents), "num"),
      createCell(formatCents(entry.expenses_cents), "num"),
      createCell(formatCents(entry.net_profit_cents), "num strong"),
      createCell(formatPercent(entry.margin_percent), "num"),
      actionCell(toggle),
    ]);
    tbody.append(row);
    const detail = detailRow(row.children.length);
    renderSaleDetails(detail.cell, entry);
    tbody.append(detail.row);
    toggle.addEventListener("click", () => toggleDetails(toggle, detail.row));
  }
}

function renderDashboard(report) {
  renderKpi(report.kpi);
  renderProductBreakdown(report.by_product);
  renderMarketplaceBreakdown(report.by_marketplace);
  renderExpenseStructure(report.expense_structure);
}

function clearDashboardError() {
  const node = byId("dashboard-error");
  node.textContent = "";
  node.hidden = true;
}

function showDashboardError(message) {
  const node = byId("dashboard-error");
  node.textContent = message;
  node.hidden = false;
}

function clearFormErrors(form) {
  form.querySelectorAll(".field-error").forEach((node) => node.remove());
  form.querySelectorAll(".is-invalid").forEach((node) => node.classList.remove("is-invalid"));
  const status = form.querySelector(".form-status");
  if (status) {
    status.textContent = "";
    status.className = "form-status";
  }
}

function setFormStatus(form, message, kind) {
  const status = form.querySelector(".form-status");
  status.textContent = message;
  status.className = `form-status ${kind}`;
}

function setFieldError(form, field, message) {
  const input = form.querySelector(`[data-field="${field}"]`);
  if (!input) {
    setFormStatus(form, message, "error");
    return;
  }
  input.classList.add("is-invalid");
  const note = document.createElement("small");
  note.className = "field-error";
  note.textContent = message;
  input.closest(".field").append(note);
}

function showApiError(form, error) {
  clearFormErrors(form);
  if (!(error instanceof ApiError)) {
    setFormStatus(form, "Не удалось выполнить запрос. Проверьте подключение к серверу.", "error");
    return;
  }
  if (error.code === "insufficient_stock") {
    const available = error.details?.available_qty ?? 0;
    const requested = error.details?.requested_qty ?? 0;
    setFormStatus(form, `Недостаточно остатка: доступно ${available} шт., запрошено ${requested} шт.`, "error");
    setFieldError(form, "qty", "Недостаточно остатка на выбранную дату");
    return;
  }
  if (error.code === "validation_error") {
    const field = error.details?.field ?? "";
    const label = FIELD_LABELS[field] ?? "значение";
    setFormStatus(form, `Проверьте поле «${label}»`, "error");
    if (field) {
      setFieldError(form, field, `Некорректное значение поля «${label}»`);
    }
    return;
  }
  setFormStatus(form, "Не удалось сохранить запись. Попробуйте ещё раз.", "error");
}

function applyDefaultDates() {
  for (const inputId of ["purchase-date", "sale-date"]) {
    const input = byId(inputId);
    if (!input.value && state.period.to) {
      input.value = state.period.to;
    }
  }
}

async function reload(period = state.period) {
  const params = new URLSearchParams();
  if (period.from) {
    params.set("from", period.from);
  }
  if (period.to) {
    params.set("to", period.to);
  }
  try {
    const dashboard = await getJSON(`/api/dashboard?${params.toString()}`);
    state.period = { from: dashboard.from, to: dashboard.to };
    byId("period-from").value = dashboard.from;
    byId("period-to").value = dashboard.to;
    const query = new URLSearchParams({ from: dashboard.from, to: dashboard.to });
    const [inventory, purchases, sales] = await Promise.all([
      getJSON(`/api/inventory?as_of=${encodeURIComponent(dashboard.to)}`),
      getJSON(`/api/purchases?${query.toString()}`),
      getJSON(`/api/sales?${query.toString()}`),
    ]);
    renderDashboard(dashboard);
    renderInventory(inventory);
    renderPurchases(purchases);
    renderSales(sales);
    applyDefaultDates();
    clearDashboardError();
    clearFormErrors(byId("period-form"));
  } catch (error) {
    if (error instanceof ApiError && error.code === "validation_error") {
      const field = error.details?.field ?? "";
      if (field) {
        setFieldError(byId("period-form"), field, "Некорректная дата периода");
      }
      showDashboardError("Проверьте период: даты должны быть корректны и идти по возрастанию");
      return;
    }
    showDashboardError("Не удалось загрузить данные. Проверьте, что сервер запущен, и повторите попытку.");
  }
}

function populateProductSelects(products) {
  for (const select of [byId("purchase-product"), byId("sale-product")]) {
    const current = select.value;
    select.replaceChildren();
    const placeholder = document.createElement("option");
    placeholder.value = "";
    placeholder.textContent = "Выберите товар";
    select.append(placeholder);
    for (const product of products) {
      const option = document.createElement("option");
      option.value = String(product.id);
      option.textContent = `${product.name} (${product.sku})`;
      select.append(option);
    }
    if (current) {
      select.value = current;
    }
  }
}

async function loadProducts() {
  try {
    const body = await getJSON("/api/products");
    populateProductSelects(body.products ?? []);
  } catch {
    showDashboardError("Не удалось загрузить список товаров");
  }
}

function integerValue(inputId) {
  const raw = byId(inputId).value.trim();
  if (!/^\d+$/.test(raw)) {
    return 0;
  }
  const value = Number(raw);
  return Number.isSafeInteger(value) && value > 0 ? value : 0;
}

function moneyValue(form, inputId, field) {
  try {
    return rublesToCents(byId(inputId).value);
  } catch (error) {
    setFieldError(form, field, error.message);
    return null;
  }
}

function moneyValueOrZero(form, inputId, field) {
  if (byId(inputId).value.trim() === "") {
    return 0;
  }
  return moneyValue(form, inputId, field);
}

async function handlePeriodSubmit(event) {
  event.preventDefault();
  const form = event.currentTarget;
  clearFormErrors(form);
  const from = byId("period-from").value;
  const to = byId("period-to").value;
  if (from && to && from > to) {
    setFieldError(form, "to", "Дата окончания не может быть раньше даты начала");
    return;
  }
  await reload({ from, to });
}

async function handlePurchaseSubmit(event) {
  event.preventDefault();
  const form = event.currentTarget;
  clearFormErrors(form);
  const productID = Number(byId("purchase-product").value);
  if (!productID) {
    setFieldError(form, "product_id", "Выберите товар");
    return;
  }
  const qty = integerValue("purchase-qty");
  if (!qty) {
    setFieldError(form, "qty", "Количество должно быть целым положительным числом");
    return;
  }
  const unitCost = moneyValue(form, "purchase-unit-cost", "unit_cost_cents");
  if (unitCost === null) {
    return;
  }
  const receivedAt = byId("purchase-date").value;
  if (!receivedAt) {
    setFieldError(form, "received_at", "Укажите дату поступления");
    return;
  }
  try {
    await postJSON("/api/purchases", {
      product_id: productID,
      qty,
      unit_cost_cents: unitCost,
      received_at: receivedAt,
      supplier: byId("purchase-supplier").value.trim(),
      external_document: byId("purchase-document").value.trim(),
    });
    form.reset();
    setFormStatus(form, "Поступление сохранено", "success");
    await reload();
  } catch (error) {
    showApiError(form, error);
  }
}

async function handleSaleSubmit(event) {
  event.preventDefault();
  const form = event.currentTarget;
  clearFormErrors(form);
  const productID = Number(byId("sale-product").value);
  if (!productID) {
    setFieldError(form, "product_id", "Выберите товар");
    return;
  }
  const marketplace = byId("sale-marketplace").value;
  const qty = integerValue("sale-qty");
  if (!qty) {
    setFieldError(form, "qty", "Количество должно быть целым положительным числом");
    return;
  }
  const unitPrice = moneyValue(form, "sale-unit-price", "unit_price_cents");
  if (unitPrice === null) {
    return;
  }
  const commission = moneyValueOrZero(form, "sale-commission", "commission_cents");
  if (commission === null) {
    return;
  }
  const logistics = moneyValueOrZero(form, "sale-logistics", "logistics_cents");
  if (logistics === null) {
    return;
  }
  const ads = moneyValueOrZero(form, "sale-ads", "ads_cents");
  if (ads === null) {
    return;
  }
  const soldAt = byId("sale-date").value;
  if (!soldAt) {
    setFieldError(form, "sold_at", "Укажите дату продажи");
    return;
  }
  try {
    await postJSON("/api/sales", {
      product_id: productID,
      marketplace,
      qty,
      unit_price_cents: unitPrice,
      sold_at: soldAt,
      commission_cents: commission,
      logistics_cents: logistics,
      ads_cents: ads,
    });
    form.reset();
    setFormStatus(form, "Продажа сохранена", "success");
    await reload();
  } catch (error) {
    showApiError(form, error);
  }
}

function bindForms() {
  byId("period-form").addEventListener("submit", handlePeriodSubmit);
  byId("purchase-form").addEventListener("submit", handlePurchaseSubmit);
  byId("sale-form").addEventListener("submit", handleSaleSubmit);
}

async function init() {
  bindForms();
  await loadProducts();
  await reload({ from: "", to: "" });
}

init();
