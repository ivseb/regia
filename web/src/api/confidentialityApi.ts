// Client della riservatezza della singola richiesta (internal/api/elements/elements.go setConfidential,
// docs/development/confidentiality.md).
import { call } from "./";

/** Una persona o un gruppo dell'elenco «chi la vede». */
export type ConfHolder = { id: string; name: string };

/** Stato di riservatezza dell'elemento, nel dettaglio (`confidential`). */
export type Confidentiality = {
  on: boolean;
  /** La richiesta marcata da cui dipende (l'elemento stesso se è la radice). */
  root_id?: string;
  root_key?: string;
  /** Riservato perché lo è un genitore: l'elenco si cambia sulla radice. */
  inherited: boolean;
  members: ConfHolder[];
  groups: ConfHolder[];
  can_edit: boolean;
  /** Può togliere l'accesso ristretto: chi l'ha messo, il responsabile dell'elemento, l'amministratore. */
  can_remove: boolean;
};

export type ConfidentialityInput = { on: boolean; members?: string[]; groups?: string[] };

export const confidentialityApi = {
  set: (id: string, body: ConfidentialityInput) =>
    call<Confidentiality>("PUT", `/elements/${encodeURIComponent(id)}/confidential`, body),
};
