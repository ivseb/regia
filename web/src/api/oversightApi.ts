// Governo dei progetti. Server: internal/modules/projects/oversight.
import { call, q } from "./";

export type OversightState = "stalled" | "at_risk" | "watch" | "ok";
export type WaitKind = "review" | "compile" | "approval" | "passage";
export type Named = { id: string; name: string };

export type Counts = { due: number; on_time: number; late: number; skipped: number; missed: number };

/** Perché guardare un progetto: il codice con i suoi dati, la frase la scrive words.ts. */
export type Reason = { code: string; what?: string; who?: string; days?: number; limit?: number; count?: number };

export type OverseenProject = {
  id: string;
  key: string;
  title: string;
  coordinators: Named[];
  departments: Named[];
  phase: string;
  /** Giorni lavorativi nella fase; max_days è zero se la fase non ha un massimo. */
  days: number;
  max_days: number;
  state: OversightState;
  change?: "new" | "worse" | "recovered";
  reasons: Reason[];
  next: { kind: "milestone" | "phase" | WaitKind; what: string; date?: string } | null;
  counts: Counts;
};

/** Chi deve muoversi: il team o il ruolo, chi coordina, le persone. Le persone arrivano solo se c'è un ritardo. */
export type Whose = { who?: string; coordinator?: boolean; people?: string[] };

export type Wait = Whose & {
  kind: WaitKind;
  id: string;
  project_id: string;
  what: string;
  part?: string;
  days: number;
  /** Zero se non c'è un termine. */
  limit: number;
  late: number;
  /** La fase in cui il progetto non può entrare finché manca. */
  holds?: string;
  reminded: boolean;
};

export type Skip = {
  kind: "passage" | "waiver" | "by_admin";
  id: string;
  project_id: string;
  what: string;
  detail: string[];
  date: string;
  who: string;
  reason: string;
  read_at: string | null;
};

export type StepStatus = "on_time" | "late" | "skipped" | "missed" | "open";
export type Step = Whose & {
  kind: "gate" | "phase" | "review" | "approval" | "plan_gate" | "document" | "report" | "role";
  what: string;
  part?: string;
  status: StepStatus;
  days?: number;
  limit?: number;
  late?: number;
  date?: string;
  reason?: string;
};

export type Overview = {
  projects: OverseenProject[];
  waits: Wait[];
  skips: Skip[];
  missing: (Step & { project_id: string })[];
  since: string | null;
  can_act: boolean;
  can_mark: boolean;
};

export type FollowedPath = {
  id: string;
  key: string;
  title: string;
  counts: Counts;
  groups: { kind: "phase" | "plan" | "documents"; name: string; current: boolean; steps: Step[] }[];
};

export type TeamTime = {
  team: string;
  coordinator?: boolean;
  /** La valutazione più frequente, per aprirne i tempi nella configurazione. */
  type: string;
  median: number;
  limit: number;
  answers: number;
  in_time: number;
};
export type PhaseTime = { process?: string; phase: string; median: number | null; max_days: number; over: string[] };
export type Times = { months: number; teams: TeamTime[]; phases: PhaseTime[] };

/** Si rinfrescano insieme dopo un sollecito, una rilettura o un punto. */
export const oversightKeys = { all: ["projects-oversight"] as const };

export const oversightApi = {
  overview: () => call<Overview>("GET", "/projects/oversight"),
  times: () => call<Times>("GET", "/projects/oversight/times"),
  path: (ref: string) => call<FollowedPath>("GET", `/projects/${q(ref)}/followed-path`),
  takePoint: () => call<void>("POST", "/projects/oversight/point"),
  markRead: (s: Pick<Skip, "kind" | "id">) =>
    call<void>("POST", "/projects/oversight/read", { kind: s.kind, id: s.id }),
  remind: (w: Pick<Wait, "kind" | "id">) =>
    call<void>("POST", "/projects/oversight/remind", { kind: w.kind, id: w.id }),
};
