// Primo avvio guidato (replica/usabilita.md, proposta 7B): passi calcolati dal sistema, modelli per tipo
// di azienda con anteprima, cosa è applicato e ripristino dei processi di partenza. Vedi internal/api/avvio.go.
import type { Key } from "./i18n/core";
import { call, type Definition } from "./api";

export type StepKey =
  | "organizzazione"
  | "moduli"
  | "persone"
  | "team"
  | "spazi"
  | "processo"
  | "valutazioni"
  | "organi"
  | "norme"
  | "codice"
  | "richiesta";

/** starter: c'è già qualcosa, ma viene da un modello o dall'avvio e nessuno l'ha riguardato («di partenza, da rivedere»). */
export type AvvioStep = {
  key: StepKey;
  done: boolean;
  not_needed?: boolean;
  starter?: boolean;
  count: number;
  reason?: "ruoli_scoperti";
};
/** role_gaps: azioni che fermano il lavoro e che nessuno, a parte chi amministra, può fare (tengono aperto «Persone»). */
export type AvvioState = {
  steps: AvvioStep[];
  done: number;
  total: number;
  closed: boolean;
  model: string;
  role_gaps: number;
};

export type ModelKey =
  | "banca_assicurazione"
  | "demand_snello"
  | "sdlc_regolato"
  | "demand_progetto"
  | "persona_sola"
  | "software_house"
  | "pmi"
  | "pa"
  | "consulente";
/** Parametri facoltativi di un modello (oggi solo «persona_sola»): chiave della board e nome del team. */
export type ModelParams = { board_key?: string; team_name?: string };
function paramsQuery(p?: ModelParams): string {
  const q = new URLSearchParams();
  if (p?.board_key) q.set("board_key", p.board_key);
  if (p?.team_name) q.set("team_name", p.team_name);
  const s = q.toString();
  return s ? `?${s}` : "";
}

export type ModelRow = { key: ModelKey; available: boolean; applied: boolean };

export type ItemKind =
  | "module"
  | "type"
  | "field"
  | "process"
  | "review_type"
  | "version"
  | "team"
  | "board"
  | "body"
  | "catalog"
  // Modello «SDLC regolato»
  | "setting"
  | "space"
  | "plan_template"
  | "document_plan"
  | "approval_policy"
  | "gate_rule"
  | "waiver_class"
  | "change_model"
  | "agenda";
export type AvvioItem = {
  kind: ItemKind;
  key: string;
  name: string;
  state: "new" | "present";
  unverified?: boolean;
  detail?: number;
  off?: boolean;
  using?: string;
};
export type AvvioPreview = {
  key: ModelKey;
  available: boolean;
  items: AvvioItem[];
  new: number;
  present: number;
  applied: boolean;
};

export type AppliedProcess = {
  key: string;
  name: string;
  type: string;
  type_name: string;
  version: number;
  state: "original" | "modified" | "unknown";
  archived: boolean;
  has_draft: boolean;
  restored_at: string | null;
  /** Il modello che l'ha portato, se il registro lo sa; vuoto = non si sa. */
  model: string;
};
export type AppliedCatalog = {
  key: string;
  name: string;
  starter: string;
  unverified: boolean;
  verified_at: string | null;
  verified_by: string | null;
  model: string;
};
export type Applied = {
  models: { key: string; applied_at: string; applied_by: string | null }[];
  processes: AppliedProcess[];
  catalogs: AppliedCatalog[];
  bodies: { key: string; name: string; model: string }[];
  modules: { key: string; name: string; enabled: boolean }[];
};
export type RestorePreview = {
  key: string;
  name: string;
  modified: boolean;
  version: number;
  has_draft: boolean;
  elements: number;
  current: Definition | null;
  original: Definition;
};

// Incoerenze per area (internal/api/avvio_percorso.go), mostrate da «Inizia da qui» sotto il passo che le riguarda.
export type TappaKey = "persone" | "team" | "processi" | "valutazioni" | "spazi" | "moduli";
export type IssueCode =
  | "team_senza_membri"
  | "team_senza_spazio"
  | "processo_non_pubblicato"
  | "processo_di_partenza"
  | "valutazione_team_senza_membri"
  | "valutazione_senza_regola"
  | "regola_valutazione_mancante"
  | "approvazione_senza_politica"
  | "spazio_senza_responsabile"
  | "spazio_team_senza_referente"
  // «Chi fa cosa»: azioni che fermano il lavoro di un modulo acceso e che nessuno, a parte chi amministra, può fare.
  | "ruoli_scoperti";
export type Tappa = {
  key: TappaKey;
  status: "done" | "partial" | "todo";
  optional?: boolean;
  not_needed?: boolean;
  counts: Record<string, number>;
  issues: { code: IssueCode; count: number }[];
  modules?: { key: string; name: string; enabled: boolean }[];
};
export type Percorso = {
  tappe: Tappa[];
  done: number;
  total: number;
  fresh: boolean;
  model: string;
  closed: boolean;
  next: string;
};

export type LaunchTask = {
  owner: string;
  revision: number;
  area: import("./responsabiliModel").ConfigArea;
  kind: string;
  key: string;
  state: "open" | "review" | "done";
};
export const avvioApi = {
  tasks: () => call<{ items: LaunchTask[] }>("GET", "/avvio/incarichi"),
  percorso: () => call<Percorso>("GET", "/avvio/percorso"),
  state: () => call<AvvioState>("GET", "/avvio"),
  review: (step: StepKey) => call<AvvioState>("POST", `/avvio/passi/${step}/rivisto`),
  unreview: (step: StepKey) => call<AvvioState>("DELETE", `/avvio/passi/${step}/rivisto`),
  close: () => call<AvvioState>("POST", "/avvio/chiudi"),
  reopen: () => call<AvvioState>("DELETE", "/avvio/chiudi"),
  models: () => call<{ items: ModelRow[] }>("GET", "/avvio/modelli"),
  preview: (key: string, params?: ModelParams) =>
    call<AvvioPreview>("GET", `/avvio/modelli/${encodeURIComponent(key)}${paramsQuery(params)}`),
  apply: (key: string, params?: ModelParams) =>
    call<AvvioPreview>("POST", `/avvio/modelli/${encodeURIComponent(key)}`, params),
  applied: () => call<Applied>("GET", "/avvio/applicato"),
  restorePreview: (key: string) => call<RestorePreview>("GET", `/avvio/applicato/processi/${encodeURIComponent(key)}`),
  restore: (key: string, fromVersion: number) =>
    call<Applied>("POST", `/avvio/applicato/processi/${encodeURIComponent(key)}/ripristina`, {
      from_version: fromVersion,
    }),
  verify: (key: string) => call<Applied>("POST", `/avvio/applicato/cataloghi/${encodeURIComponent(key)}/verifica`),
};

export const MODEL_KEYS: ModelKey[] = [
  "banca_assicurazione",
  "demand_snello",
  "sdlc_regolato",
  "demand_progetto",
  "persona_sola",
  "software_house",
  "pmi",
  "pa",
  "consulente",
];

/** Chiave del testo di un modello (nome, testo, cambia, somma): i modelli nuovi hanno i loro testi nell'area «giro». */
export function modelKey(k: string, part: string): Key {
  return (k === "demand_progetto" ? `giro.modello.${k}.${part}` : `configurazione.avvio.modello.${k}.${part}`) as Key;
}
