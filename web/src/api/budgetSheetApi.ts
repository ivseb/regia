import { call, q, queryString } from "../http";
import type { Budget, BudgetDecided, BudgetWaiting, LaterAmount } from "./index";

/** Un lavoro che usa già i soldi di un'area. */
export type SheetWork = { key: string; title: string; restricted?: boolean; cents: number };

/** Un'area da cui possono venire i soldi di una richiesta, con ciò che ne resta. */
export type SheetArea = {
  id: string;
  name: string;
  kind: "unit" | "fund" | "element";
  fund_id: string;
  /** Un fondo si propone per ciò che costa di più; nullo: sempre. */
  propose_over_cents: number | null;
  /** L'area della richiesta: paga se il lavoro non va su un fondo. */
  own: boolean;
  period_id: string;
  period: string;
  start_date: string;
  end_date: string;
  proposed: boolean;
  allocated_cents: number;
  /** Quanto l'area ha già diviso tra i suoi reparti. */
  divided_cents: number;
  /** Quanto hanno già preso gli altri lavori; `taken` dice quali. */
  taken_cents: number;
  taken: SheetWork[];
  /** Già promessi per quest'anno a lavori degli anni prima. */
  promised_cents: number;
  /** Chiesto da altre richieste e non ancora deciso. */
  pending_cents: number;
  /** Altri soldi già chiesti per l'area; `ask_who` è chi risponde (vuoto = la finanza). */
  asked_cents: number;
  ask_who: string;
};

/** Il budget di una richiesta come lo si scrive nella sua pagina. */
export type RequestSheet = {
  currency: string;
  /** Vuoto: non c'è ancora un esercizio aperto. */
  fiscal_year_id: string;
  fiscal_year: string;
  years: { id: string; name: string; period_id: string }[];
  can_edit: boolean;
  /** La versione che si sta scrivendo o decidendo, altrimenti quella approvata. */
  budget: Budget | null;
  approved_cents: number | null;
  /** Quanto era approvato ed è tornato libero perché il lavoro è stato annullato. */
  released_cents: number | null;
  categories: { id: string; name: string }[];
  areas: SheetArea[];
  area_id: string;
  no_area: "" | "no_unit" | "no_node";
  /** La campagna di cui si aspetta la chiusura per mandare il budget in approvazione. */
  waiting: BudgetWaiting | null;
  /** Quanto ha deciso la campagna chiusa dell'anno: chi scrive il budget parte da qui. */
  decided: BudgetDecided | null;
  /** Quanto costa secondo la stima: serve a proporre chi paga finché non c'è un importo. */
  estimate_cents: number;
  /** I nomi degli anni dopo quello del budget, dal primo. */
  later_years: string[];
};

export type SheetInput = {
  fiscal_year_id: string;
  allocation_id: string | null;
  lines: { id?: string; cost_category_id: string; amount_cents: number; note?: string; later?: LaterAmount[] }[];
  /** «save» resta in bozza, «send» va in approvazione, «ask» chiede per l'area ciò che manca. */
  action: "save" | "send" | "ask";
  reason?: string;
};

const path = (ref: string) => `/demand/requests/${q(ref)}/budget`;

export const budgetSheetApi = {
  get: (ref: string, fiscalYearId?: string) =>
    call<RequestSheet>("GET", path(ref) + queryString({ fiscal_year_id: fiscalYearId })),
  save: (ref: string, sheet: SheetInput) => call<RequestSheet>("PUT", path(ref), sheet),
  remove: (ref: string, fiscalYearId: string) =>
    call<void>("DELETE", path(ref) + queryString({ fiscal_year_id: fiscalYearId })),
};
