// Regole pure del portale del fornitore e della gestione degli affidamenti (suppliersApi.ts):
// tempo rimasto in parole, azioni possibili per stadio, date «AAAA-MM-GG» nel giorno locale.
// Niente import: le prove (web/test/suppliers.test.ts) le usano così come sono.

export type TempoRimasto = { kind: "none" } | { kind: "overdue" | "left"; unit: "now" | "hours" | "days"; n: number };

const HOUR = 3_600_000;

/**
 * Quanto manca alla scadenza (o da quanto è passata): sotto un'ora «adesso», fino a 48 ore in ore,
 * oltre in giorni interi. Le ore e i giorni si contano per difetto: «restano 3 giorni» vuol dire
 * almeno tre giorni pieni.
 */
export function tempoRimasto(due: string | null | undefined, now: Date = new Date()): TempoRimasto {
  if (!due) return { kind: "none" };
  const at = new Date(due).getTime();
  if (Number.isNaN(at)) return { kind: "none" };
  const diff = at - now.getTime();
  const kind = diff < 0 ? "overdue" : "left";
  const hours = Math.floor(Math.abs(diff) / HOUR);
  if (hours < 1) return { kind, unit: "now", n: 0 };
  if (hours < 48) return { kind, unit: "hours", n: hours };
  return { kind, unit: "days", n: Math.floor(hours / 24) };
}

export type ActionPortal = "take" | "start" | "resolve";

/**
 * Azioni del fornitore su una vulnerabilità, la principale per prima: aperta → «Prendo io» e
 * «Inizio»; presa in carico → «Inizio» e «Risolta»; in correzione → «Risolta». Le critiche non le
 * chiude il fornitore (le chiude chi ne risponde nell'azienda): per loro niente «Risolta».
 */
export function actionsFor(stage: string, severity: string): ActionPortal[] {
  const out: ActionPortal[] =
    stage === "open"
      ? ["take", "start"]
      : stage === "taken"
        ? ["start", "resolve"]
        : stage === "in_progress"
          ? ["resolve"]
          : [];
  return severity === "critical" ? out.filter((a) => a !== "resolve") : out;
}

/** «AAAA-MM-GG» come data del giorno locale (new Date("AAAA-MM-GG") sarebbe la mezzanotte UTC). */
export function giorno(ymd: string): Date | null {
  const m = /^(\d{4})-(\d{2})-(\d{2})$/.exec(ymd);
  return m ? new Date(Number(m[1]), Number(m[2]) - 1, Number(m[3])) : null;
}

/** La data locale come «AAAA-MM-GG». */
export function ymd(d: Date): string {
  const p = (n: number) => String(n).padStart(2, "0");
  return `${d.getFullYear()}-${p(d.getMonth() + 1)}-${p(d.getDate())}`;
}

/** Lo stesso giorno, `months` mesi dopo (a fine mese si ferma all'ultimo giorno del mese). */
export function moreMonths(d: Date, months: number): Date {
  const out = new Date(d.getFullYear(), d.getMonth() + months, 1);
  const last = new Date(out.getFullYear(), out.getMonth() + 1, 0).getDate();
  out.setDate(Math.min(d.getDate(), last));
  return out;
}

/** Fine proposta per un nuovo affidamento (sei mesi) e fine massima consentita (un anno). */
export function proposalEnd(oggi: Date = new Date()): { proposta: string; minima: string; maximum: string } {
  const domani = new Date(oggi.getFullYear(), oggi.getMonth(), oggi.getDate() + 1);
  return { proposta: ymd(moreMonths(oggi, 6)), minima: ymd(domani), maximum: ymd(moreMonths(oggi, 12)) };
}
