/** Un cambio: un numero maggiore di zero, con la virgola o il punto per i decimali; altrimenti niente. */
export function parseRate(text: string): number | null {
  const s = text.trim().replace(",", ".");
  if (!/^\d+(\.\d+)?$/.test(s)) return null;
  const v = Number(s);
  return v > 0 ? v : null;
}

/** Le soglie di avviso: percentuali intere tra 1 e 200 separate da virgole o spazi; niente se una non si legge. */
export function parseThresholds(text: string): number[] | null {
  const parts = text
    .split(/[,;\s]+/)
    .map((p) => p.replace(/%$/, ""))
    .filter(Boolean);
  if (parts.length === 0 || parts.some((p) => !/^\d{1,3}$/.test(p))) return null;
  const out = [...new Set(parts.map(Number))].sort((a, b) => a - b);
  return out[0] >= 1 && out[out.length - 1] <= 200 ? out : null;
}
