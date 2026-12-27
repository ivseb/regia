import type { EVProject } from "../../api";

/** Quanto lavoro è fatto, quanto doveva esserlo e che cosa ne segue per i soldi: ciò che si legge in parole. */
export type ValueView = {
  /** Percentuali intere. `planned` manca se il piano non ha date. */
  done: number;
  planned: number | null;
  pace: "late" | "ahead" | "onTime" | null;
  /** Quanto vale nel budget il lavoro fatto, quanto si è speso fino al mese della misura e la differenza (positiva se è
   *  costato di più). Le fatture dei mesi dopo restano fuori, quindi il mese si dice. */
  month: string;
  worth: number;
  spent: number;
  extra: number;
  /** Quanto costerà alla fine se si continua così, e di quanto si scosta dal budget; manca finché non c'è lavoro fatto o spesa. */
  end: { total: number; over: number } | null;
};

/** Uno scarto di un punto sta nell'arrotondamento: si dice «in ritardo» solo da due punti in su. */
const SLACK = 1;

/** `used` è quanto il lavoro ha già speso e ordinato in tutto: la previsione non può stare sotto. */
export function valueView(d: Pick<EVProject, "bac_cents" | "plan_start" | "latest">, used = 0): ValueView | null {
  const l = d.latest;
  if (!l || l.bac_cents <= 0) return null;
  const done = Math.round(l.percent_complete);
  const planned = d.plan_start ? Math.round((l.pv_cents / l.bac_cents) * 100) : null;
  const total = l.eac_cents == null ? null : Math.max(l.eac_cents, used);
  const gap = planned == null ? null : done - planned;
  return {
    done,
    planned,
    pace: gap == null ? null : gap < -SLACK ? "late" : gap > SLACK ? "ahead" : "onTime",
    month: l.period_end,
    worth: l.ev_cents,
    spent: l.ac_cents,
    extra: l.ac_cents - l.ev_cents,
    end: total == null ? null : { total, over: total - l.bac_cents },
  };
}

/** La percentuale scritta a mano: un numero da 0 a 100, con la virgola o il punto; altrimenti niente. */
export function parsePercent(text: string): number | null {
  const s = text.trim().replace("%", "").trim().replace(",", ".");
  if (!/^\d{1,3}(\.\d+)?$/.test(s)) return null;
  const v = Number(s);
  return v <= 100 ? v : null;
}
