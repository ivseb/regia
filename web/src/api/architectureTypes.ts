import { type CitedApp } from "./citedAppsApi";

// Architettura: catalogo e analisi tecnica delle richieste.
export type Team = {
  id: string;
  name: string;
  lead_id: string | null;
  lead: string | null;
  applications: number;
  capacity_days_week: number | null;
};
export type Application = {
  id: string;
  key: string;
  name: string;
  description: string;
  state: string;
  state_category: string;
  code: string | null;
  criticality: string | null;
  supports_critical_function: boolean;
  data_classification: string | null;
  /** Tipi di dati (scelta guidata); data_guided è falso per un testo libero di prima, da rivedere. */
  data_kinds?: string[];
  data_guided?: boolean;
  hosting: string | null;
  rto_minutes: number | null;
  rpo_minutes: number | null;
  team_id: string | null;
  team: string | null;
  assets: string[];
  /** internal (sviluppata da noi) o third_party (software di terze parti). */
  origin?: "internal" | "third_party";
  /** Riunita in un'altra applicazione (lo stesso prodotto): chiave e nome. */
  joined_into?: string | null;
  joined_into_title?: string | null;
};
/** Modifica di un'applicazione (PATCH): i campi assenti restano; clear svuota RTO, RPO e gli altri. */
export type ApplicationInput = Partial<{
  name: string;
  code: string;
  criticality: string;
  supports_critical_function: boolean;
  data_classification: string;
  hosting: string;
  rto_minutes: number;
  rpo_minutes: number;
  team_id: string;
  origin: "internal" | "third_party";
  clear: ("rto_minutes" | "rpo_minutes" | "hosting" | "data_classification" | "criticality")[];
}>;
export type Component = {
  application_id: string;
  key: string;
  code: string | null;
  name: string;
  relation: string;
  team: string | null;
  criticality: string | null;
};
export type Asset = {
  id: string;
  key: string;
  name: string;
  description: string;
  kind: string;
  state: string;
  owner_unit_id: string | null;
  owner_unit: string | null;
  /** Chi ne risponde: una persona, un gruppo o l'unità; vuoto se nessuno. */
  answers?: string;
  components: Component[];
};
export type Impact = {
  id: string;
  key: string;
  title: string;
  state: string;
  state_category: string;
  request_id: string;
  request_key: string;
  request_title: string;
  application_id: string;
  application_key: string;
  application: string;
  criticality: string | null;
  supports_critical_function: boolean;
  team_id: string | null;
  team: string | null;
  change_kind: string;
  technical_note: string;
  estimate_effort_days: number | null;
  estimate_cost_cents: number | null;
  depends_on: string[];
  /** Posto nell'ordine di priorità della richiesta (1 = la prima); null = senza ordine. */
  priority: number | null;
  /** Solo nella scheda dell'impatto: la stima in giornate non si può svuotare (il processo la chiede già). */
  estimate_needed?: import("./blocksApi").ClearNeed;
};
export type Analysis = {
  assets: { id: string; key: string; name: string }[];
  proposed: { application_id: string; key: string; name: string; via: string; relation: string; team: string | null }[];
  impacts: Impact[];
  /** Applicazioni citate dal documento da cui la richiesta è nata, senza quelle che hanno già un impatto. */
  cited: CitedApp[];
  can_edit: boolean;
};
export type ImportReport = {
  dry_run: boolean;
  created: number;
  updated: number;
  errors: number;
  teams_created: string[];
  assets_created: string[];
  rows: { line: number; code: string; name: string; outcome: string; message?: string }[];
};
