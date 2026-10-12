export function parseMoney(value: string): number | null {
  const trimmed = value.trim();
  if (!trimmed) return null;
  const match = /^(\d{1,10})(?:\.(\d{1,2}))?$/.exec(trimmed);
  if (!match) throw new Error("Enter an amount with up to two decimal places.");
  const amount = Number(match[1]) * 100 + Number((match[2] ?? "").padEnd(2, "0"));
  if (amount > 100000000000) throw new Error("Amount must be 1,000,000,000.00 or less.");
  return amount;
}

export function moneyText(value: number | null | undefined): string {
  if (value == null) return "";
  const amount = Math.abs(value);
  return `${value < 0 ? "-" : ""}${Math.floor(amount / 100)}.${String(amount % 100).padStart(2, "0")}`;
}

export function moneyLabel(value: number | null | undefined, currency: string): string {
  return value == null ? "—" : `${currency} ${moneyText(value)}`;
}
