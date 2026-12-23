// Le regole di lettura della sintesi della sicurezza: quali righe mostrare, con che numero e in che ordine, e il
// foglio di calcolo del report. Il server manda i dati, qui si contano e si confrontano.
import type { App, Ask, Coverage, Month, Posture, PostureFilter, Waiver } from "../api/postureApi";
import { searchFlag, searchText } from "../routeSearch.ts";

export const LINES = [
  "exploited",
  "reach",
  "requests",
  "closures",
  "unapproved",
  "expiring",
  "coverage",
  "silent",
  "trend",
] as const;
export type LineKey = (typeof LINES)[number];
export const PERIODS = [30, 90, 365] as const;
export type Period = (typeof PERIODS)[number];
export type PostureSearch = {
  area?: string;
  supplier?: string;
  all?: boolean;
  days?: Period;
  open?: LineKey;
  report?: boolean;
};

export function validatePosture(s: Record<string, unknown>): PostureSearch {
  return {
    area: searchText(s.area),
    supplier: searchText(s.supplier),
    all: searchFlag(s.all),
    days: PERIODS.find((d) => d === Number(s.days) && d !== 30),
    open: LINES.find((l) => l === s.open),
    report: searchFlag(s.report),
  };
}

export const toFilter = (s: PostureSearch): PostureFilter => ({
  area: s.area,
  supplier: s.supplier,
  scope: s.all ? "all" : undefined,
  days: s.days ?? 30,
});

export const isFiltered = (s: PostureSearch): boolean => !!(s.area || s.supplier || s.all || s.days);

/** I soli filtri, come si ricordano in una vista salvata. */
export function filterQuery(s: PostureSearch): string {
  const p = new URLSearchParams();
  if (s.area) p.set("area", s.area);
  if (s.supplier) p.set("supplier", s.supplier);
  if (s.all) p.set("all", "1");
  if (s.days) p.set("days", String(s.days));
  return p.toString();
}
export const fromQuery = (q: string): PostureSearch => validatePosture(Object.fromEntries(new URLSearchParams(q)));

/** Il pulsante di un rischio in scadenza dice solo ciò che chi guarda può fare. */
export function expiryAction(w: Pick<Waiver, "can_renew" | "can_revoke">) {
  if (!w.can_revoke) return "posture.a.renewOnly";
  return w.can_renew ? "posture.a.renew" : "posture.a.closeOnly";
}

/** Le richieste già mostrate accanto a un problema usato in attacchi: non si contano una seconda volta. */
function besideProblem(o: Posture): Set<string> {
  return new Set(o.exploited.flatMap((x) => x.problems.map((p) => p.waiver ?? "")).filter(Boolean));
}
export const requests = (o: Posture): Waiver[] => {
  const beside = besideProblem(o);
  return o.waivers.filter((w) => w.pending && !beside.has(w.id));
};
export const expiring = (o: Posture): Waiver[] => o.waivers.filter((w) => !w.pending);
/** Un rischio accettato da decidere di nuovo prima della scadenza: da allora è cambiato qualcosa. */
export const outdated = (w: Waiver): boolean => !w.pending && (!!w.lost_protection || w.newly_exploited);
const plain = (s: string) => s.normalize("NFD").replace(/\p{M}/gu, "").toLowerCase();
/** Vero se ogni parola cercata sta nel nome, senza badare ad accenti e maiuscole. */
export const matches = (name: string, text: string): boolean =>
  plain(text)
    .split(/\s+/)
    .every((word) => plain(name).includes(word));

export const uncovered = (o: Posture): Coverage[] => o.coverage.filter((c) => !c.complete);
export const unseen = (o: Posture) => o.unapproved.filter((i) => !i.seen);
/** Le richieste che chi guarda può decidere adesso. */
export const decidable = (o: Posture): Waiver[] => o.waivers.filter((w) => w.pending && w.can_decide);

export type Share = { pct: number | null; due: number; onTime: number };
function share(months: Month[]): Share {
  const due = months.reduce((n, m) => n + m.due, 0);
  const onTime = months.reduce((n, m) => n + m.on_time, 0);
  return { due, onTime, pct: due ? Math.round((100 * onTime) / due) : null };
}
/** La quota corretta in tempo nel periodo e in quello subito prima, se dentro l'andamento ci sta. */
export function onTime(trend: Month[], days: number): { now: Share; before: Share } {
  const n = days <= 30 ? 1 : days <= 90 ? 3 : 12;
  const end = trend.length;
  return { now: share(trend.slice(end - n)), before: share(trend.slice(Math.max(0, end - 2 * n), end - n)) };
}

