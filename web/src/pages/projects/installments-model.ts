// Le rate di un anno mentre si scrivono (ProjectMoney.tsx), senza interfaccia.
import type { Installment, MoneyYear } from "../../api/fundsApi";
import { amountText, parseAmount } from "../../lib/money.ts";

/** I testi dei campi, per posizione della rata. */
export type InstallmentTexts = Record<number, string>;

/** Gli importi delle rate con ciò che si sta scrivendo; `missing` è quanto manca per coprire l'anno, null se un importo non si legge. */
export function written(year: MoneyYear, texts: InstallmentTexts) {
  const amounts = year.installments.map((r) => {
    const text = texts[r.position];
    return {
      position: r.position,
      amount_cents: text === undefined ? r.amount_cents : text.trim() ? parseAmount(text) : 0,
    };
  });
  const unreadable = amounts.some((a) => a.amount_cents == null || a.amount_cents < 0);
  const sum = amounts.reduce((s, a) => s + (a.amount_cents ?? 0), 0);
  return {
    amounts: amounts.map((a) => ({ position: a.position, amount_cents: a.amount_cents ?? 0 })),
    missing: unreadable ? null : year.assigned_cents - year.earlier_cents - sum,
    changed: amounts.some((a, i) => a.amount_cents !== year.installments[i].amount_cents),
  };
}

/** Ciò che resta dopo le rate sbloccate, diviso in parti uguali a euro interi; l'ultima prende il resto. */
export function splitRest(year: MoneyYear): InstallmentTexts {
  const open = year.installments.filter((r) => !r.released_at);
  const given = year.installments.filter((r) => r.released_at).reduce((s, r) => s + r.amount_cents, 0);
  const rest = year.assigned_cents - year.earlier_cents - given;
  const each = Math.floor(rest / Math.max(1, open.length) / 100) * 100;
  return Object.fromEntries(
    open.map((r, i) => [r.position, amountText(i === open.length - 1 ? rest - each * (open.length - 1) : each)]),
  );
}

/** La prossima rata da sbloccare: la prima non ancora data che ha dei soldi. */
export const nextInstallment = (year: MoneyYear) =>
  year.installments.find((r) => !r.released_at && r.amount_cents > 0)?.position;

/** Una rata con dei soldi non ancora sbloccata quando il suo periodo è già finito. */
export const isLate = (r: Installment, today: string) => !r.released_at && r.amount_cents > 0 && r.ends_on < today;
