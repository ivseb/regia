// Regole pure delle campagne con ricette e di Renovate governato (DevSecOps, passo 5;
// pages/vulnerabilita/Campagne.tsx, PoliticaRenovate.tsx, RenovateServizio.tsx): ordine e conteggio
// degli stati dei bersagli, percentuale, strada peggiore della ricetta, scadenza predefinita,
// aggiornamenti da guardare prima e controllo della politica di Renovate.
// Niente import: le prove (web/test/vulnCampaign.test.ts) le usano così come sono. Le chiamate
// all'API stanno in vulnCampaignApi.ts.

/** Stati di un bersaglio, nell'ordine in cui si mostrano (prima quelli da guardare). */
export const STATI = ["late", "todo", "waiting_upstream", "in_progress", "ready", "released", "not_affected", "exception"] as const;
export type StatoBersaglio = (typeof STATI)[number];

/** Gli stati che chiudono un bersaglio: rilasciato o escluso. */
export const CHIUSI: StatoBersaglio[] = ["released", "not_affected", "exception"];

/** Le strade di correzione, dalla più leggera alla più invasiva (come fixStrategies nel server). */
export const STRADE = ["lockfile", "direct", "parent", "base_image", "os_packages", "remove", "major", "override"] as const;

/** Il peso di una strada: più è alto, più è invasiva; -1 se sconosciuta o vuota. */
export function pesoStrada(s: string | null | undefined): number {
  return (STRADE as readonly string[]).indexOf(s ?? "");
}

/** La correzione ha usato una strada peggiore (più invasiva) di quella consigliata dalla ricetta. */
export function stradaPeggiore(ricetta: string | null | undefined, usata: string | null | undefined): boolean {
  const r = pesoStrada(ricetta);
  const u = pesoStrada(usata);
  return r >= 0 && u >= 0 && u > r;
}

/** Quanti bersagli per stato, con tutti gli stati presenti (anche a zero). */
export function contaStati(targets: { state: string }[]): Record<StatoBersaglio, number> {
  const out = Object.fromEntries(STATI.map((s) => [s, 0])) as Record<StatoBersaglio, number>;
  for (const t of targets) {
    if ((STATI as readonly string[]).includes(t.state)) out[t.state as StatoBersaglio]++;
  }
  return out;
}

/** La percentuale di avanzamento, per difetto: 2 su 3 fa 66. Zero bersagli fa 0. */
export function percentuale(done: number, total: number): number {
  if (!Number.isFinite(done) || !Number.isFinite(total) || total <= 0) return 0;
  return Math.max(0, Math.min(100, Math.floor((done * 100) / total)));
}

/** I bersagli nell'ordine degli stati, poi per nome del servizio. */
export function ordinaBersagli<T extends { state: string; service: string }>(targets: T[]): T[] {
  const i = (s: string) => {
    const k = (STATI as readonly string[]).indexOf(s);
    return k < 0 ? STATI.length : k;
  };
  return [...targets].sort((a, b) => i(a.state) - i(b.state) || a.service.localeCompare(b.service));
}

/** Giorni interi alla scadenza: 0 oggi (entro 24 ore), negativi se passata. null senza data. */
export function giorniAllaScadenza(due: string | null | undefined, now: number = Date.now()): number | null {
  if (!due) return null;
  const t = Date.parse(due);
  if (Number.isNaN(t)) return null;
  const diff = t - now;
  if (diff >= 0) return Math.floor(diff / 86_400_000);
  return -Math.floor(-diff / 86_400_000) - 1;
}

/**
 * La scadenza che il server propone se non se ne sceglie una: 48 ore per le critiche, altrimenti
 * la scadenza più vicina dei finding aperti se è nel futuro, altrimenti due settimane.
 */
