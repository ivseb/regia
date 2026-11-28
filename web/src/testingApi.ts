// Client della gestione dei test (docs/sviluppo/test-management.md): piano dei test con casi,
// passi versionati, cartelle e copertura di story, epic, bug e requisiti.
import { call } from "./api";

const q = encodeURIComponent;
const B = "/testing";

export type Can = { write: boolean; execute: boolean; admin: boolean };
export type Ref = { id: string; key: string; title: string };
export type Step = { action: string; expected: string; data: string };
export type Outcome = "passed" | "failed" | "blocked" | "not_completed" | "no_run" | "na";

export type TestSpace = { id: string; key: string; name: string; cases: number; write: boolean };
export type Folder = { id: string; parent_id: string | null; name: string; position: number; cases: number };

export type CaseBrief = {
  id: string;
  key: string;
  title: string;
  state: string;
  state_category: string;
  kind: "manual" | "automated";
  folder_id: string | null;
  steps: number;
  application: Ref | null;
  covers: number;
  last_outcome: Outcome | null;
  last_run_at: string | null;
};

export type Cover = { id: string; key: string; title: string; type: string; type_name: string; state: string; state_category: string };

export type CaseView = CaseBrief & {
  space_key: string;
  folder: Folder | null;
  folder_path: string;
  automation_key: string;
  preconditions: string;
  step_list: Step[];
  steps_version: number;
  imported: boolean;
  verifies: Cover[];
  can: { edit: boolean };
};

export type CaseVersion = { version: number; preconditions: string; steps: Step[]; created_by: string; created_at: string };

export type Plan = { space: TestSpace; folders: Folder[]; items: CaseBrief[]; total: number; can: Can };
export type PlanFilter = { space: string; folder?: string; deep?: boolean; q?: string; kind?: string; state?: string; limit?: number; offset?: number };

export type CaseInput = {
  space: string;
  folder_id?: string;
  title: string;
  description?: string;
  kind?: "manual" | "automated";
  application?: string;
  automation_key?: string;
  preconditions?: string;
  steps?: Step[];
  verifies?: string[];
};

export type CaseUpdate = {
  folder_id?: string;
  kind?: "manual" | "automated";
  application?: string;
  automation_key?: string;
  preconditions?: string;
  steps?: Step[];
  steps_version?: number;
};

export type CoveredCase = CaseBrief & { via: Cover | null };
export type Coverage = { element: Cover; cases: CoveredCase[]; summary: { cases: number; passed: number; failed: number; not_run: number }; can: Can };

const qs = (f: Record<string, string | number | boolean | undefined>) => {
  const p = Object.entries(f).filter(([, v]) => v !== undefined && v !== "" && v !== false);
  return p.length ? `?${p.map(([k, v]) => `${k}=${q(String(v))}`).join("&")}` : "";
};

export const testingApi = {
  setup: () => call<{ ready: true }>("POST", `${B}/setup`),
  spaces: () => call<{ items: TestSpace[] }>("GET", `${B}/spaces`),
  plan: (f: PlanFilter) => call<Plan>("GET", `${B}/plan${qs(f)}`),
  createFolder: (space: string, name: string, parent_id?: string | null) => call<Folder>("POST", `${B}/folders`, { space, name, parent_id: parent_id ?? null }),
  updateFolder: (id: string, patch: { name?: string; parent_id?: string; position?: number }) => call<Folder>("PUT", `${B}/folders/${q(id)}`, patch),
  deleteFolder: (id: string) => call<void>("DELETE", `${B}/folders/${q(id)}`),
  createCase: (c: CaseInput) => call<CaseView>("POST", `${B}/cases`, c),
  getCase: (ref: string) => call<CaseView>("GET", `${B}/cases/${q(ref)}`),
  updateCase: (ref: string, u: CaseUpdate) => call<CaseView>("PUT", `${B}/cases/${q(ref)}`, u),
  versions: (ref: string) => call<{ items: CaseVersion[] }>("GET", `${B}/cases/${q(ref)}/versions`),
  link: (ref: string, target: string) => call<Cover>("POST", `${B}/cases/${q(ref)}/verifies`, { target }),
  unlink: (ref: string, target: string) => call<void>("DELETE", `${B}/cases/${q(ref)}/verifies?target=${q(target)}`),
  coverage: (ref: string) => call<Coverage>("GET", `${B}/coverage/${q(ref)}`),
};

/** Albero delle cartelle: figli per genitore (null = radice), nell'ordine dato dal server. */
export function folderChildren(folders: Folder[]): Map<string | null, Folder[]> {
  const m = new Map<string | null, Folder[]>();
  for (const f of folders) {
    const k = f.parent_id ?? null;
    (m.get(k) ?? m.set(k, []).get(k)!).push(f);
  }
  return m;
}

/** Casi nella cartella e nelle sue sottocartelle. */
export function folderTotal(id: string, children: Map<string | null, Folder[]>, byId: Map<string, Folder>): number {
  let n = byId.get(id)?.cases ?? 0;
  for (const c of children.get(id) ?? []) n += folderTotal(c.id, children, byId);
  return n;
}

/** Percorso «A / B» di una cartella. */
export function folderPathOf(id: string | null, byId: Map<string, Folder>): string {
  const parts: string[] = [];
  let cur = id ? byId.get(id) : undefined;
  for (let i = 0; cur && i < 50; i++) {
    parts.unshift(cur.name);
    cur = cur.parent_id ? byId.get(cur.parent_id) : undefined;
  }
  return parts.join(" / ");
}

/** Passi da salvare: senza le righe del tutto vuote. */
export function cleanSteps(steps: Step[]): Step[] {
  return steps.map((s) => ({ action: s.action.trim(), expected: s.expected.trim(), data: s.data.trim() })).filter((s) => s.action || s.expected || s.data);
}
