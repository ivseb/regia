import { type VersionChanges } from "./elementPanelApi";

// Configurazione dei processi (sdlc.md): definizione versionata di fasi, passaggi, gate e regole.
export type Phase = {
  name: string;
  category: string;
  color?: string;
  description?: string;
  off_path?: boolean;
  meaning?: string;
  labels?: Record<string, string>;
  /** Giorni lavorativi di permanenza al massimo, e ruoli da avvisare quando si supera. */
  max_days?: number;
  late_roles?: string[];
};
export type ProcessTransition = {
  from: string[];
  to: string;
  label?: string;
  roles?: string[];
  system?: boolean;
  when?: string;
  gates?: string[];
  approval?: string;
  comment_required?: boolean;
};
export type Gate = {
  key: string;
  name: string;
  condition?: string;
  check?: string;
  message?: string;
  /** Se manca chiede conferma e lascia passare. */
  warn?: boolean;
  /** Chi se ne occupa: ruoli sull'elemento, per chi legge e per chi sollecita. */
  roles?: string[];
};
export type RuleAction = {
  kind: string;
  role?: string;
  group?: string;
  member?: string;
  replace?: boolean;
  ref?: string;
  when?: string;
  params?: Record<string, string>;
};
export type Rule = { key: string; name: string; on: string; when?: string; actions: RuleAction[] };
export type Definition = {
  phases: Phase[];
  initial: string;
  transitions: ProcessTransition[];
  gates?: Gate[];
  rules?: Rule[];
};
export type Problem = { level: "error" | "warning"; path: string; message: string };
export type VersionInfo = {
  id: string;
  number: number;
  status: "draft" | "scheduled" | "published" | "superseded";
  notes: string;
  created_at: string;
  created_by: string | null;
  published_at: string | null;
  published_by: string | null;
  elements: number;
  /** Entrata in vigore, fine facoltativa, deprecazione e stato derivato (src/pages/processes/versions.tsx). */
  effective_from: string | null;
  effective_to: string | null;
  deprecated_at: string | null;
  lifecycle: "draft" | "scheduled" | "in_force" | "deprecated" | "concluded" | "withdrawn";
};
export type TransitionRule = { default?: string; phases?: Record<string, string> };
export type TransitionGroup = {
  from_version: number;
  phase: string;
  count: number;
  mode: string;
  target_phase?: string;
  missing?: boolean;
};
export type PublishPreview = {
  version: number;
  immediate: boolean;
  effective_from: string;
  effective_to?: string;
  in_force: number;
  withdrawn: number;
  plan: {
    to_version: number;
    rule: TransitionRule;
    groups: TransitionGroup[];
    total: number;
    auto: number;
    stay: number;
    manual: number;
  };
  problems: Problem[];
  /** Fasi di cui la bozza cambia i passaggi in uscita: la regola predefinita le fa passare alla versione nuova. */
  exits_changed?: string[];
};
/** Richieste ferme in una fase di cui la bozza cambia le uscite: alla pubblicazione passano alla versione nuova. */
export type PhaseMove = { phase: string; count: number };
export type PublishOptions = {
  notes?: string;
  effective_from?: string;
  effective_to?: string;
  transition?: TransitionRule | null;
};
export type Guide = {
  id: string;
  phase: string | null;
  kind: "document" | "link" | "knowledge";
  title: string;
  target: string;
  position: number;
};
export type GuideInput = { phase: string | null; kind: Guide["kind"]; title: string; target: string };
export type ProcessInfo = {
  id: string;
  key: string;
  name: string;
  description: string;
  type: string;
  type_name: string;
  priority: number;
  applies_when: string;
  archived: boolean;
  updated_at: string;
  versions: VersionInfo[];
  /** La persona può modificare e pubblicare questo processo (responsabile del processo o dell'area). */
  can_edit?: boolean;
  current?: Definition;
  draft?: Definition;
  /** Dati, blocchi e legami che entrano in vigore con la bozza. */
  /** Le fasi del percorso in vigore, in ordine (solo nell'elenco). */
  phases?: string[];
  draft_changes?: VersionChanges;
  draft_problems?: Problem[];
  warnings?: string[];
};
export type MigrationGroup = { from_version: number; phase: string; count: number; target_phase: string; ok: boolean };
export type MigrationPlan = { to_version: number; groups: MigrationGroup[]; total: number; blocked: number };
export type ConditionCheck = {
  ok: boolean;
  error?: string;
  keys: string[];
  result?: boolean;
  facts?: Record<string, unknown[]>;
};

/** Che cosa fa una modifica dei campi oltre a scriverli (engine/edit_effects.go). */
export interface ChangeEffects {
  process_from?: string;
  process_to?: string;
  phase_from?: string;
  phase_to?: string;
  reviews?: string[];
  documents?: string[];
  phases?: string[];
}
