// I servizi che non sono nostri e che usiamo (internal/modules/externals).
import { call, q, queryString } from "../http";

export type ExternalState = "new" | "fix" | "ok" | "retired" | "ours";
export type Way = "" | "saas" | "call" | "page";
export type DataLevel = "" | "none" | "usage" | "personal" | "sensitive";
export type Region = "" | "eu" | "outside";
export type AgreementKind = "" | "contract" | "terms" | "none";
export type GapCode = "back" | "owner" | "data" | "deal" | "region" | "outside" | "expired" | "expiring" | "unused";
export type Note = { by: string; at: string | null; text: string };
export type Ask = {
  to: string;
  to_you: boolean;
  by: string;
  at: string | null;
  message: string;
  /** Da quando non manca più niente. */
  settled_at: string | null;
};
export type Use = {
  id: string;
  key: string;
  title: string;
  criticality: string;
  area_id: string;
  area: string;
  lead: string;
  yours: boolean;
  declared: boolean;
  found: boolean;
  /** Dove l'ha trovato una pipeline; vuoto per ciò che si vede nella build. */
  environments: string[];
  last_found: string | null;
  gone_at: string | null;
};
export type Agreement = {
  kind: AgreementKind;
  ref: string;
  until: string;
  provider_id: string;
  provider: string;
  contracts: number;
  from_registry: boolean;
};
export type External = {
  id: string;
  name: string;
  provider: string;
  way: Way;
  purpose: string;
  people: string;
  data_level: DataLevel;
  data: string;
  region: Region;
  owner_id: string;
  owner: string;
  agreement: Agreement;
  addresses: string[];
  state: ExternalState;
  gaps: { code: GapCode; accepted: boolean }[];
  uses: Use[];
  hidden: boolean;
  loose: string[];
  found: boolean;
  still_found: boolean;
  first_found: string | null;
  last_found: string | null;
  gone_at: string | null;
  status: Note | null;
  accepted: Note | null;
  ask: Ask | null;
  edits: boolean;
  yours: boolean;
};
export type Externals = {
  at: string;
  items: External[];
  areas: { id: string; name: string }[];
  manages: boolean;
  adds: boolean;
  registry: boolean;
};
export type ExternalInput = {
  name: string;
  provider: string;
  way: Way;
  purpose: string;
  people: string;
  data_level: DataLevel;
  data: string;
  region: Region;
  owner_id: string;
  agreement: AgreementKind;
  agreement_ref: string;
  agreement_until: string;
  addresses: string[];
  provider_id?: string;
  applications?: string[];
};
export type StepInput = {
  step: "retire" | "restore" | "ours" | "merge" | "accept" | "ask";
  note?: string;
  into?: string;
  to?: string;
};

const base = "/external-services";
export const externalsApi = {
  list: (application?: string) => call<Externals>("GET", `${base}${queryString({ application })}`),
  create: (body: ExternalInput) => call<External>("POST", base, body),
  update: (id: string, body: ExternalInput) => call<External>("PATCH", `${base}/${q(id)}`, body),
  step: (id: string, body: StepInput) => call<External>("POST", `${base}/${q(id)}/steps`, body),
  use: (id: string, application: string, uses: boolean) =>
    call<External>(uses ? "PUT" : "DELETE", `${base}/${q(id)}/uses/${q(application)}`),
};
