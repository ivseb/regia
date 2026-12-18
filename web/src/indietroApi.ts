// Tornare indietro ovunque (seconda ondata di correzioni di usabilità): «Correggi la fase» per ogni tipo
// con processo, i passaggi importanti che chiedono conferma e le proposte di aggiornamento dei processi
// di partenza (internal/engine/correggi.go, indietro.go, proposte.go).
import { call, type TransitionView } from "./api";

const q = encodeURIComponent;

/** «Correggi la fase»: chi può correggere riporta l'elemento in una fase già attraversata. */
export type PhaseCorrection = {
  phase: string;
  /** La fase attuale è finale o fuori percorso; falso = si torna indietro da una fase in corso. */
  closed: boolean;
  targets: string[];
  open_approvals: number;
  requester: string;
};

/** Tipo di conferma di un passaggio importante. */
export type ConfirmKind = "start" | "close" | "cancel" | "reject";

/** Il passaggio come lo dà il motore, con la conferma e il ritorno alla fase precedente. */
export type Passaggio = TransitionView & { confirm?: ConfirmKind; back?: boolean };

export type ProposalKey =
  | "riprendi_da_dove_era"
  | "conferma_avvio"
  | "ritiro_su_richiesta"
  | "riapri_incidente"
  | "annulla_in_gestione"
  | "riapri_sprint"
  | "annulla_sprint_attivo"
  | "ripristina_bozza"
  | "avvio_senza_budget";

/** Un aggiornamento del processo di partenza che serve all'elemento nella fase in cui si trova. */
export type ProcessProposal = {
  key: ProposalKey;
  process_key: string;
  process_name: string;
  phase: string;
  label: string;
  to: string;
  roles: string[];
  ready: boolean;
  can_enable: boolean;
  owners: string[];
};

export const indietroApi = {
  correction: (ref: string) => call<PhaseCorrection | null>("GET", `/elements/${q(ref)}/correct-phase`),
  correct: (ref: string, to: string, reason: string) =>
    call<{ key: string; state: string }>("POST", `/elements/${q(ref)}/correct-phase`, { to, reason }),
  proposals: (ref: string) => call<ProcessProposal[]>("GET", `/elements/${q(ref)}/process-proposals`),
  applyProposal: (ref: string, key: ProposalKey) =>
    call<{ version: number; moved: number }>("POST", `/elements/${q(ref)}/process-proposals/${q(key)}`),
};
