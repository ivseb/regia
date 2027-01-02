// La sintesi della sicurezza (internal/api/devsecops/devsecops_posture.go): che cosa guarda chi ne risponde, le
// domande a chi segue le applicazioni e le risposte a chi chiede di accettare un rischio.
import { call, q } from "./";
import { queryString } from "../http";
import type { ReachCounts } from "./reachApi";

export type App = {
  id: string;
  key: string;
  title: string;
  area_id: string;
  area: string;
  team: string;
  lead: string;
  supplier: string;
  important: boolean;
  exposed: boolean;
  yours: boolean;
};
export type AskKind = "exploited" | "release" | "waiver" | "control" | "reach";
export type Ask = {
  id: string;
  kind: AskKind;
  application_id: string;
  deployment_id?: string;
  exception_id?: string;
  message: string;
  asked_by: string;
  asked_at: string | null;
  reminded_at: string | null;
  answer: string;
  answered_by: string;
  answered_at: string | null;
  closed_by: string;
  closed_at: string | null;
  close_note: string;
  /** Entro quando, e la data che chi risponde vorrebbe al suo posto (AAAA-MM-GG o vuote). */
  due: string;
  wanted: string;
  taken_by: string;
  taken_at: string | null;
  done_by: string;
  done_at: string | null;
  said: string;
  reply: string;
  /** Data per fatta, ma un controllo l'ha trovata ancora: quando e dove. */
  found_at: string | null;
  found_where: string[];
  outcome: "" | "checked" | "accepted" | "seen" | "withdrawn";
};
export type Problem = {
  cve: string;
  package: string;
  summary: string;
  fixed_in: string;
  first_seen: string | null;
  due_at: string | null;
  findings: string[];
  services: string[];
  waiver?: string;
  /** Usato anche da chi blocca i dati e chiede un riscatto. */
  ransomware: boolean;
};
export type Exploited = {
  application: App;
  problems: Problem[];
  due_at: string | null;
  late: boolean;
  ask: Ask | null;
};
export type Install = {
  id: string;
  application: App;
  service: string;
  version: string;
  environment: string;
  at: string;
  asked: boolean;
  reasons: { label?: string; message?: string; status?: string }[] | null;
  ask: Ask | null;
  seen: boolean;
};
export type Severity = "critical" | "high" | "medium" | "low";
export type Waiver = {
  id: string;
  key: string;
  application: App;
  reason: string;
  compensating: string;
  until: string;
  days_left: number;
  asked_days: number;
  max_days: number;
  pending: boolean;
  plan: boolean;
  /** La protezione che fermava il problema quando il rischio è stato accettato, se non vale più. */
  lost_protection?: string;
  /** Dopo che il rischio è stato accettato si è saputo che il problema è usato in attacchi. */
  newly_exploited: boolean;
  worst: Severity;
  exploited: boolean;
  cves: string[];
  packages: string[];
  requested_by: string;
  /** L'ha chiesto chi guarda. */
  by_you: boolean;
  requested_at: string;
  renewals: number;
  max_renewals: number | null;
  can_decide: boolean;
  by_admin: boolean;
  waiting: string[];
  /** Chi deve rispondere dopo: fino ad allora il rischio non è accettato. */
  then: string[];
  can_renew: boolean;
  renew_from?: string;
  can_revoke: boolean;
  renewing: boolean;
  ask: Ask | null;
};
/** Un problema che qualcuno ha dichiarato non contare: resta aperto finché una seconda persona non conferma. */
export type Closure = {
  id: string;
  kind: "statement" | "false_positive";
  applications: App[];
  problem: string;
  package: string;
  summary: string;
  justification: string;
  note: string;
  worst: Severity;
  exploited: boolean;
  author: string;
  /** L'ha dichiarato chi guarda. */
  by_you: boolean;
  at: string;
  can_decide: boolean;
  by_admin: boolean;
};
export type ControlKind = "libraries" | "code" | "secrets" | "config" | "test";
export type Control = {
  kind: ControlKind;
  status: "ok" | "stale" | "never" | "exempt";
  at: string | null;
  services: string[];
  booked?: boolean;
};
export type Coverage = { application: App; controls: Control[]; complete: boolean; ask: Ask | null };
export type Month = { month: string; due: number; on_time: number };
export type AreaRow = {
  id: string;
  name: string;
  applications: number;
  exploited: number;
  unapproved: number;
  waivers: number;
  uncovered: number;
  due: number;
  on_time: number;
};
export type Decided = {
  key: string;
  application: string;
  reason: string;
  until: string;
  accepted: boolean;
  by: string;
  at: string;
  comment: string;
};
export type Silent = { id: string; name: string; kind: string; at: string | null; failed: boolean };
export type Deadline = { application: App; late: number; soon: number; due_at: string | null };
export type Posture = {
  at: string;
  days: number;
  applications: number;
  total: number;
  important: number;
  unrated: number;
  exploited: Exploited[];
  exploited_before: number;
  unapproved: Install[];
  unapproved_before: number;
  gate_active: boolean;
  waivers: Waiver[];
  closures: Closure[];
  second_person: "off" | "critical" | "high";
  public_lists: boolean;
  coverage: Coverage[];
  trend: Month[];
  areas: AreaRow[];
  decided: Decided[];
  silent: Silent[];
  /** Le applicazioni la cui pipeline ha smesso di mandare dati. */
  stopped: number;
  deadlines: Deadline[];
  reach: ReachCounts;
  mine: App[];
  area_options: { id: string; name: string }[];
  supplier_options: string[];
  secures: boolean;
  leads: boolean;
};
export type PostureFilter = {
  area?: string;
  supplier?: string;
  scope?: "all";
  days?: number;
  mine?: boolean;
};
export type LibraryAnswer = {
  uses: { application: App; service: string; library: string; version: string; at: string }[];
  unknown: { application: App; services: string[] }[];
  checked: number;
  more: boolean;
};
export type WaiverAnswer = { accept: boolean; reason: string; until?: string };

