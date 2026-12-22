// Azioni pronte: anteprima e conferma (internal/api/ready_actions.go).
import { call } from "./";
import type { ActionName } from "../pages/guided/readyActionsModel";

export { AZIONI, isAction, type ActionName, type ActionSearch } from "../pages/guided/readyActionsModel";

export type ActionLink = {
  kind: "process" | "template" | "proposal" | "vulns" | "requirement";
  key?: string;
  /** Un secondo dato per l'indirizzo (la normativa di un requisito). */
  extra?: string;
};

export type ActionResult = {
  action: ActionName;
  /** Le frasi, già nella lingua di chi conferma. */
  sentences: string[];
  warnings: string[];
  /** Modifica sensibile: la approva un secondo responsabile. */
  needs_approval: boolean;
  proposal_id?: string;
  /** La conferma è stata eseguita (l'anteprima no). */
  applied: boolean;
  links: ActionLink[];
  data: Record<string, unknown>;
};

/** Il corpo dell'azione: i campi cambiano da un'azione all'altra (vedi internal/api/azioni_pronte*.go). */
export type ActionInput = Record<string, unknown>;

export const actionsApi = {
  preview: (nome: ActionName, body: ActionInput) => call<ActionResult>("POST", `/ready-actions/${nome}/preview`, body),
  apply: (nome: ActionName, body: ActionInput) => call<ActionResult>("POST", `/ready-actions/${nome}`, body),
};
