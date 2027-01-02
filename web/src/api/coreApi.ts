import { readMe } from "./authApi";
import { call, q, queryString } from "../http";
import { type Me } from "./sessionTypes";
import { type TypeInfo, type Element, type DemandColumn, type ElementDetail, type DemandView } from "./elementTypes";
import { type Activity, type NewRequest, type InboxItem, type Member, type OrgUnit } from "./requestTypes";
import {
  type Team,
  type Asset,
  type Application,
  type ApplicationInput,
  type ImportReport,
  type Analysis,
  type Impact,
} from "./architectureTypes";
import { type ImpactInput, type Plan, type PlanChange, type RequestWindow, type TeamLoad } from "./planningTypes";
import {
  type ProcessInfo,
  type Definition,
  type Problem,
  type PublishOptions,
  type PublishPreview,
  type Guide,
  type GuideInput,
  type MigrationPlan,
  type ConditionCheck,
} from "./processTypes";

export const api = {
  me: readMe,
  login: (email: string, password: string) => call<Me>("POST", "/auth/login", { email, password }),
  logout: () => call<void>("POST", "/auth/logout"),
  switchTenant: (tenant_id: string) => call<Me>("POST", "/me/tenant", { tenant_id }),

  type: (key: string) => call<TypeInfo>("GET", `/types/${q(key)}`),
  search: (
    query: string,
    cursor?: string,
    limit?: number,
    opts: { demand?: boolean; documents?: boolean; changes?: boolean; program?: string } = {},
  ) =>
    call<{
      review?: string[];
      documents?: Record<string, { current: number; approved: number | null; controlled: boolean }>;
      items: Element[];
      next?: string;
      labels?: Record<string, { label: string; key?: string; type?: string }>;
      demand?: Record<string, DemandColumn>;
    }>(
      "GET",
      `/elements?q=${q(query)}${opts.program ? "&program=" + q(opts.program) : ""}${cursor ? `&cursor=${q(cursor)}` : ""}${limit ? `&limit=${limit}` : ""}${opts.demand ? "&demand=1" : ""}${opts.documents ? "&documents=1" : ""}${opts.changes ? "&changes=1" : ""}`,
    ).then((r) => ({
      ...r,
      items: r.demand ? r.items.map((el) => (r.demand![el.id] ? { ...el, demand: r.demand![el.id] } : el)) : r.items,
    })),
  element: (ref: string) => call<ElementDetail>("GET", `/elements/${q(ref)}`),
  /** override: chi amministra scavalca d'ufficio i controlli non superati, con la motivazione in comment. */
  transition: (id: string, to: string, comment?: string, override?: boolean) =>
    call<Element>("POST", `/elements/${id}/transitions`, override ? { to, comment, override } : { to, comment }),
  /** Le ultime voci della storia, dalla più vecchia; `previous`, se c'è, si passa in before per quelle prima. */
  activity: (id: string, before?: number) =>
    call<{ items: Activity[]; previous?: number }>(
      "GET",
      `/elements/${id}/activity${before ? `?before=${before}` : ""}`,
    ),

  createRequest: (r: NewRequest) => call<Element>("POST", "/demand/requests", r),
  /** requesting_unit_id e budget_period_id: "" li toglie. */
  updateDemand: (
    id: string,
    d: Partial<
      Pick<
        DemandView,
        | "estimate_low_cents"
        | "estimate_high_cents"
        | "estimate_effort_days"
        | "requesting_unit_id"
        | "budget_period_id"
      >
    >,
  ) => call<void>("PATCH", `/demand/requests/${id}`, d),

  changeInbox: () => call<{ items: InboxItem[] }>("GET", "/approvals/inbox?type=change"),
  inbox: () => call<{ items: InboxItem[] }>("GET", "/approvals/inbox"),
  decide: (stepId: string, decision: string, comment?: string, conditions?: string) =>
    call<void>("POST", `/approvals/steps/${stepId}/decision`, { decision, comment, conditions }),

  members: () => call<{ items: Member[] }>("GET", "/members"),

  teams: () => call<{ items: Team[] }>("GET", "/teams"),
  /** board_key vuota = proposta dal nome; board_model vuoto = una colonna per fase (scrum, kanban, supporto). */
  createTeam: (name: string, lead_id?: string, board?: { board_key?: string; board_model?: string }) =>
    call<{ id: string }>("POST", "/teams", { name, lead_id, ...board }),
  updateTeam: (id: string, name: string, lead_id?: string) => call<void>("PATCH", `/teams/${id}`, { name, lead_id }),
  assets: () => call<{ items: Asset[] }>("GET", "/architecture/assets"),
  createAsset: (a: { name: string; description?: string; kind?: string; owner_unit_id?: string }) =>
    call<{ id: string }>("POST", "/architecture/assets", a),
  updateAsset: (id: string, change: { kind?: string; owner_unit_id?: string }) =>
    call<void>("PATCH", `/architecture/assets/${id}`, change),
  addComponent: (assetId: string, application_id: string, relation: string) =>
    call<void>("POST", `/architecture/assets/${assetId}/components`, { application_id, relation }),
  removeComponent: (assetId: string, appId: string) =>
    call<void>("DELETE", `/architecture/assets/${assetId}/components/${appId}`),
  applications: (search = "", offset = 0, limit = 0) =>
    call<{ items: Application[]; more?: boolean }>(
      "GET",
      `/architecture/applications?q=${q(search)}` + (limit ? "&limit=" + limit + "&offset=" + offset : ""),
    ),
  /** Le applicazioni per la pagina che le elenca: il testo cerca anche in che cosa fanno e nel team. */
  applicationsCatalog: (search: string, page: number, size = 25) =>
    call<{ items: Application[]; more?: boolean }>(
      "GET",
      `/architecture/applications${queryString({ q: search, details: true, limit: size, offset: page * size })}`,
    ),
  updateApplication: (id: string, in_: ApplicationInput) =>
    call<Application>("PATCH", `/architecture/applications/${q(id)}`, in_),
  createApplication: (
    a: Partial<Omit<Application, "id" | "key" | "state" | "state_category" | "team" | "assets">> & { unit_id?: string },
  ) => call<Application>("POST", "/architecture/applications", a),
  importApplications: (csv: string, dryRun: boolean) =>
    call<ImportReport>("POST", `/architecture/applications/import${dryRun ? "?dry_run=true" : ""}`, { csv }),
  analysis: (ref: string) => call<Analysis>("GET", `/demand/requests/${q(ref)}/analysis`),
  citeAsset: (ref: string, asset_id: string) => call<void>("POST", `/demand/requests/${q(ref)}/assets`, { asset_id }),
  unciteAsset: (ref: string, assetId: string) => call<void>("DELETE", `/demand/requests/${q(ref)}/assets/${assetId}`),
  createImpact: (ref: string, i: ImpactInput) => call<Impact>("POST", `/demand/requests/${q(ref)}/impacts`, i),
  updateImpact: (id: string, i: ImpactInput) => call<Impact>("PATCH", `/impacts/${id}`, i),
  /** Ordine di priorità delle aree toccate: gli id nell'ordine voluto; torna l'analisi aggiornata. */
  reorderImpacts: (ref: string, ids: string[]) =>
    call<Analysis>("PUT", `/demand/requests/${q(ref)}/impacts/order`, { ids }),

  plan: (ref: string) => call<Plan>("GET", `/demand/requests/${q(ref)}/plan`),
  autoPlan: (ref: string, replan: boolean) =>
    call<{ changes: PlanChange[] }>("POST", `/demand/requests/${q(ref)}/plan/auto`, { replan }),
  scheduleImpact: (id: string, start: string, end: string) =>
    call<{ changes: PlanChange[] }>("PUT", `/impacts/${id}/schedule`, { start, end, cascade: true }),
  shiftRequest: (ref: string, start: string, end: string) =>
    call<{ changes: PlanChange[] }>("PUT", `/demand/requests/${q(ref)}/schedule`, { start, end }),
  roadmap: (closed = false) =>
    call<{ items: RequestWindow[] }>("GET", `/demand/roadmap${closed ? "?closed=true" : ""}`),
  teamLoad: (from: string, to: string) => call<{ items: TeamLoad[] }>("GET", `/teams/load?from=${from}&to=${to}`),

  processes: () => call<{ items: ProcessInfo[]; checks: string[] }>("GET", "/processes"),
  process: (ref: string) => call<ProcessInfo>("GET", `/processes/${q(ref)}`),
  processVersion: (ref: string, n: number) => call<Definition>("GET", `/processes/${q(ref)}/versions/${n}`),
  updateProcess: (
    ref: string,
    p: { name?: string; description?: string; priority?: number; applies_when?: string; archived?: boolean },
  ) => call<ProcessInfo>("PATCH", `/processes/${q(ref)}`, p),
  saveDraft: (ref: string, definition: unknown, notes: string) =>
    call<ProcessInfo>("PUT", `/processes/${q(ref)}/draft`, { definition, notes }),
  /** «Riporta la vN in bozza»: copia la versione nella bozza (replace: sostituisce una bozza già aperta). */
  restoreVersion: (ref: string, n: number, replace: boolean) =>
    call<ProcessInfo>("POST", `/processes/${q(ref)}/versions/${n}/restore`, { replace }),
  discardDraft: (ref: string) => call<void>("DELETE", `/processes/${q(ref)}/draft`),
  publish: (ref: string, notes: string) =>
    call<{ process: ProcessInfo; problems: Problem[] }>("POST", `/processes/${q(ref)}/publish`, { notes }),
  publishWith: (ref: string, o: PublishOptions) =>
    call<{ process: ProcessInfo; problems: Problem[] }>("POST", `/processes/${q(ref)}/publish`, o),
  previewPublish: (ref: string, o: PublishOptions) =>
    call<PublishPreview>("POST", `/processes/${q(ref)}/publish/preview`, o),
  setInForce: (ref: string, n: number, body: { effective_from?: string; effective_to?: string }) =>
    call<ProcessInfo>("PATCH", `/processes/${q(ref)}/versions/${n}/effective`, body),
  guides: (ref: string) => call<{ items: Guide[] }>("GET", `/processes/${q(ref)}/guides`),
  addGuide: (ref: string, g: GuideInput) => call<Guide>("POST", `/processes/${q(ref)}/guides`, g),
  updateGuide: (ref: string, id: string, g: GuideInput) =>
    call<Guide>("PATCH", `/processes/${q(ref)}/guides/${q(id)}`, g),
  removeGuide: (ref: string, id: string) => call<void>("DELETE", `/processes/${q(ref)}/guides/${q(id)}`),
  importProcess: (bundle: unknown, publish: boolean) =>
    call<{ process: ProcessInfo; problems: Problem[] }>(
      "POST",
      `/processes/import${publish ? "?publish=true" : ""}`,
      bundle,
    ),
  exportUrl: (ref: string, version?: number) =>
    `/api/v1/processes/${q(ref)}/export${version ? `?version=${version}` : ""}`,
  previewMigration: (ref: string, phase_map: Record<string, string>) =>
    call<MigrationPlan>("POST", `/processes/${q(ref)}/migration/preview`, { phase_map }),
  migrate: (ref: string, phase_map: Record<string, string>) =>
    call<MigrationPlan>("POST", `/processes/${q(ref)}/migration`, { phase_map }),
  checkCondition: (condition: string, element?: string) =>
    call<ConditionCheck>("POST", "/conditions/check", { condition, element }),
  orgUnits: () => call<{ items: OrgUnit[] }>("GET", "/org-units"),
};
