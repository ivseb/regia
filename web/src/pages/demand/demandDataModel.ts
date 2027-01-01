import type { ClearNeed, FieldLock } from "../../api/blocksApi";
import type { DemandPatch } from "../../api/demandApi";
import type { DemandView } from "../../api/elementTypes";
import { amountText, parseAmount } from "../../lib/money.ts";

/** Il dettaglio può aggiungere i vincoli della fase ai dati della domanda. */
export type DemandDataView = DemandView & {
  locks?: Record<string, FieldLock>;
  needed?: Record<string, ClearNeed>;
};

export type DemandForm = {
  unit: string;
  driver: string;
  mandatory: boolean;
  deadline: string;
  desired: string;
  from: string;
  to: string;
  low: string;
  high: string;
  days: string;
  reason: string;
};

/** only identifica la riga da correggere. Una stringa vuota apre tutti i dati liberi. */
export type DemandDraft = DemandForm & { editing: boolean; only: string };

const day = (iso?: string | null) => iso?.slice(0, 10) ?? "";

export const fromDemand = (d?: DemandView): DemandForm => ({
  unit: d?.requesting_unit_id ?? "",
  driver: d?.driver ?? "",
  mandatory: d?.is_mandatory ?? false,
  deadline: day(d?.regulatory_deadline),
  desired: day(d?.desired_date),
  from: d?.period_from ?? "",
  to: d?.period_to ?? "",
  low: amountText(d?.estimate_low_cents),
  high: amountText(d?.estimate_high_cents),
  days: d?.estimate_effort_days != null ? String(d.estimate_effort_days) : "",
  reason: "",
});

/** I trimestri si inviano sempre insieme. Se l'intervallo si inverte, prevale il valore appena scelto. */
export function changeQuarter(form: DemandForm, side: "from" | "to", value: string) {
  if (!value) return { from: "", to: "" };
  if (side === "from") return { from: value, to: form.to && form.to >= value ? form.to : value };
  return { from: form.from && form.from <= value ? form.from : value, to: value };
}

/** Un campo omesso conserva il valore salvato. Per le stime, clear distingue la cancellazione dall'omissione. */
export function demandChanges(d: DemandView, form: DemandForm): DemandPatch {
  const patch: DemandPatch = {};
  if (form.unit !== (d.requesting_unit_id ?? "")) patch.requesting_unit_id = form.unit;
  if (form.driver !== (d.driver ?? "")) patch.driver = form.driver;
  if (form.mandatory !== d.is_mandatory) patch.is_mandatory = form.mandatory;
  if (form.deadline !== day(d.regulatory_deadline)) patch.regulatory_deadline = form.deadline;
  if (form.desired !== day(d.desired_date)) patch.desired_date = form.desired;
  if (form.from !== (d.period_from ?? "") || form.to !== (d.period_to ?? "")) {
    patch.period_from = form.from;
    patch.period_to = form.to;
  }
  const low = parseAmount(form.low);
  const high = parseAmount(form.high);
  const days = form.days.trim() ? Number(form.days.replace(",", ".")) : null;
  if (low != null && low !== d.estimate_low_cents) patch.estimate_low_cents = low;
  if (high != null && high !== d.estimate_high_cents) patch.estimate_high_cents = high;
  if (days != null && days !== d.estimate_effort_days) patch.estimate_effort_days = days;
  const clear: NonNullable<DemandPatch["clear"]> = [];
  if (low == null && d.estimate_low_cents != null) clear.push("estimate_low_cents");
  if (high == null && d.estimate_high_cents != null) clear.push("estimate_high_cents");
  if (days == null && d.estimate_effort_days != null) clear.push("estimate_effort_days");
  if (clear.length) patch.clear = clear;
  if (form.reason.trim()) patch.reason = form.reason.trim();
  return patch;
}

/** L'avviso sul superamento dell'importo approvato riguarda le modifiche economiche, non le sole giornate. */
export function estimateReview(d: DemandView, form: DemandForm) {
  const approved = d.approved_cents ?? null;
  const high = parseAmount(form.high);
  const changed = parseAmount(form.low) !== (d.estimate_low_cents ?? null) || high !== (d.estimate_high_cents ?? null);
  const over = changed && approved != null && high != null && high > approved ? high - approved : 0;
  const needReason = form.mandatory !== d.is_mandatory || (approved != null && changed);
  return { approved, over, needReason };
}

export type DemandField = Exclude<keyof DemandForm, "reason">;

/** Il server invia blocchi e requisiti con le chiavi del processo. I due trimestri condividono il blocco. */
export const fieldKey = {
  unit: "unit",
  driver: "driver",
  deadline: "regulatory_deadline",
  desired: "desired_date",
  from: "period",
  to: "period",
  mandatory: "mandatory",
  low: "estimate_min",
  high: "estimate_max",
  days: "person_days",
} as const satisfies Record<DemandField, string>;

export type CanCorrect = (lock: FieldLock) => boolean;

/** Nella correzione di una stima i due importi possono avere autorizzazioni diverse. */
export function demandFields(d: DemandDataView, only: string, canCorrect: CanCorrect) {
  const editable: DemandField[] = [];
  const locked: DemandField[] = [];
  const selected = only === "period" ? ["from", "to"] : only === "estimate" ? ["low", "high"] : [only];
  for (const id of Object.keys(fieldKey) as DemandField[]) {
    if (only && !selected.includes(id)) continue;
    const lock = d.locks?.[fieldKey[id]];
    if (lock && (!only || !canCorrect(lock))) locked.push(id);
    else editable.push(id);
  }
  return { editable, locked };
}

/** Una sola nota per i dati che richiedono lo stesso rimedio, con i nomi di tutti i campi coinvolti. */
export function lockNotes(d: DemandDataView, canCorrect: CanCorrect) {
  const notes: { lock: FieldLock; names: string[] }[] = [];
  for (const lock of Object.values(d.locks ?? {})) {
    if (canCorrect(lock)) continue;
    const same = notes.find(
      (n) => n.lock.until === lock.until && n.lock.correct_by?.join() === lock.correct_by?.join(),
    );
    if (same) same.names.push(lock.name);
    else notes.push({ lock, names: [lock.name] });
  }
  return notes;
}
