// Correzione di un dato bloccato dalla fase (internal/engine/fields/fields_corrections.go): il server
// risponde validation.correction_reason con ciò che cambia, l'effetto e chi verrà avvisato; un dialogo unico
// lo mostra e chiede il motivo, poi la chiamata si ripete con l'intestazione X-Regia-Reason.

export type CorrectionValue = { value: unknown; label?: string };
export type CorrectionChange = {
  key: string;
  name: string;
  /** Come si legge il valore: money, date, bool, driver, unit, days, period, o il tipo del campo aggiunto. */
  kind: string;
  from: CorrectionValue;
  to: CorrectionValue;
  /** Ciò che si muove altrove: `unit` e `unit_linked` (con le unità dei budget già collegati). */
  effect?: { key: "unit" | "unit_linked"; names?: string[] };
};
export type CorrectionAsk = {
  key: string;
  phase: string;
  changes: CorrectionChange[];
  told: string[];
  reason?: string;
};

type Asker = (ask: CorrectionAsk) => Promise<string | null>;
let asker: Asker | null = null;

/** Il guscio registra il dialogo; null lo toglie. */
export function setCorrectionAsker(fn: Asker | null) {
  asker = fn;
}

/** Chiede il motivo (null: chi agisce ha annullato, o nessun dialogo è montato). */
export function askCorrection(params: Record<string, unknown> | undefined, body: unknown): Promise<string | null> {
  const p = (params ?? {}) as Partial<CorrectionAsk>;
  const written = (body as { reason?: unknown } | undefined)?.reason;
  return asker
    ? asker({
        key: p.key ?? "",
        phase: p.phase ?? "",
        changes: p.changes ?? [],
        told: p.told ?? [],
        // Il motivo già scritto nel modulo non si chiede due volte.
        reason: typeof written === "string" ? written : undefined,
      })
    : Promise.resolve(null);
}

export const CORRECTION_REASON = "validation.correction_reason";
