const rubleFormatter = new Intl.NumberFormat("ru-RU", { maximumFractionDigits: 0 });
const percentFormatter = new Intl.NumberFormat("ru-RU", {
  minimumFractionDigits: 0,
  maximumFractionDigits: 2,
});

export function formatCents(cents) {
  const raw = BigInt(Math.trunc(Number(cents)));
  const sign = raw < 0n ? "−" : "";
  const absolute = raw < 0n ? -raw : raw;
  const rubles = absolute / 100n;
  const kopecks = absolute % 100n;
  return `${sign}${rubleFormatter.format(rubles)},${String(kopecks).padStart(2, "0")} ₽`;
}

export function formatPercent(percent) {
  return `${percentFormatter.format(Number(percent))} %`;
}

export function formatDate(value) {
  if (typeof value !== "string" || value.length !== 10) {
    return value ?? "";
  }
  const [year, month, day] = value.split("-");
  return `${day}.${month}.${year}`;
}

export function rublesToCents(input) {
  const compact = String(input ?? "")
    .trim()
    .replace(/[\s ]/g, "")
    .replace(",", ".");
  if (compact === "") {
    throw new Error("Укажите сумму в рублях");
  }
  if (!/^\d+(\.\d{1,2})?$/.test(compact)) {
    throw new Error("Сумма должна быть неотрицательным числом не более чем с двумя знаками после запятой");
  }
  const [rubles, fraction = ""] = compact.split(".");
  const cents = BigInt(rubles) * 100n + BigInt(fraction.padEnd(2, "0"));
  if (cents > BigInt(Number.MAX_SAFE_INTEGER)) {
    throw new Error("Сумма слишком велика");
  }
  return Number(cents);
}