const B = "/devsecops/posture";
const decisionPath = (id: string) => `/devsecops/vuln/exceptions/${q(id)}/decision`;

export const postureApi = {
  get: (f: PostureFilter) => call<Posture>("GET", B + queryString(f, "1")),
  library: (name: string, version: string) =>
    call<LibraryAnswer>("GET", `${B}/library${queryString({ q: name, version })}`),
  ask: (kind: AskKind, target: string, message: string) =>
    call<{ people: number; reminder: boolean }>("POST", `${B}/asks`, { kind, target, message }),
  monthly: () => call<{ on: boolean; query: string }>("GET", `${B}/monthly`),
  setMonthly: (on: boolean, query: string) => call<void>("PUT", `${B}/monthly`, { on, query }),
  answer: (id: string, answer: string) => call<void>("POST", `${B}/asks/${q(id)}/answer`, { answer }),
  seen: (id: string, note: string) => call<void>("POST", `${B}/installs/${q(id)}/seen`, { note }),
  decide: (id: string, a: WaiverAnswer) =>
    call<{ status: string; until: string; waiting: string[] }>("POST", decisionPath(id), a),
  /** La pagina si chiude mentre si poteva ancora annullare: la decisione presa parte lo stesso. */
  decideOnLeave: (id: string, a: WaiverAnswer) => {
    void fetch(`/api/v1${decisionPath(id)}`, {
      method: "POST",
      credentials: "same-origin",
      keepalive: true,
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify(a),
    }).catch(() => undefined);
  },
  confirmClosure: (kind: Closure["kind"], id: string, accept: boolean, note: string) =>
    call<unknown>("POST", `/devsecops/vuln/closures/${kind}/${q(id)}/decision`, { accept, note }),
  renew: (id: string, reason: string, until: string, compensating: string) =>
    call<unknown>("POST", `/devsecops/vuln/exceptions/${q(id)}/renew`, { reason, until, compensating }),
  revoke: (id: string, comment: string) =>
    call<unknown>("POST", `/devsecops/vuln/exceptions/${q(id)}/revoke`, { comment }),
};
