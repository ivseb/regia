// Piano documentale dei progetti e modelli di piano (docs/guide/10-documenti.md): client delle API
// /projects/document-plan, /projects/{ref}/document-plan, /deliverables/{id}/complete e /plan-templates.
// La configurazione dice quali documenti servono a un progetto secondo i suoi dati; la scheda del progetto
// mostra quelli richiesti, con stato, autore e approvatori; il fascicolo li raccoglie per la stampa.
import { call } from "./api";

const q = encodeURIComponent;

export type PlanRow = {
  key: string;
  name: string;
  condition: string;
  phase: string;
  author_role: string;
  author_group: string;
  reviewer_role: string;
  approver_role: string;
  approver_group: string;
  template: string;
  source: string;
  archived: boolean;
};

export type PlanSettings = { space_key: string; gate_mode: "block" | "warn" };

export type PlanPackage = {
  format?: string;
  rows: PlanRow[];
  settings?: PlanSettings;
  can_edit?: boolean;
  /** La versione in vigore (0 finché il piano non è stato salvato da qui). */
  version?: number;
  /** Salvando: la versione da cui si è partiti con «Torna a questa» (finisce nell'audit). */
  restored_from?: number;
};

/** «Cosa cambia se salvi»: il codice e i parametri li trasforma in frase la pagina. */
export type PlanChange = {
  code: "row_added" | "row_removed" | "row_changed" | "order_changed" | "settings_changed";
  params?: Record<string, unknown>;
};
export type PlanPreview = { changes: PlanChange[]; existing: number; version: number };
export type PlanVersion = {
  version: number;
  current: boolean;
  by: string | null;
  at: string | null;
  restored_from: number | null;
  rows: PlanRow[];
  settings: PlanSettings;
};

export type DocStatus = "pending" | "delivered" | "accepted" | "cancelled";

export type PlanItem = {
  id: string;
  key: string;
  name: string;
  row_key: string;
  status: DocStatus;
  state: string;
  required: boolean;
  approved: boolean;
  no_longer_required: boolean;
  phase: string;
  phase_id: string;
  page_key: string;
  page_title: string;
  page_state: string;
  page_version: number;
  approved_version: number | null;
  author: string;
  approvers: string[];
  has_approver: boolean;
  source: string;
  decision_note: string;
  can_complete: boolean;
  /** Chi pianifica può sollecitare l'autore; reminded: già sollecitato nelle ultime 24 ore. */
  can_remind: boolean;
  reminded: boolean;
  /** Chi pianifica cambia l'autore finché il documento non è approvato. */
  can_change_author: boolean;
};

export type VariantNotice = { wanted: string; phase: string; reason: "finished" | "no_phase"; at?: string };

export type PlanView = {
  items: PlanItem[];
  required: number;
  missing: number;
  has_rows: boolean;
  no_space: boolean;
  gate_mode: "block" | "warn";
  variant_notice: VariantNotice | null;
  can_recalc: boolean;
  phases: { id: string; name: string; required: number; missing: number; gate: boolean }[];
};

export type PlanDoc = PlanItem & {
  version: number;
  text: string;
  sha256: string;
  approved_by: string[];
  approved_at: string | null;
  restricted: boolean;
  project?: { key: string; title: string };
};

export type Dossier = {
  project: { key: string; title: string };
  at: string;
  documents: PlanDoc[];
  required: number;
  missing: number;
};

/** when: la fase serve solo ai progetti che soddisfano la condizione; vuota o assente = sempre. */
export type PlanTemplatePhase = { name: string; gate: boolean; build: boolean; when?: string };
export type PlanTemplate = {
  key: string;
  name: string;
  description: string;
  phases: PlanTemplatePhase[];
  system: boolean;
  archived: boolean;
};

export const pianodocApi = {
  config: () => call<PlanPackage>("GET", "/projects/document-plan"),
  save: (p: PlanPackage) => call<PlanPackage>("PUT", "/projects/document-plan", p),
  preview: (p: PlanPackage) => call<PlanPreview>("POST", "/projects/document-plan/preview", p),
  history: () => call<{ items: PlanVersion[] }>("GET", "/projects/document-plan/history"),
  forProject: (ref: string) => call<PlanView>("GET", `/projects/${q(ref)}/document-plan`),
  recalc: (ref: string) => call<PlanView>("POST", `/projects/${q(ref)}/document-plan/recalc`),
  complete: (deliverableId: string) => call<PlanView>("POST", `/deliverables/${q(deliverableId)}/complete`),
  changeAuthor: (deliverableId: string, who: { member_id: string } | { group_id: string }) =>
    call<PlanView>("PUT", `/deliverables/${q(deliverableId)}/author`, who),
  remind: (deliverableId: string) =>
    call<{ view: PlanView; already: boolean; sent: number }>("POST", `/deliverables/${q(deliverableId)}/remind`),
  dossier: (ref: string) => call<Dossier>("GET", `/projects/${q(ref)}/document-plan/dossier`),
  print: (pageKey: string) => call<PlanDoc>("GET", `/projects/document-plan/pages/${q(pageKey)}/print`),
  templates: () => call<{ items: PlanTemplate[] }>("GET", "/plan-templates"),
  saveTemplate: (t: PlanTemplate) => call<PlanTemplate>("PUT", `/plan-templates/${q(t.key)}`, t),
};
