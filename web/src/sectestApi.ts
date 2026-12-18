// Client dei test di sicurezza pianificati (docs/test-sicurezza.md): richiesta, lista di preparazione, rilievi in blocco,
// verifica in blocco dei requisiti coperti, scadenze secondo la criticità e azioni in blocco sui requisiti.
import { call } from "./api";

const q = encodeURIComponent;
const B = "/security-tests";

export type TestKind = "pentest" | "dast" | "revisione_codice" | "audit";
export const TEST_KINDS: TestKind[] = ["pentest", "dast", "revisione_codice", "audit"];
export type TestOutcome = "superato" | "superato_con_rilievi" | "non_superato";
export const TEST_OUTCOMES: TestOutcome[] = ["superato", "superato_con_rilievi", "non_superato"];
export type TestStage = "requested" | "preparing" | "planned" | "running" | "concluded" | "cancelled";

export type Ref = { id: string; key: string; code?: string; title: string };
export type Person = { id: string; name: string };

export type TestBrief = {
  id: string;
  key: string;
  title: string;
  state: string;
  state_category: string;
  kind: TestKind;
  stage: TestStage;
  external_ref: string | null;
  provider: string;
  applications: Ref[];
  project: Ref | null;
  window_from: string | null;
  window_to: string | null;
  outcome: TestOutcome | null;
  concluded_at: string | null;
  open_findings: number;
  checklist: [number, number];
  checklist_late: number;
};

export type ChecklistItem = {
  ordinal: number;
  item: string;
  responsible_id: string | null;
  responsible: string | null;
  due_on: string | null;
  done: boolean;
  done_by: string | null;
  done_at: string | null;
  note: string;
  late: boolean;
};

export type FindingBrief = {
  id: string;
  reference: string;
  title: string;
  severity: "critical" | "high" | "medium" | "low";
  stage: string;
  open: boolean;
  application: string;
  requirements: string[];
};

export type TestView = TestBrief & {
  versions: Record<string, string>;
  scope: string;
  cost_band: string;
  report_url: string | null;
  owners: Person[];
  testers: Person[];
  checklist_items: ChecklistItem[];
  findings: FindingBrief[];
  counts: Record<string, number>;
  verified_requirements: number;
  can: { edit: boolean; findings: boolean; verify: boolean; configure: boolean };
};

export type CreateTest = {
  kind: TestKind;
  title?: string;
  project?: string;
  applications: string[];
  versions?: Record<string, string>;
  scope?: string;
  cost_band?: string;
  provider?: string;
  external_ref?: string;
  window_from?: string;
  window_to?: string;
};

export type UpdateTest = Partial<{
  title: string;
  kind: TestKind;
  applications: string[];
  versions: Record<string, string>;
  project: string;
  scope: string;
  cost_band: string;
  provider: string;
  external_ref: string;
  window_from: string;
  window_to: string;
  outcome: string;
  report_url: string;
}>;

export type FindingInput = {
  title: string;
  severity: string;
  reference?: string;
  description?: string;
  url?: string;
  application?: string;
  requirements?: string[];
};

export type BulkLine = {
  requirement: string;
  title?: string;
  impact?: string;
  application?: string;
  reason?: string;
  detail?: string;
  finding?: string;
};
export type BulkResult = {
  dry_run: boolean;
  action?: string;
  done: BulkLine[];
  verified: BulkLine[];
  rejected: BulkLine[];
  skipped: BulkLine[];
  counts: Record<string, number>;
  applications: { application: string; verified: number; rejected: number; skipped: number }[];
  message: string;
  by_admin?: boolean;
};
export type BulkVerify = {
  applications?: string[];
  work_packages?: string[];
  methods?: string[];
  exclude?: string[];
  note?: string;
  dry_run?: boolean;
};
export type BulkAction = {
  action: "accept" | "ready";
  filter?: { applications?: string[]; work_packages?: string[]; methods?: string[]; stages?: string[] };
  note?: string;
  exclude?: string[];
  dry_run?: boolean;
};

export type DueItem = {
  application: Ref;
  criticality: string;
  kind: TestKind;
  months: number;
  last_test: { key: string; concluded_at: string; outcome: string } | null;
  due_on: string | null;
  days_left: number | null;
  status: "scaduto" | "in_scadenza" | "mai_fatto" | "in_regola";
  booked: Ref | null;
};

export type CadenceRow = { kind: TestKind; criticality: string; months: number };
export type SectestConfig = {
  checklist_template: Record<string, string[]>;
  due_days_before: number;
  notice_days: number;
  cadence: CadenceRow[];
  kinds: TestKind[];
  criticalities: string[];
};

export const sectestApi = {
  list: (f: { application?: string; kind?: string; stage?: string; project?: string } = {}) => {
    const p = Object.entries(f)
      .filter(([, v]) => v)
      .map(([k, v]) => `${k}=${q(v as string)}`)
      .join("&");
    return call<{ items: TestBrief[] }>("GET", `${B}${p ? `?${p}` : ""}`);
  },
  create: (b: CreateTest) => call<TestView>("POST", B, b),
  get: (ref: string) => call<TestView>("GET", `${B}/${q(ref)}`),
  update: (ref: string, b: UpdateTest) => call<TestView>("PATCH", `${B}/${q(ref)}`, b),
  move: (ref: string, to: string, comment?: string) =>
    call<TestView>("POST", `${B}/${q(ref)}/transitions`, { to, comment }),
  checklistAdd: (ref: string, item: string) =>
    call<{ items: ChecklistItem[] }>("POST", `${B}/${q(ref)}/checklist`, { item }),
  checklistSet: (ref: string, n: number, b: { done?: boolean; note?: string; due_on?: string; responsible?: string }) =>
    call<{ items: ChecklistItem[] }>("PUT", `${B}/${q(ref)}/checklist/${n}`, b),
  checklistRemove: (ref: string, n: number) =>
    call<{ items: ChecklistItem[] }>("DELETE", `${B}/${q(ref)}/checklist/${n}`),
  addFindings: (ref: string, findings: FindingInput[]) =>
    call<{ created: number; findings: FindingBrief[] }>("POST", `${B}/${q(ref)}/findings`, { findings }),
  verify: (ref: string, b: BulkVerify, reason?: string) => call<BulkResult>("POST", `${B}/${q(ref)}/verify`, b, reason),
  due: (within = 60, kind = "") =>
    call<{ items: DueItem[]; within: number }>("GET", `${B}/due?within=${within}${kind ? `&kind=${q(kind)}` : ""}`),
  book: (application: string, kind: TestKind) => call<TestView>("POST", `${B}/book`, { application, kind }),
  config: () => call<SectestConfig>("GET", `${B}/config`),
  saveConfig: (
    b: Partial<{
      checklist_template: Record<string, string[]>;
      due_days_before: number;
      notice_days: number;
      cadence: CadenceRow[];
    }>,
  ) => call<SectestConfig>("PUT", `${B}/config`, b),
  bulk: (ref: string, b: BulkAction, reason?: string) =>
    call<BulkResult>("POST", `/elements/${q(ref)}/requirements/bulk`, b, reason),
};
