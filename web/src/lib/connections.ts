// Le regole di lettura dei collegamenti: che cosa si vede, in che ordine, e che cosa è arrivato da quando si aspetta.
import type { ApplicationHealth, Connection, ConnectionState, ServiceHealth, Why } from "../api/connectionsApi";
import { searchFlag, searchText } from "../routeSearch.ts";

/** I gruppi che si scelgono, prima ciò che si è rotto. «supplier» si racconta a parte. */
export const GROUPS = ["stopped", "part", "never", "all"] as const satisfies ConnectionState[];
export type Group = (typeof GROUPS)[number];

/** Il colore di ogni stato, uguale ovunque lo si legga. */
export const TONE: Record<ConnectionState, string> = {
  stopped: "text-danger",
  part: "text-flag",
  never: "text-muted",
  all: "text-ok",
  supplier: "text-muted",
};

export type LinksSearch = { app?: string; connect?: boolean; state?: Group; mine?: boolean };

export const isGroup = (v: unknown): v is Group => GROUPS.includes(v as Group);

export function validateLinks(s: Record<string, unknown>): LinksSearch {
  return {
    app: searchText(s.app),
    connect: searchFlag(s.connect),
    state: isGroup(s.state) ? s.state : undefined,
    mine: searchFlag(s.mine),
  };
}

export function counts(apps: ApplicationHealth[]): Record<ConnectionState, number> {
  const n = { stopped: 0, part: 0, never: 0, all: 0, supplier: 0 };
  for (const a of apps) n[a.state]++;
  return n;
}

/** Il gruppo da aprire: quello chiesto, altrimenti il primo che ha bisogno di qualcuno. */
export function opened(apps: ApplicationHealth[], wanted?: Group): Group {
  const n = counts(apps);
  return wanted ?? GROUPS.find((g) => n[g] > 0) ?? "all";
}

/** Gli stessi motivi detti una volta sola, con i servizi a cui valgono. */
export function reasons(why: Why[]): { why: Why; services: string[] }[] {
  const same = new Map<string, { why: Why; services: string[] }>();
  for (const w of why) {
    const key = [w.code, w.since?.slice(0, 10) ?? "", w.every].join("|");
    const found = same.get(key);
    if (found) found.services.push(w.service);
    else same.set(key, { why: w, services: [w.service] });
  }
  return [...same.values()];
}

/** Un nome di servizio ricavato dal titolo dell'applicazione: minuscolo, senza accenti, con i trattini. */
export function serviceNameFrom(title: string): string {
  return title
    .normalize("NFD")
    .replace(/[\u0300-\u036f]/g, "")
    .toLowerCase()
    .replace(/[^a-z0-9]+/g, "-")
    .replace(/^-+|-+$/g, "")
    .slice(0, 60);
}

/** arrived: arrivato da quando si aspetta; before: c'era già; waiting: mai visto. */
export type Arrival = "arrived" | "before" | "waiting";
export type Progress = { used: boolean; scans: Arrival; deploys: Arrival; where: Arrival; service?: ServiceHealth };

const when = (at: string | null, since: string): Arrival => (!at ? "waiting" : at >= since ? "arrived" : "before");

/** Che cosa è arrivato da un servizio da quando esiste la chiave più recente. */
export function progress(c: Connection, service: string): Progress {
  const key = c.keys[0];
  const since = key ? new Date(key.created_at).toISOString() : c.now;
  const s = c.application.services.find((x) => x.name.toLowerCase() === service.toLowerCase());
  const iso = (at: string | null | undefined) => (at ? new Date(at).toISOString() : null);
  const deploys = when(iso(s?.deploy_at), since);
  return {
    used: !!key?.last_used_at,
    scans: when(iso(s?.scan_at), since),
    deploys,
    where: s?.located ? deploys : "waiting",
    service: s,
  };
}

const SETTLE = 15_000;
/** La pipeline ha usato la chiave da qualche secondo e non è arrivato niente: quasi sempre l'invio è stato rifiutato. */
export function refused(c: Connection, p: Progress): boolean {
  const used = c.keys[0]?.last_used_at;
  return !!used && p.scans !== "arrived" && p.deploys !== "arrived" && Date.parse(c.now) - Date.parse(used) > SETTLE;
}
