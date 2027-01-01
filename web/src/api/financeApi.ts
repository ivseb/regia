import { call, q, queryString } from "../http";
import { type FinTotals, type EVProject } from "./earnedValueTypes";
import {
  type FinOverview,
  type FinSettings,
  type FiscalYear,
  type CostCategory,
  type FundingSource,
  type Budget,
  type BudgetKind,
  type LineInput,
  type Transfer,
} from "./financeTypes";
import {
  type ExchangeRate,
  type CostFilter,
  type CostPage,
  type CostInput,
  type CostEntry,
  type YearMoney,
  type WorkLog,
  type WorkLogInput,
  type Rate,
  type RateInput,
} from "./costTypes";
import {
  type RecostPreview,
  type ImportTarget,
  type ImportProfile,
  type ImportMapping,
  type ImportRun,
} from "./importTypes";

export const financeApi = {
  totals: (ref: string) => call<FinTotals>("GET", `/demand/requests/${q(ref)}/finance`),
  project: (ref: string) => call<EVProject>("GET", `/demand/requests/${q(ref)}/ev`),
  saveProject: (
    ref: string,
    p: { ev_enabled?: boolean; ev_method?: string; percent_complete?: number; baseline_budget_id?: string },
  ) => call<EVProject>("PUT", `/demand/requests/${q(ref)}/ev`, p),

  overview: () => call<FinOverview>("GET", "/finance/overview"),
  saveSettings: (s: Partial<FinSettings> & { clear_portfolio?: boolean }) =>
    call<FinSettings>("PUT", "/finance/settings", s),
  createFiscalYear: (f: { name: string; start_date: string; end_date: string; envelope_cents?: number | null }) =>
    call<FiscalYear>("POST", "/finance/fiscal-years", f),
  updateFiscalYear: (
    id: string,
    f: {
      name?: string;
      start_date?: string;
      end_date?: string;
      status?: string;
      envelope_cents?: number | null;
      clear_envelope?: boolean;
    },
  ) => call<FiscalYear>("PATCH", `/finance/fiscal-years/${q(id)}`, f),
  createCategory: (c: { name: string; code?: string; nature: string; sourcing: string }) =>
    call<CostCategory>("POST", "/finance/categories", c),
  updateCategory: (id: string, c: Partial<Omit<CostCategory, "id">>) =>
    call<CostCategory>("PATCH", `/finance/categories/${q(id)}`, c),
  createFundingSource: (name: string, code?: string) =>
    call<FundingSource>("POST", "/finance/funding-sources", { name, code }),
  /** Rinomina, ricodifica, disattiva o riattiva una fonte. */
  updateFundingSource: (id: string, p: { name?: string; code?: string; active?: boolean }) =>
    call<FundingSource>("PATCH", `/finance/funding-sources/${q(id)}`, p),
  exchangeRates: () => call<{ items: ExchangeRate[] }>("GET", "/finance/exchange-rates"),
  setExchangeRate: (x: ExchangeRate) => call<ExchangeRate>("PUT", "/finance/exchange-rates", x),
  deleteExchangeRate: (x: ExchangeRate) =>
    call<void>("DELETE", `/finance/exchange-rates/${q(x.currency)}/${q(x.valid_on)}`),

  budgets: (f: { fiscal_year?: string; element?: string; all?: boolean }) =>
    call<{ items: Budget[] }>(
      "GET",
      `/finance/budgets${queryString({ fiscal_year: f.fiscal_year, element: f.element, all: f.all ? "true" : undefined })}`,
    ),
  budget: (id: string) => call<Budget>("GET", `/finance/budgets/${q(id)}`),
  createBudget: (b: {
    element: string;
    fiscal_year_id: string;
    kind: BudgetKind;
    note?: string;
    lines?: LineInput[];
    allocation_id?: string | null;
  }) => call<Budget>("POST", "/finance/budgets", b),
  saveLines: (id: string, lines: LineInput[], note?: string) =>
    call<Budget>("PUT", `/finance/budgets/${q(id)}/lines`, { lines, note }),
  submitBudget: (id: string) => call<Budget>("POST", `/finance/budgets/${q(id)}/submit`),
  deleteBudget: (id: string) => call<void>("DELETE", `/finance/budgets/${q(id)}`),
  transfers: (fiscal_year?: string) =>
    call<{ items: Transfer[] }>("GET", `/finance/transfers${queryString({ fiscal_year })}`),
  createTransfer: (t: { from_line_id: string; to_line_id: string; amount_cents: number; reason: string }) =>
    call<Transfer>("POST", "/finance/transfers", t),

  costs: (f: CostFilter, cursor?: string) => call<CostPage>("GET", `/finance/costs${queryString({ ...f, cursor })}`),
  createCost: (c: CostInput) => call<CostEntry>("POST", "/finance/costs", c),
  updateCost: (id: string, c: CostInput) => call<CostEntry>("PUT", `/finance/costs/${q(id)}`, c),
  /** Chiude un ordine che non riceverà altre fatture, o lo riapre. */
  setOrderClosed: (id: string, closed: boolean) => call<CostEntry>("PUT", `/finance/costs/${q(id)}/closed`, { closed }),
  works: (fiscal_year?: string, element?: string) =>
    call<YearMoney>("GET", `/finance/works${queryString({ fiscal_year, element })}`),
  deleteCost: (id: string) => call<void>("DELETE", `/finance/costs/${q(id)}`),
  workLogs: (element?: string) => call<{ items: WorkLog[] }>("GET", `/finance/work-logs${queryString({ element })}`),
  createWorkLog: (w: WorkLogInput) => call<WorkLog>("POST", "/finance/work-logs", w),
  deleteWorkLog: (id: string) => call<void>("DELETE", `/finance/work-logs/${q(id)}`),
  recompute: () => call<{ costed: number; without_rate: number }>("POST", "/finance/work-logs/recompute"),
  recomputePreview: (without_rate?: string) =>
    call<RecostPreview>("GET", `/finance/work-logs/recompute${queryString({ without_rate })}`),
  rates: () => call<{ items: Rate[] }>("GET", "/finance/rates"),
  createRate: (r: RateInput) => call<Rate>("POST", "/finance/rates", r),
  updateRate: (id: string, r: RateInput) => call<Rate>("PATCH", `/finance/rates/${q(id)}`, r),
  deleteRate: (id: string) => call<void>("DELETE", `/finance/rates/${q(id)}`),

  profiles: (target: ImportTarget = "cost_entries") =>
    call<{ items: ImportProfile[]; fields: Record<string, string> }>(
      "GET",
      `/finance/import-profiles?target=${target}`,
    ),
  saveProfile: (id: string | null, name: string, mapping: ImportMapping, target: ImportTarget = "cost_entries") =>
    id
      ? call<ImportProfile>("PUT", `/finance/import-profiles/${q(id)}`, { name, mapping })
      : call<ImportProfile>("POST", "/finance/import-profiles", { name, mapping, target }),
  deleteProfile: (id: string) => call<void>("DELETE", `/finance/import-profiles/${q(id)}`),
  imports: (target: ImportTarget = "cost_entries") =>
    call<{ items: ImportRun[] }>("GET", `/finance/imports?target=${target}`),
  importRun: (id: string) => call<ImportRun>("GET", `/finance/imports/${q(id)}`),
  previewImport: (i: { profile_id?: string; mapping?: ImportMapping; file_name: string; csv: string }) =>
    call<ImportRun>("POST", "/finance/imports", i),
  /** Le righe di un foglio Excel, senza salvarle. */
  readSheet: (file: File) => {
    const body = new FormData();
    body.append("file", file);
    return call<{ rows: string[][] }>("POST", "/finance/imports/sheet", body);
  },
  confirmImport: (id: string, csv: string, skip_errors: boolean) =>
    call<ImportRun>("POST", `/finance/imports/${q(id)}/confirm`, { csv, skip_errors }),
  rollbackImport: (id: string) => call<ImportRun>("POST", `/finance/imports/${q(id)}/rollback`),
};
