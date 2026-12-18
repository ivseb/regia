// Regole pure del triage delle vulnerabilità e dell'orologio per fase (pages/vulnerabilities/):
// durate in parole, larghezze della barra delle fasi, ambito di una dichiarazione, EPSS in
// percentuale, date «AAAA-MM-GG» nel giorno locale e controllo del modulo di triage.
// Niente import: le prove (web/test/vulnTriage.test.ts) le usano così come sono.

export type Fase = "triage" | "fix" | "approval" | "release";
/** Le quattro fasi nell'ordine in cui passa il tempo di una vulnerabilità. */
export const FASI: Fase[] = ["triage", "fix", "approval", "release"];

/** Il tempo di una vulnerabilità per fase, in ore (GET …/vuln/items/{id}, campo phases). */
export type Fasi = {
  triage_hours: number;
  fix_hours: number;
  approval_hours: number;
  release_hours: number;
  /** triage, fix, approval, exception (orologio fermo), release o done. */
  current: string;
};

/** Ore di una fase: mai negative, zero se il dato manca. */
export function oreDi(p: Fasi, f: Fase): number {
  const v = p[`${f}_hours`];
  return typeof v === "number" && Number.isFinite(v) && v > 0 ? v : 0;
}

/** La fase in corso, se è una delle quattro (eccezione e chiusura non lo sono). */
export function stageInProgress(current: string | null | undefined): Fase | null {
  return (FASI as string[]).includes(current ?? "") ? (current as Fase) : null;
}

export type Duration = { unit: "none" } | { unit: "lt1h" } | { unit: "hours" | "days"; n: number };

/**
 * Una durata in ore detta a parole: sotto un'ora «meno di un'ora», fino a 48 ore in ore,
 * oltre in giorni (arrotondati). Nulla o non valida: nessun dato.
 */
export function durata(h: number | null | undefined): Duration {
  if (h == null || !Number.isFinite(h) || h < 0) return { unit: "none" };
  if (h < 1) return { unit: "lt1h" };
  if (h < 48) return { unit: "hours", n: Math.round(h) };
  return { unit: "days", n: Math.round(h / 24) };
}

export type Segmento = { fase: Fase; ore: number; percent: number; inProgress: boolean };

/** Larghezza minima (in percento) di una fase breve, perché resti visibile nella barra. */
export const MIN_PERCENTO = 4;

/**
 * I tratti della barra delle fasi: solo le fasi con del tempo, in proporzione alle ore, con un
 * minimo di MIN_PERCENTO per le fasi brevi. La somma fa 100 (al decimo); nessuna fase con del
 * tempo, nessun tratto.
 */
export function stageSegments(p: Fasi): Segmento[] {
  const vive = FASI.filter((f) => oreDi(p, f) > 0);
  const tot = vive.reduce((s, f) => s + oreDi(p, f), 0);
  if (tot <= 0) return [];
  const grezzi = vive.map((f) => (oreDi(p, f) / tot) * 100);
  const small = grezzi.map((x) => x < MIN_PERCENTO);
  const fissi = small.filter(Boolean).length * MIN_PERCENTO;
  const resto = grezzi.reduce((s, x, i) => (small[i] ? s : s + x), 0);
  const pct = grezzi.map((x, i) => (small[i] ? MIN_PERCENTO : (x / resto) * (100 - fissi)));
  const tondi = pct.map((x) => Math.round(x * 10) / 10);
  // Il resto dell'arrotondamento va al tratto più lungo: la barra è sempre piena.
  const scarto = Math.round((100 - tondi.reduce((s, x) => s + x, 0)) * 10) / 10;
  if (scarto !== 0) {
    const i = tondi.indexOf(Math.max(...tondi));
    tondi[i] = Math.round((tondi[i] + scarto) * 10) / 10;
  }
  const corrente = stageInProgress(p.current);
  return vive.map((f, i) => ({ fase: f, ore: oreDi(p, f), percent: tondi[i], inProgress: f === corrente }));
}

