// Prove del rilascio, deroghe e installazioni a confronto con la versione scelta.
import { call, queryString } from "../http";

const url = "/devsecops/artifact-evidence";
export const categories = ["test", "quality", "security", "sbom", "deployment"] as const;
export const phases = ["design", "validation", "delivery"] as const;
export type Phase = (typeof phases)[number];
export type Category = (typeof categories)[number];
export type EvidenceKey = { service: string; version: string; digest: string; commit: string };
type Exception = {
  id: string;
  owner: string;
  valid_until: string;
  reason: string;
  decided_by: string;
  decided_at: string;
  active: boolean;
};
export type Outcome = "failed" | "passed" | "warning";
export type EvidenceItem = {
  id: string;
  kind: Category | "api";
  source: string;
  reference: string;
  outcome: Outcome | "received";
  state: "valid" | "different" | "waived" | "review" | "blocked" | "superseded";
  digest: string;
  commit: string;
  phase: Phase | "";
  rule_version: string;
  spec_hash: string;
  author: string;
  observed_at: string;
  details: ("path" | "format" | "paths" | "responses" | "operation" | "summary")[];
  exceptions?: Exception[];
};
type View = {
  key: EvidenceKey;
  items: EvidenceItem[];
  missing: (Category | Phase)[];
  summary: { valid: number; missing: number; review: number; blocked: number };
  can_add: boolean;
  can_evaluate: boolean;
  can_waive: boolean;
  truncated: boolean;
};
type Exposure = {
  environment: string;
  version: string;
  digest: string;
  reports: number;
  fresh: number;
  cves: string[];
  total: number;
};

type EvidenceInput = EvidenceKey & { reference: string } & (
    | { kind: "api"; phase: Phase; rule_version: string; specification: unknown }
    | {
        kind: Category;
        source: string;
        source_version: string;
        source_commit: string;
        source_digest: string;
        outcome: Outcome;
        observed_at: string;
      }
  );

type Waiver = { proof: string; owner: string; reason: string; until: string };

export const artifactEvidenceApi = {
  view: (identity: EvidenceKey) => call<View>("GET", url + queryString(identity)),
  add: (input: EvidenceInput) => call<{ id: string }>("POST", url, input),
  waive: (waiver: Waiver) => call<{ id: string }>("POST", url + "/exceptions", waiver),
  exposure: (service: string) =>
    call<{ items: Exposure[] }>("GET", "/devsecops/env-matrix/exposure" + queryString({ service })),
};
