// Azioni pronte: anteprima e conferma (internal/api/ready_actions.go).
import { call } from "./api";
import type { AzioneNome } from "./readyActionsModel";

export { AZIONI, isAzione, type AzioneNome, type AzioneSearch } from "./readyActionsModel";

export type AzioneLink = {
  kind: "process" | "template" | "proposal" | "vulns" | "requirement";
  key?: string;
  /** Un secondo dato per l'indirizzo (la normativa di un requisito). */
  extra?: string;
};

export type AzioneResult = {
  action: AzioneNome;
  /** Le frasi, già nella lingua di chi conferma. */
  sentences: string[];
  warnings: string[];
  /** Modifica sensibile: la approva un secondo responsabile. */
  needs_approval: boolean;
  proposal_id?: string;
  /** La conferma è stata eseguita (l'anteprima no). */
  applied: boolean;
  links: AzioneLink[];
  data: Record<string, unknown>;
};

/** Il corpo dell'azione: i campi cambiano da un'azione all'altra (vedi internal/api/azioni_pronte*.go). */
export type AzioneInput = Record<string, unknown>;

export const azioniApi = {
  preview: (nome: AzioneNome, body: AzioneInput) =>
    call<AzioneResult>("POST", `/azioni-pronte/${nome}/anteprima`, body),
  apply: (nome: AzioneNome, body: AzioneInput) => call<AzioneResult>("POST", `/azioni-pronte/${nome}`, body),
};
