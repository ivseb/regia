// Importi: due sole forme, in un solo posto.
//  - BREVE (moneyShort) per riquadri, cruscotti, intestazioni e colonne di sintesi:
//    «850 €», «129 k€», «1,2 M€», «1,07 M€».
//  - ESATTA (moneyExact) per righe contabili, moduli, dettagli, trasferimenti, errori e tutto ciò
//    che si confronta al centesimo: «4.000 €», «1.234,56 €» (senza decimali se sono zero).
// In inglese valgono le stesse regole con i separatori della lingua.
import { loc } from "../i18n/format.ts";

/** «4.000 €», non «4000 €»: l'italiano di Intl non raggruppa le migliaia con quattro cifre. */
export const GROUP_ALWAYS = "always" as unknown as boolean;

const symbol = (currency: string) => (currency === "EUR" ? "€" : ` ${currency}`);

const cache = new Map<string, Intl.NumberFormat>();
function nf(currency: string, digits: number): Intl.NumberFormat {
  const k = `${loc()}|${currency}|${digits}`;
  let f = cache.get(k);
  if (!f) {
    try {
      f = new Intl.NumberFormat(loc(), {
        style: "currency",
        currency,
        minimumFractionDigits: digits,
        maximumFractionDigits: digits,
        useGrouping: GROUP_ALWAYS,
      });
    } catch {
      f = new Intl.NumberFormat(loc(), {
        minimumFractionDigits: digits,
        maximumFractionDigits: digits,
        useGrouping: GROUP_ALWAYS,
      });
    }
    cache.set(k, f);
  }
  return f;
}

const plain = (v: number, max: number) =>
  v.toLocaleString(loc(), { maximumFractionDigits: max, useGrouping: GROUP_ALWAYS });

/** Forma breve di un importo in centesimi. Vuoto: «—». */
export function moneyShort(cents: number | null | undefined, currency = "EUR"): string {
  if (cents == null || Number.isNaN(cents)) return "—";
  const v = cents / 100;
  const abs = Math.abs(v);
  const s = symbol(currency);
  if (abs >= 1_000_000 || Math.round(abs / 1000) >= 1000) return `${plain(v / 1_000_000, 2)} M${s}`;
  if (abs >= 1000) return `${plain(v / 1000, 0)} k${s}`;
  return `${plain(v, 0)} ${s.trim()}`;
}

/** Forma esatta: due decimali solo se ci sono centesimi. */
export function moneyExact(cents: number | null | undefined, currency = "EUR"): string {
  if (cents == null || Number.isNaN(cents)) return "—";
  return nf(currency, Math.round(cents) % 100 === 0 ? 0 : 2).format(cents / 100);
}

/** Intervallo in forma breve: «400–550 k€». */
export function moneyShortRange(
  low: number | null | undefined,
  high: number | null | undefined,
  currency = "EUR",
): string {
  if (low == null && high == null) return "—";
  if (low == null || high == null || low === high) return moneyShort(high ?? low, currency);
  const a = moneyShort(low, currency);
  const b = moneyShort(high, currency);
  const ua = a.replace(/^[-\d.,\s ]+/, "");
  const ub = b.replace(/^[-\d.,\s ]+/, "");
  return ua && ua === ub ? `${a.slice(0, a.length - ua.length).trim()}–${b}` : `${a}–${b}`;
}