export function scadenzaPredefinita(severity: string, firstDue: string | null | undefined, now: number = Date.now()): Date {
  if (severity === "critical") return new Date(now + 48 * 3_600_000);
  const d = firstDue ? Date.parse(firstDue) : NaN;
  if (!Number.isNaN(d) && d > now) return new Date(d);
  return new Date(now + 14 * 86_400_000);
}

export type Rischio = "locked" | "override" | "ok";
const RISCHIO: Record<string, number> = { locked: 0, override: 1, ok: 2 };

/** Gli aggiornamenti del robot: prima quelli che litigano con una correzione, poi gli override, poi i più vecchi. */
export function ordinaAggiornamenti<T extends { risk: string; opened_at: string; ref: string }>(xs: T[]): T[] {
  return [...xs].sort((a, b) => (RISCHIO[a.risk] ?? 3) - (RISCHIO[b.risk] ?? 3) || Date.parse(a.opened_at) - Date.parse(b.opened_at) || a.ref.localeCompare(b.ref));
}

/** Quanti aggiornamenti sono da guardare (bloccati da una correzione o con un override). */
export function daGuardare(xs: { risk: string }[]): number {
  return xs.filter((x) => x.risk === "locked" || x.risk === "override").length;
}

/** Un aggiornamento con il servizio e l'applicazione da cui viene (quanto basta per filtrare). */
type AggConApp = { application_key: string | null; application: string | null; risk: string };

/**
 * Le applicazioni degli aggiornamenti aperti, per nome, con quanti ne hanno e quanti da guardare;
 * chiave vuota per i servizi senza applicazione (ultima voce).
 */
export function applicazioniAggiornamenti(xs: AggConApp[]): { key: string; name: string; count: number; risky: number }[] {
  const m = new Map<string, { key: string; name: string; count: number; risky: number }>();
  for (const x of xs) {
    const key = x.application_key ?? "";
    const g = m.get(key) ?? { key, name: x.application ?? "", count: 0, risky: 0 };
    g.count++;
    if (x.risk === "locked" || x.risk === "override") g.risky++;
    m.set(key, g);
  }
  return [...m.values()].sort((a, b) => (a.key === "" ? 1 : 0) - (b.key === "" ? 1 : 0) || a.name.localeCompare(b.name) || a.key.localeCompare(b.key));
}

/** Gli aggiornamenti di un'applicazione (chiave vuota: tutti; "-": quelli senza applicazione). */
export function aggiornamentiDi<T extends { application_key: string | null }>(xs: T[], app: string): T[] {
  if (app === "") return xs;
  if (app === "-") return xs.filter((x) => !x.application_key);
  return xs.filter((x) => x.application_key === app);
}

export type ClasseRenovate = { min_release_age_days: number; automerge: string };

/**
 * I problemi della politica di Renovate prima di salvarla, come codici d'errore del server:
 * renovate_classes (manca una criticità), renovate_days (giorni fuori scala),
 * renovate_automerge_critical (unione da sé sulle critiche).
 */
export function problemiPolitica(classes: Record<string, ClasseRenovate> | null | undefined, crits: string[], maxDays: number): string[] {
  const out: string[] = [];
  for (const k of crits) {
    const c = classes?.[k];
    if (!c) {
      if (!out.includes("renovate_classes")) out.push("renovate_classes");
      continue;
    }
    if (!Number.isInteger(c.min_release_age_days) || c.min_release_age_days < 0 || c.min_release_age_days > maxDays) {
      if (!out.includes("renovate_days")) out.push("renovate_days");
    }
    if (k === "critical" && c.automerge !== "none" && !out.includes("renovate_automerge_critical")) out.push("renovate_automerge_critical");
  }
  return out;
}

/** Il JSON scritto bene (rientro di due spazi), o il testo così com'è se non è JSON. */
export function jsonLeggibile(s: string | null | undefined): string {
  if (!s) return "";
  try {
    return JSON.stringify(JSON.parse(s), null, 2);
  } catch {
    return s;
  }
}
