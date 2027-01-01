// Ambiente di prova e promuovi: vedi internal/api/sandbox/sandbox.go.
import { call, type Definition } from "./";

export type TestRole = "none" | "main" | "sandbox";
export type TestState = {
  role: TestRole;
  linked?: { tenant_id: string; slug: string; name: string };
  with_sample: boolean;
  created_at?: string;
  refreshed_at?: string;
  can_manage: boolean;
};

export type TestKind = "field" | "type" | "process" | "gate" | "body" | "catalog";
/** sub_name: il nome leggibile della voce (blocchi per fase dei dati: «Stima massima»). */
export type TestChange = {
  attr: string;
  sub?: string;
  sub_name?: string;
  detail?: string;
  before: unknown;
  after: unknown;
};
export type TestItem = {
  kind: TestKind;
  key: string;
  name: string;
  change: "added" | "modified" | "removed";
  conflict: boolean;
  changes: TestChange[];
  before_def?: Definition;
  after_def?: Definition;
};
export type TestDiff = { main_name: string; sandbox_name: string; items: TestItem[] };
export type TestHistoryRow = {
  id: string;
  promoted_at: string;
  promoted_by: string;
  items: { kind: TestKind; key: string; name: string; change: string }[];
  summary: Record<string, number>;
};

export const PROVA_KINDS: TestKind[] = ["field", "type", "process", "gate", "body", "catalog"];

export const sandboxApi = {
  state: () => call<TestState>("GET", "/sandbox"),
  create: (sample: boolean) => call<{ tenant_id: string; slug: string }>("POST", "/sandbox", { sample }),
  recreate: () => call<{ objects: number }>("POST", "/sandbox/recreate"),
  diff: () => call<TestDiff>("GET", "/sandbox/diff"),
  promote: (items: { kind: TestKind; key: string }[]) =>
    call<{ promoted: TestItem[] }>("POST", "/sandbox/promote", { items }),
  history: () => call<{ items: TestHistoryRow[] }>("GET", "/sandbox/promotions"),
};