/** Le fasi da elencare sotto la barra: quelle con del tempo e quella in corso, anche se appena iniziata. */
export function stageLegend(p: Fasi): { fase: Fase; ore: number; inProgress: boolean }[] {
  const corrente = stageInProgress(p.current);
  return FASI.filter((f) => oreDi(p, f) > 0 || f === corrente).map((f) => ({
    fase: f,
    ore: oreDi(p, f),
    inProgress: f === corrente,
  }));
}

export type Ambito = { kind: "all" | "allPkg" | "app" | "appPkg"; app: string; pkg: string };

/**
 * L'ambito di una dichiarazione: tutte le applicazioni o una, tutti i pacchetti o uno.
 * Il nome dell'applicazione è il titolo, altrimenti la chiave.
 */
export function ambito(st: {
  application?: string | null;
  application_key?: string | null;
  package?: string | null;
}): Ambito {
  const app = (st.application ?? "").trim() || (st.application_key ?? "").trim();
  const pkg = (st.package ?? "").trim();
  if (!app) return { kind: pkg ? "allPkg" : "all", app: "", pkg };
  return { kind: pkg ? "appPkg" : "app", app, pkg };
}

/**
 * L'EPSS (da 0 a 1) in percentuale: intera da 10% in su, al decimo sotto. Un valore positivo
 * più piccolo di un decimo si dice «meno di 0,1%». Nullo o fuori intervallo: niente.
 */
export function epssPercent(e: number | null | undefined): { n: number; less: boolean } | null {
  if (e == null || !Number.isFinite(e) || e < 0 || e > 1) return null;
  const p = e * 100;
  if (p > 0 && p < 0.1) return { n: 0.1, less: true };
  return { n: p >= 10 ? Math.round(p) : Math.round(p * 10) / 10, less: false };
}

/** Data «AAAA-MM-GG» nel giorno locale, tra n giorni da now. */
export function moreDays(n: number, now: Date = new Date()): string {
  const d = new Date(now.getFullYear(), now.getMonth(), now.getDate() + n);
  const p = (x: number) => String(x).padStart(2, "0");
  return `${d.getFullYear()}-${p(d.getMonth() + 1)}-${p(d.getDate())}`;
}

/** Giorni interi alla scadenza (negativi se passata), contati come il server: troncati. */
export function daysTo(due: string | null | undefined, now: Date = new Date()): number | null {
  if (!due) return null;
  const at = new Date(due).getTime();
  if (Number.isNaN(at)) return null;
  return Math.trunc((at - now.getTime()) / 86_400_000);
}

/** Scadenza predefinita di una dichiarazione, in giorni. */
export const GIORNI_PREDEFINITI = 180;

export type Modulo = {
  status: "" | "not_affected" | "affected";
  /** "*" = tutte le applicazioni; "" = non ancora scelto; altrimenti l'id dell'applicazione. */
  scope: string;
  justification: string;
  note: string;
  until: string;
};

/**
 * Cosa manca al modulo di triage perché si possa inviare: la risposta, l'ambito, il motivo
 * (solo per «non ci riguarda»), la nota e una scadenza futura entro maxDays.
 */
export function missingInModule(
  m: Modulo,
  maxDays: number,
  now: Date = new Date(),
): ("status" | "scope" | "justification" | "note" | "until")[] {
  const out: ("status" | "scope" | "justification" | "note" | "until")[] = [];
  if (!m.status) out.push("status");
  if (!m.scope) out.push("scope");
  if (m.status === "not_affected" && !m.justification) out.push("justification");
  if (!m.note.trim()) out.push("note");
  if (!/^\d{4}-\d{2}-\d{2}$/.test(m.until) || m.until < moreDays(1, now) || m.until > moreDays(maxDays, now))
    out.push("until");
  return out;
}

/** Il corpo di POST …/vuln/statements dal modulo: senza pacchetto né applicazione se valgono per tutti. */
export function declarationBody(
  cve: string,
  pkg: string,
  m: Modulo,
): {
  cve: string;
  package?: string;
  application?: string;
  status: string;
  justification?: string;
  note: string;
  until: string;
} {
  return {
    cve,
    ...(pkg ? { package: pkg } : {}),
    ...(m.scope && m.scope !== "*" ? { application: m.scope } : {}),
    status: m.status,
    ...(m.status === "not_affected" ? { justification: m.justification } : {}),
    note: m.note.trim(),
    until: m.until,
  };
}
