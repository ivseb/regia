// API del percorso di una richiesta o di un impatto (internal/api/demand/request_path.go):
// dove siamo, chi è coinvolto, il lavoro che ne nasce, cosa succede dopo e cosa tocca a chi guarda.
// Una sola richiesta: il server compone tutto dai dati configurati, il client sceglie i testi dai codici.
import { call, q } from "./";

export type PcPhase = {
  name: string;
  labels?: Record<string, string>;
  category: string;
  off_path?: boolean;
  status: "done" | "current" | "next";
};
export type PcReview = {
  key: string;
  title: string;
  type: string;
  team: string;
  stage: string;
  mandatory: boolean;
  open: boolean;
  impact?: string;
  mine?: boolean;
};
export type PcApproval = {
  stage: string;
  status: string;
  waiting: string[];
  steps_done: number;
  steps_all: number;
  can_decide: boolean;
};
export type PcImpact = {
  key: string;
  title: string;
  application: string;
  team: string;
  state: string;
  state_category: string;
  current?: boolean;
};
export type PcWaiting = { kind: "reviews" | "approval"; count?: number; who?: string };
export type PcNext = {
  to: string;
  label: string;
  forward: boolean;
  roles?: string[];
  mine: boolean;
  blocked: string[];
  waiting: PcWaiting[];
};
export type PcTrigger = {
  phase: string;
  rule: string;
  kind: string;
  ref: string;
  name: string;
  role: string;
  when: string;
  when_met: boolean | null;
  action_when: string;
};
export type PcTodo = {
  kind: string;
  mine: boolean;
  key?: string;
  detail?: string;
  who?: string;
  tab?: string;
  count?: number;
  link?: string;
  /** I controlli non superati che fermano il passaggio, per nome. */
  missing?: string[];
  /** Il ruolo da assegnare sulla richiesta. */
  role?: string;
};
export type PcEpic = {
  key: string;
  title: string;
  state: string;
  team: string | null;
  application: string | null;
  progress: { done: number; total: number; percent: number };
};
export type PcProgress = { done: number; total: number; percent: number; epics: number; open_epics: number };

export type PcGuide = {
  id: string;
  phase: string | null;
  kind: "document" | "link" | "knowledge";
  title: string;
  target: string;
  position: number;
};
export type PcVersionNotice = {
  kind: "deprecated";
  process_key: string;
  process_name: string;
  version: number;
  current_version: number;
  since: string;
  ends_at?: string;
  phase_exists: boolean;
  can_migrate: boolean;
  /** Nomi di chi è responsabile del processo (gruppi o persone); vuoto = l'amministratore. */
  owners?: string[];
};

export type PcResumeOffer = {
  process_key: string;
  process_name: string;
  phase: string;
  to: string;
  label: string;
  roles: string[];
  ready: boolean;
  can_enable: boolean;
  /** Nomi di chi è responsabile del processo; vuoto = l'amministratore. */
  owners?: string[];
};

/** «Correggi la fase»: la richiesta torna in una fase già attraversata (vedi goBackApi.ts). */
export type PcPhaseCorrection = {
  phase: string;
  /** La fase attuale è finale o fuori percorso; falso = si torna indietro da una fase in corso. */
  closed: boolean;
  targets: string[];
  open_approvals: number;
  requester: string;
  effects: string[];
};

export type DependencyPath = {
  key: string;
  type: "business_request" | "impact";
  title: string;
  request_key: string;
  request_title?: string;
  current: string;
  closed: boolean;
  phases: PcPhase[];
  process?: string;
  reviews: PcReview[];
  approvals: PcApproval[];
  impacts: PcImpact[];
  delivery: { epics: PcEpic[]; progress?: PcProgress } | null;
  next: PcNext[];
  triggers: PcTrigger[];
  /** Nomi leggibili dei dati citati dalle condizioni delle regole (chiave → nome). */
  fact_names?: Record<string, string>;
  /** Nomi leggibili dei valori che sono codici, per gli stessi dati (chiave → codice → nome). */
  value_names?: Record<string, Record<string, string>>;
  todo: PcTodo[];
  guides: PcGuide[];
  version_notice: PcVersionNotice | null;
  resume_offer: PcResumeOffer | null;
  phase_correction: PcPhaseCorrection | null;
};

export const pathApi = {
  get: (ref: string) => call<DependencyPath>("GET", `/elements/${q(ref)}/path`),
  correctPhase: (ref: string, to: string, reason: string) =>
    call<{ key: string; state: string }>("POST", `/elements/${q(ref)}/correct-phase`, { to, reason }),
  enableResume: (ref: string) => call<{ version: number; moved: number }>("POST", `/elements/${q(ref)}/resume/enable`),
};