/** Quante cose ci sono in una riga; zero la nasconde. */
export function count(o: Posture, line: LineKey): number {
  switch (line) {
    case "exploited":
      return o.exploited.length;
    case "reach":
      return o.reach.now;
    case "requests":
      return requests(o).length;
    case "closures":
      return o.closures.length;
    case "unapproved":
      return unseen(o).length;
    case "expiring":
      return expiring(o).length;
    case "coverage":
      return uncovered(o).length;
    case "silent":
      return o.silent.length + o.stopped;
    case "trend":
      return onTime(o.trend, 365).now.due;
  }
}

/** Prima di chi non risponde nessuno, così la mancanza si vede. */
export const responsible = (a: App): string => a.lead || a.team;

const cell = (v: string | number) => {
  // Un testo che comincia come una formula si scrive preceduto da un apice: il foglio di calcolo non la esegue.
  const s = typeof v === "string" && /^[=+\-@\t\r]/.test(v) ? `'${v}` : String(v);
  return /[;"\n\r]/.test(s) ? `"${s.replaceAll('"', '""')}"` : s;
};
/** Punto e virgola, righe CRLF e segno d'ordine dei byte: si apre in Excel senza passaggi. */
export const csv = (rows: (string | number)[][]): string =>
  "\ufeff" + rows.map((r) => r.map(cell).join(";")).join("\r\n") + "\r\n";

/** Una data AAAA-MM-GG spostata di `n` giorni. */
export function addDays(iso: string, n: number): string {
  const d = new Date(`${iso}T00:00:00Z`);
  d.setUTCDate(d.getUTCDate() + n);
  return d.toISOString().slice(0, 10);
}
/** I giorni da oggi a una data AAAA-MM-GG; zero se manca. */
export function daysUntil(iso: string, now = new Date()): number {
  if (!iso) return 0;
  const today = Date.UTC(now.getFullYear(), now.getMonth(), now.getDate());
  return Math.round((new Date(`${iso}T00:00:00Z`).getTime() - today) / 86_400_000);
}

/** Una domanda della sicurezza con ciò a cui si riferisce. */
export type Question = { ask: Ask; app: App; about: string };

/** Le domande ancora senza risposta, dalla più vecchia. */
export function questions(o: Posture): Question[] {
  const all: { ask: Ask | null; app: App; about: string }[] = [
    ...o.exploited.map((x) => ({ ask: x.ask, app: x.application, about: "" })),
    ...o.unapproved.map((x) => ({ ask: x.ask, app: x.application, about: x.version })),
    ...o.waivers.map((x) => ({ ask: x.ask, app: x.application, about: x.key })),
    ...o.coverage.map((x) => ({ ask: x.ask, app: x.application, about: "" })),
  ];
  return all
    .filter((x): x is Question => !!x.ask && !!x.ask.asked_at && !x.ask.answered_at && !x.ask.closed_at)
    .sort((a, b) => (a.ask.asked_at ?? "").localeCompare(b.ask.asked_at ?? ""));
}

/** Ciò che riguarda una sola applicazione. */
export const ofApp = <T extends { application: App }>(list: T[], a: App) =>
  list.filter((x) => x.application.id === a.id);

/** Un'applicazione con qualcosa in scadenza, da spiegare o che manca. */
export function hasWork(o: Posture, a: App): boolean {
  return [o.exploited, o.deadlines, unseen(o), o.waivers, uncovered(o)].some((l) =>
    (l as { application: App }[]).some((x) => x.application.id === a.id),
  );
}

/** Un'applicazione con un problema usato in attacchi, da correggere o accettato prima di saperlo: viene prima delle altre. */
export function attacked(o: Posture, a: App): boolean {
  return ofApp(o.exploited, a).length > 0 || ofApp(o.waivers, a).some((w) => w.newly_exploited);
}

/** Una domanda senza risposta si sollecita al massimo una volta al giorno, come nel server. */
export function askState(ask: Ask | null, now = Date.now()): "new" | "again" | "wait" {
  const last = ask?.reminded_at ?? ask?.asked_at;
  if (!last || ask?.answered_at) return "new";
  return now - new Date(last).getTime() < 86_400_000 ? "wait" : "again";
}

/** I controlli che mancano o sono vecchi. */
export const missing = (c: Coverage) => c.controls.filter((x) => x.status === "never" || x.status === "stale");
