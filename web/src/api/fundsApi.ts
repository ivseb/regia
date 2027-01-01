import { call, q } from "../http";
import type { ReleaseCheck } from "./planMoney";

/** Una persona, un organo o un fondo da mostrare per nome. */
export type Named = { id: string; name: string };

/** Un fondo per i progetti, con i suoi numeri nel periodo che si guarda. */
export type Fund = {
  id: string;
  name: string;
  /** Chi lo segue: vede i suoi soldi e sblocca le rate dei progetti che paga. */
  owner: Named | null;
  /** L'organo che decide a chi va; nullo: valgono le regole di approvazione dei budget. */
  body: Named | null;
  /** Il fondo si propone per le richieste che costano di più; nullo: si propone sempre. */
  propose_over_cents: number | null;
  node_id: string;
  amount_cents: number;
  given_cents: number;
  /** Già promessi, per questo periodo, a lavori partiti negli anni prima. */
  promised_cents: number;
  /** Quanto gli resta nel periodo prima, se è ancora aperto: passa a questo oppure torna a Finanza. */
  previous: { node_id: string; period: string; left_cents: number; carry: boolean } | null;
  /** Perché adesso non si può togliere; vuoto = si può. */
  kept: string;
};
export type FundInput = { name: string; owner_id: string; body_id: string; propose_over_cents: number | null };

/** Un intervallo dell'esercizio, estremi compresi, in cui i progetti ricevono una rata. */
export type ReleasePeriod = { starts_on: string; ends_on: string };
export type ReleasePlan = {
  year_id: string;
  year: string;
  start_date: string;
  end_date: string;
  periods: ReleasePeriod[];
  /** Quelli dell'esercizio prima, spostati in questo, se questo non ne ha. */
  suggested: ReleasePeriod[];
};

/** Soldi approvati per un lavoro in un anno dopo il primo: Finanza li conferma quando prepara quell'anno. */
export type Promised = {
  id: string;
  element_id: string;
  /** Vuota se il lavoro è riservato a chi guarda. */
  key: string;
  title: string;
  payer: string;
  fund_id: string;
  amount_cents: number;
  status: "promised" | "confirmed" | "removed";
  note: string;
};

export type PeriodFunds = {
  funds: Fund[];
  release: ReleasePlan;
  promises: Promised[];
  bodies: Named[];
  can_manage: boolean;
  /** Nessuno ha ancora usato i soldi dell'anno: Finanza può rifare la divisione senza chiedere. */
  unused: boolean;
};

/** Una rata dell'anno: quanto arriva e in quale periodo si sblocca. */
export type Installment = {
  position: number;
  due_on: string;
  ends_on: string;
  amount_cents: number;
  released_at: string | null;
  released_by: string;
};
export type MoneyYear = {
  /** Permesso di modificare e sbloccare le rate di questo esercizio. */
  can_release: boolean;
  year_id: string;
  name: string;
  assigned_cents: number;
  /** Promessi: prima di usarli Finanza li conferma. */
  promised_cents: number;
  released_cents: number;
  spent_cents: number;
  /** Sbloccati prima che ci fossero le rate. */
  earlier_cents: number;
  /** Quanto manca alle rate per coprire l'assegnato; negativo: di troppo. */
  missing_cents: number;
  installments: Installment[];
};
/** I soldi di un progetto: chi li ha dati, quanti per ogni anno e le rate con cui arrivano. */
export type ProjectMoney = {
  can_see: boolean;
  payers: string[];
  approved_cents: number;
  asked_cents: number;
  left_out: string;
  /** L'organo che decide sul fondo; vuoto se paga un'area. */
  decided_by: string;
  in_installments: boolean;
  years: MoneyYear[];
  can_release: boolean;
  /** Ciò che chi sblocca legge prima di farlo; solo per chi può sbloccare. */
  check?: ReleaseCheck;
};

const money = (project: string) => `/projects/${q(project)}/money`;

export const fundsApi = {
  ofPeriod: (period: string) => call<PeriodFunds>("GET", `/budget/periods/${q(period)}/funds`),
  create: (f: FundInput) => call<{ id: string }>("POST", "/budget/funds", f),
  update: (id: string, f: FundInput) => call<void>("PUT", `/budget/funds/${q(id)}`, f),
  remove: (id: string) => call<void>("DELETE", `/budget/funds/${q(id)}`),
  savePeriods: (year: string, periods: ReleasePeriod[]) =>
    call<ReleasePlan>("PUT", `/budget/fiscal-years/${q(year)}/release-periods`, { periods }),
  confirm: (promise: string) => call<void>("POST", `/budget/promises/${q(promise)}/confirm`),
  unpromise: (promise: string, note: string) => call<void>("POST", `/budget/promises/${q(promise)}/remove`, { note }),
  ofProject: (project: string) => call<ProjectMoney>("GET", money(project)),
  saveInstallments: (project: string, year: string, installments: Pick<Installment, "position" | "amount_cents">[]) =>
    call<ProjectMoney>("PUT", `${money(project)}/${q(year)}`, { installments }),
  release: (project: string, year: string, position: number) =>
    call<ProjectMoney>("POST", `${money(project)}/${q(year)}/release`, { position }),
  restore: (promise: string) => call<void>("POST", `/budget/promises/${q(promise)}/restore`),
};
