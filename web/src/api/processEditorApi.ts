import { type Definition, type Problem, type PhaseMove, type ProcessInfo } from "./processTypes";
import { call, q } from "../http";

// Editor visuale dei processi: metadati, catalogo, validazione dal vivo.

export type FactInfo = {
  /** L’elenco suggerisce valori comuni ma sono ammessi anche nomi personalizzati. */
  openValues?: boolean;
  key: string;
  name: string;
  kind: "text" | "number" | "bool" | "date" | "presence";
  example?: string;
  values?: string[];
  /** Nome leggibile dei valori che sono codici (codice → nome), nella lingua di chi legge. */
  value_names?: Record<string, string>;
  /** Altri modi di scrivere un valore che il server riconosce oltre a `values`: non si propongono. */
  aliases?: string[];
  source: "base" | "module" | "field" | "role" | "element" | "question";
  /** Fuori contesto (es. un ruolo che nessun elemento del tipo usa): si vede in modalità avanzata. */
  advanced?: boolean;
  /** Lo scrive una persona: si può chiedere come obbligatorio. */
  input?: boolean;
  /** Lo alimenta un modulo spento. */
  off?: boolean;
};
export type ActionField = { key: string; name: string; kind: string; required?: boolean; help?: string };
export type ActionSchema = {
  kind: string;
  name: string;
  description?: string;
  fields: ActionField[];
  one_of?: string[];
  /** È di un modulo spento: non ha effetto. */
  off?: boolean;
};
export type NamedKey = { key: string; name: string };
export type PolicyInfo = { id: string; name: string; stage: string; type?: string; outcomes: Record<string, string> };
export type ProcessMeta = {
  type: NamedKey;
  module: string;
  roles: NamedKey[];
  groups: NamedKey[];
  checks: string[];
  policies: PolicyInfo[];
  facts: FactInfo[];
  sample?: string;
  actions: ActionSchema[];
  /** Automazioni: campi del tipo (eventi «change:», azione set_field); kind = tipo di dato (string, date, enum…). */
  fields?: MetaField[];
  /** Date dell'elemento per gli eventi «at:<data>:<±giorni>» (es. «scadenza», «campo.fine»). */
  dates?: DateSourceInfo[];
  /** Tipi di elemento e relazioni (azione create_linked; name = nome in avanti). */
  types?: NamedKey[];
  relations?: NamedKey[];
  /** Nomi dei webhook configurati (azione webhook). */
  webhooks?: string[];
  spaces?: NamedKey[];
  /** Segnaposto fissi dei modelli di testo ({{titolo}}, {{chiave}}…). */
  templates?: string[];
  /** Che cosa può essere una fase di questo tipo per il programma; names = nomi di fase da cui si ricava se nessuna lo dichiara. */
  meanings?: { key: string; names: string[] }[];
  /** Fasi che il programma cerca per nome: non si rinominano e non si tolgono. */
  fixed_phases?: string[];
};
export type MetaField = { key: string; name: string; kind: string; multi?: boolean };
export type DateSourceInfo = { key: string; name: string; source: "base" | "field" | "module" };
/** Anteprima di una regola: per «at:» i prossimi `days` giorni, per «every:» il prossimo giro, per gli altri eventi oggi. */
export type RulePreview = {
  ok: boolean;
  error?: string;
  matched: number;
  total: number;
  truncated?: boolean;
  items: { key: string; title: string }[];
  event: { kind: string; phase?: string; field?: string; date?: string; offset?: number; weekday?: number };
  /** Finestra dell'anteprima (giorni AAAA-MM-GG nel fuso del tenant). */
  from?: string;
  to?: string;
};
export type RuleRunItem = {
  element_key: string;
  element_title: string;
  occurrence: string;
  version: number;
  status: "ok" | "error" | "skipped";
  note?: string;
  fired_at: string;
};
export type AutomationSettings = { enabled: boolean; run_hour: number; max_per_run: number };
/** Esito di un'esecuzione nel registro delle automazioni. */
export type AutomationOutcome = "applied" | "not_applied" | "error";
/** Una riga del registro delle esecuzioni delle automazioni (docs/development/automations.md). */
export type AutomationRun = {
  id: number;
  at: string;
  rule_key: string;
  rule_name: string;
  event: string;
  process_key?: string;
  process_name?: string;
  version?: number;
  element_key: string;
  element_title: string;
  occurrence?: string;
  status: AutomationOutcome;
  note?: string;
  system: boolean;
  actor?: string;
};
export type AutomationRunFilter = {
  status?: AutomationOutcome | "problems";
  process?: string;
  days?: number;
  before?: number;
  limit?: number;
};
export type ProcessBundle = {
  format: string;
  key: string;
  name: string;
  description?: string;
  type: string;
  priority: number;
  applies_when?: string;
  notes?: string;
  definition: Definition;
};
export type CatalogType = { key: string; name: string; module: string; processes: number };
export type ProcessCatalog = { types: CatalogType[]; starters: ProcessBundle[] };
export type NewProcess = {
  key: string;
  name: string;
  type: string;
  description?: string;
  priority?: number;
  applies_when?: string;
  copy_from?: string;
};

export const processEditorApi = {
  meta: (ref: string) => call<ProcessMeta>("GET", `/processes/${q(ref)}/meta`),
  rulePreview: (p: { type: string; on: string; condition: string; days: number }) =>
    call<RulePreview>("POST", "/rules/preview", p),
  ruleRuns: (ref: string, rule: string, limit = 50) =>
    call<{ items: RuleRunItem[] }>("GET", `/processes/${q(ref)}/rules/${q(rule)}/runs?limit=${limit}`),
  automationSettings: () => call<AutomationSettings>("GET", "/automation/settings"),
  setAutomationSettings: (s: AutomationSettings) => call<AutomationSettings>("PUT", "/automation/settings", s),
  automationRuns: (f: AutomationRunFilter = {}) => {
    const qs = new URLSearchParams();
    for (const [k, v] of Object.entries(f)) if (v !== undefined && v !== "" && v !== 0) qs.set(k, String(v));
    const tail = qs.toString();
    return call<{ items: AutomationRun[]; more: boolean }>("GET", `/automation/runs${tail ? `?${tail}` : ""}`);
  },
  catalog: () => call<ProcessCatalog>("GET", "/process-catalog"),
  check: (ref: string, definition: Definition) =>
    call<{ problems: Problem[]; moving?: PhaseMove[] }>("POST", `/processes/${q(ref)}/check`, { definition }),
  create: (p: NewProcess) => call<ProcessInfo>("POST", "/processes", p),
};
