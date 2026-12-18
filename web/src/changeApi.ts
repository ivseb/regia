// Client del change di esercizio (docs/change.md): scheda del change come elemento con processo, verifiche dopo il
// rilascio, elenco di partenza delle verifiche.
import { call } from "./api";

export type ChangeOutcome = "da_fare" | "ok" | "ko" | "non_applicabile";

export type ChangeAuthorization = { via: string; via_text: string; by?: string; at: string | null; ref?: string };
export type ChangeDecisionStep = {
  approver: string;
  decision: string;
  decided_by?: string;
  decided_at?: string;
  comment?: string;
  conditions?: string;
  meeting_at?: string;
};
export type ChangeDecision = {
  stage: string;
  status: string;
  requested_by?: string;
  requested_at: string;
  closed_at?: string;
  steps: ChangeDecisionStep[];
};
export type ChangeMeeting = { body: string; at: string; outcome?: string; note?: string; conditions?: string };
export type ChangeCondition = {
  text: string;
  owner?: string;
  due?: string | null;
  status: "open" | "met";
  met_at?: string;
};
export type ChangeCheck = { item: string; outcome: ChangeOutcome; note?: string; by?: string; at?: string };

export type ChangeVerification = {
  id: string;
  ordinal: number;
  item: string;
  outcome: ChangeOutcome;
  note: string;
  by: string | null;
  at: string | null;
};
export type ChangeVerifications = {
  change: string;
  state: string;
  items: ChangeVerification[];
  open: number;
  failed: number;
  delivered: boolean;
  can_edit: boolean;
};
export type ChangeRelease = {
  service: string;
  version: string;
  environment: string;
  production: boolean;
  status: string;
  at: string;
};

export type ScopeTarget = {
  digest?: string;
  application: string;
  title?: string;
  service?: string;
  version?: string;
  environment?: string;
  origin?: "release" | "deploy" | "plan";
};
export type ChangeScope = {
  revision: number;
  stamp: string;
  review?: "apps" | "fields" | "plan" | "version";
  may_confirm: boolean;
  may_reset: boolean;
  targets: ScopeTarget[];
  history: {
    revision: number;
    submitted_at: string;
    granted_at?: string;
    by?: string;
    reason?: string;
    legacy: boolean;
    targets: ScopeTarget[];
    admin?: boolean;
  }[];
};
export type ChangeView = {
  scope?: ChangeScope;
  id: string;
  number: string;
  aliases: string[];
  key: string;
  title: string;
  state: string;
  class?: string;
  impact?: string;
  exposure?: string;
  risk?: string;
  model?: string;
  window_start?: string;
  window_end?: string;
  rollback?: string;
  observation_days?: number;
  outcome?: string;
  change_manager?: string;
  application_owner?: string;
  operations_owner?: string;
  authorization?: ChangeAuthorization;
  decisions: ChangeDecision[];
  meetings: ChangeMeeting[];
  conditions: ChangeCondition[];
  verifications: ChangeCheck[];
  rolled_back: boolean;
  handover?: { by?: string; at: string };
  request?: { key: string; title: string; state: string };
  releases: ChangeRelease[];
  checks: ChangeVerifications;
  in_production: boolean;
  observation_until?: string;
  /** Chi guarda pianifica i rilasci (release manager): «Pianifica il rilascio» con il change già scritto. */
  can_plan_release?: boolean;
  /** Chi guarda può scrivere finestra e strategia di rollback; plan_blocked dice perché no (phase | role); plan_who: a chi spetta. */
  can_edit_plan?: boolean;
  plan_blocked?: "phase" | "role";
  plan_who?: string[];
  /** Il numero non è la chiave di Regia: scritto a mano o di un altro sistema. */
  external_number?: boolean;
  /** Le applicazioni toccate dal change, da proporre nel rilascio. */
  applications?: { key: string; code: string; title: string }[];
  /** Chi guarda può aggiungere e togliere le applicazioni (finché il change non è chiuso) e collegare la richiesta. */
  can_edit_links?: boolean;
  can_link_request?: boolean;
};

export type ChangeClass = "Standard" | "Normale" | "Emergenza";
export type NewChange = {
  title: string;
  class: ChangeClass;
  applications: string[];
  window_start?: string;
  window_end?: string;
};

export type VerificationInput = {
  id?: string;
  item?: string;
  outcome?: ChangeOutcome;
  note?: string;
  remove?: boolean;
};

const q = encodeURIComponent;

export const changeApi = {
  review: (ref: string, body: { revision: number; stamp: string; reason: string; confirm: boolean }) =>
    call<ChangeView>("POST", `/changes/${q(ref)}/review`, body),
  view: (ref: string) => call<ChangeView>("GET", `/changes/${q(ref)}`),
  savePlan: (ref: string, plan: { window_start?: string; window_end?: string; rollback?: string }) =>
    call<ChangeView>("PUT", `/changes/${q(ref)}/plan`, plan),
  saveVerifications: (ref: string, items: VerificationInput[]) =>
    call<ChangeVerifications>("PUT", `/changes/${q(ref)}/verifications`, { items }),
  create: (b: NewChange) => call<ChangeView>("POST", "/changes", b),
  saveApplications: (ref: string, b: { add?: string[]; remove?: string[] }) =>
    call<ChangeView>("PUT", `/changes/${q(ref)}/applications`, b),
  settings: () => call<{ verification_template: string[] }>("GET", "/changes/settings"),
  saveSettings: (verification_template: string[]) =>
    call<{ verification_template: string[] }>("PUT", "/changes/settings", { verification_template }),
};
