// Pannello di un elemento (Configurazione → Come funzionano gli elementi): ciò che entra in vigore insieme
// al percorso e i legami tra elementi. Rispecchia internal/engine/process/version_changes.go e
// internal/engine/core/element_links.go.
import { call, type Definition, type PhaseMove, type Problem, type ProcessInfo, q } from "./";
import type { AssocInput, FieldInput } from "./fieldsApi";

export type LinkSetting = { key: string; enabled: boolean; from_phase: string; to_phase: string };
export type LinkState = LinkSetting & {
  /** create: nasce; move: cambia fase; wait: aspetta. */
  kind: "create" | "move" | "wait";
  from: string;
  to: string;
  /** Fa parte del funzionamento: si vede ma non si cambia. */
  fixed: boolean;
  /** Le fasi che valgono se nessuna è scelta. */
  from_default: string;
  to_default: string;
};
export type FieldChange = { key: string; new?: FieldInput; name?: string; remove?: boolean; rules?: AssocInput };
/** Tempi e persone di un tipo di valutazione: solo i campi che cambiano; zero giorni = nessun termine o avviso. */
export type ReviewSetting = {
  key: string;
  unit_id?: string;
  owner_roles?: string[];
  compile_days?: number;
  sla_days?: number;
  escalation_days?: number;
  watch_days?: number;
  watch_roles?: string[];
  mandatory?: boolean;
};
export type VersionChanges = {
  /** Fasi rinominate, o tolte con quella che ne prende il posto. */
  phase_map?: Record<string, string>;
  fields?: FieldChange[];
  locks?: Record<string, string>;
  /** Con quali ruoli si corregge sul posto un dato bloccato; elenco vuoto = si torna indietro di fase. */
  corrections?: Record<string, string[]>;
  links?: LinkSetting[];
  reviews?: ReviewSetting[];
};

const p = (ref: string) => `/processes/${q(ref)}`;

export const elementPanelApi = {
  links: () => call<{ items: LinkState[] }>("GET", "/element-links"),
  /** Dati, blocchi e legami quando il percorso non cambia. */
  apply: (ref: string, changes: VersionChanges) => call<void>("POST", `${p(ref)}/changes`, changes),
  saveDraft: (ref: string, definition: Definition, notes: string, changes: VersionChanges) =>
    call<ProcessInfo>("PUT", `${p(ref)}/draft`, { definition, notes, changes }),
  check: (ref: string, definition: Definition, changes: VersionChanges) =>
    call<{ problems: Problem[]; moving?: PhaseMove[] }>("POST", `${p(ref)}/check`, { definition, changes }),
};
