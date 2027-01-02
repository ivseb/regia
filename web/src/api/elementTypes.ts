import { type Impact, type Application } from "./architectureTypes";
import { type FieldView } from "./fieldsApi";
import { type Confidentiality } from "./confidentialityApi";

export type Element = {
  id: string;
  key: string;
  type: string;
  type_name: string;
  title: string;
  body_text: string;
  state: string;
  state_category: string;
  fields: Record<string, unknown>;
  version: number;
  created_at: string;
  updated_at: string;
  // Colonne della vista tabella.
  space_key?: string;
  number?: number | null;
  assignee_id?: string | null;
  reporter_id?: string | null;
  parent_id?: string | null;
  resolved_at?: string | null;
  start_at?: string | null;
  due_at?: string | null;
  /** Colonne della domanda (solo per le richieste, se la lista le ha chieste: «demand=1»). */
  demand?: DemandColumn;
  /** Etichette (tag) dell'elemento, nelle liste. */
  tags?: Tag[];
  /** Richiesta riservata, o figlia di una riservata: negli elenchi mostra «Riservata». */
  confidential?: boolean;
};

/** Etichetta (tag) di un elemento. */
export type Tag = { id: string; name: string; color?: string };

/** Dati della domanda mostrati come colonne nella lista delle richieste. */
export type DemandColumn = {
  unit: string | null;
  sponsor: string | null;
  estimate_low_cents: number | null;
  estimate_high_cents: number | null;
  regulatory_deadline: string | null;
  is_mandatory: boolean;
  score: number | null;
  days_in_state: number;
};

/** meaning: che cos'è la fase per il programma (bozza, approvata…), già risolto dal server. */
export type State = {
  id: string;
  name: string;
  category: string;
  color?: string;
  off_path?: boolean;
  meaning?: string;
  labels?: Record<string, string>;
};
export type ProcessRef = { id: string; key: string; name: string; version_id: string; version: number };
export type TypeInfo = { key: string; name: string; states: State[]; process?: ProcessRef };

export type Stakeholder = {
  role: string;
  role_name: string;
  member_id: string | null;
  group_id: string | null;
  name: string;
};
/** Una voce che blocca un cancello, con chi deve agire (engine/gate_approvers.go): «VAL-8 Security review: la compila…». */
export type GateItem = { key?: string; title: string; who?: string; link?: string };
export type GateResult = { key: string; name: string; passed: boolean; message?: string; items?: GateItem[] };
export type TransitionView = {
  to: string;
  label: string;
  comment_required: boolean;
  gates: GateResult[];
  blocked: string[];
  forward?: boolean;
  /** Passaggio riservato a un ruolo che non hai (engine/reserved.go): lo forzi da amministratore, con motivazione. */
  override?: boolean;
  /** A chi spetta il passaggio riservato: i ruoli con chi li ricopre. */
  roles?: string;
  /** Bloccato, ma chi guarda amministra e scavalca i controlli d'ufficio con la motivazione (engine/by_admin.go). */
  can_override?: boolean;
};

export type DemandView = {
  requesting_unit_id: string | null;
  requesting_unit: string | null;
  driver: string | null;
  is_mandatory: boolean;
  regulatory_deadline: string | null;
  desired_date: string | null;
  estimate_low_cents: number | null;
  estimate_high_cents: number | null;
  estimate_effort_days: number | null;
  /** I soldi approvati: il budget se c'è, altrimenti l'importo firmato con l'approvazione. */
  approved_cents?: number | null;
  currency: string;
  /** Periodo di budget di competenza. */
  budget_period_id?: string | null;
  budget_period?: string | null;
  /** Stima di massima nel tempo, per trimestre («2027-Q1»); period_from_plan: la calcola il piano degli impatti. */
  period_from?: string | null;
  period_to?: string | null;
  period_from_plan?: boolean;
  /** È già stato inviato almeno uno status report. */
  reported?: boolean;
};

export type Step = {
  eligible?: string[] | null;
  id: string;
  ordinal: number;
  approver: string;
  decision: string;
  comment: string | null;
  conditions: string | null;
  decided_by: string | null;
  decided_at: string | null;
  can_decide: boolean;
  // Per un organo vale la sua impostazione «si può decidere in linea»; negli altri casi è vero.
  inline_decision: boolean;
  // Riassegnazione di un passo fermo (reassignApi.ts): chi guarda amministra l'iter e il passo è aperto.
  can_reassign?: boolean;
  /** Il passo chiede un ruolo e chi lo amministra può ricalcolare chi firma dopo una riorganizzazione. */
  can_recompute?: boolean;
  reassigned_from?: string | null;
  reassigned_by?: string | null;
  reassigned_at?: string | null;
  reassign_reason?: string | null;
  /** Nome di chi sostituisci, se puoi decidere il passo solo come sostituto. */
  on_behalf_of?: string | null;
  /**
   * Saresti tra chi decide il passo ma non puoi (separazione dei passi, engine/approval/approval.go): hai
   * chiesto l'approvazione («requested»), hai aperto la richiesta («opened») o ne hai deciso un altro passo («decided»).
   */
  not_you?: "requested" | "opened" | "decided" | "contributor";
  /** Puoi decidere il passo solo d'ufficio, da amministratore dell'organizzazione: resta nell'audit. */
  by_admin?: boolean;
  /** «all» (devono firmare tutti), «any» (ne basta uno) o assente (richiesta aperta prima della scelta). */
  mode?: "all" | "any";
  /** Passo «tutti» su un ruolo: chi ha già firmato, quante firme mancano, se hai già firmato tu. */
  everyone?: boolean;
  signed?: string[];
  missing?: number;
  you_signed?: boolean;
  /** Il passo è salito da questo livello perché lì nessuno poteva firmare (engine/approval/signer_climb.go). */
  climbed_from?: "element" | "unit" | "unit_sub";
  climbed_from_unit?: string | null;
};
export type ApprovalRequest = {
  id: string;
  stage: string;
  status: string;
  amount_cents: number | null;
  requested_at: string;
  steps: Step[];
};

export type ElementDetail = {
  element: Element;
  stakeholders: Stakeholder[];
  /** I ruoli che chi guarda ha su questo elemento, anche tramite un gruppo o un'unità. */
  my_roles: string[];
  transitions: TransitionView[];
  /** Passaggi riservati a un ruolo che non hai: con «override» li forzi, gli altri dicono a chi spettano. */
  reserved_transitions?: TransitionView[];
  demand?: DemandView;
  /** Il processo della richiesta fa nascere il progetto da solo: valutazioni, requisiti, piano e gate stanno sul progetto. */
  project_led?: boolean;
  /** La richiesta è in portafoglio e da lì si cambia solo il budget (scelta dell'organizzazione): niente comandi di modifica del contenuto. */
  frozen?: boolean;
  /** Chi guarda può modificare questo elemento: lo decide il server, elemento per elemento. */
  can_write: boolean;
  approvals: ApprovalRequest[];
  phases: State[];
  process: ProcessRef | null;
  impact?: Impact;
  application?: Application;
  // Campi personalizzati del tipo con valore, visibilità e obbligatorietà (fieldsApi.ts).
  custom_fields?: FieldView[];
  /** Riservatezza della richiesta e chi la vede (confidentialityApi.ts). */
  confidential?: Confidentiality;
  /** Chiavi che l'elemento aveva prima della numerazione per tipo (WP-3 era PRJ-7). */
  previous_keys?: string[];
};
