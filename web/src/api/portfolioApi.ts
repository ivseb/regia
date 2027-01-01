import { q, call, queryString } from "../http";
import {
  type Scorecard,
  type Evaluation,
  type Vote,
  type ScoreResult,
  type Ranking,
  type Cabina,
  type SavedSimulation,
  type PortfolioScenario,
  type PortfolioSettings,
} from "./portfolioTypes";
import { type AreasMoney } from "./rankingTypes";
import { type MeetingPackage, type MinutesResult } from "./meetingTypes";
import { scopeHeader } from "../lib/scopeContext";
import {
  type GovBody,
  type BodyInput,
  type BodyMerge,
  type BodyUsage,
  type MeetingSummary,
  type MeetingDetail,
  type MeetingInput,
  type MeetingStatus,
  type CommitteeProposals,
} from "./governanceTypes";

const mp = (id: string) => `/governance/meetings/${q(id)}`;

export const portfolioApi = {
  scorecards: () => call<{ items: Scorecard[] }>("GET", "/scorecards"),
  scorecard: (key: string) => call<Scorecard>("GET", `/scorecards/${q(key)}`),
  saveScorecardDraft: (key: string, definition: unknown, notes = "") =>
    call<Scorecard>("PUT", `/scorecards/${q(key)}/draft`, { definition, notes }),
  discardScorecardDraft: (key: string) => call<void>("DELETE", `/scorecards/${q(key)}/draft`),
  publishScorecard: (key: string, notes = "") => call<Scorecard>("POST", `/scorecards/${q(key)}/publish`, { notes }),
  evaluation: (ref: string) => call<Evaluation>("GET", `/demand/requests/${q(ref)}/evaluation`),
  score: (ref: string, version_id: string, values: Record<string, Vote>, comment: string) =>
    call<ScoreResult>("POST", `/demand/requests/${q(ref)}/evaluation`, { version_id, values, comment }),
  ranking: () => call<Ranking>("GET", "/portfolio/ranking"),
  /** Graduatoria ristretta a un'area (e a un periodo): il budget è il residuo del suo stanziamento. */
  rankingFor: (unit?: string, period?: string) =>
    call<Ranking>("GET", `/portfolio/ranking${queryString({ unit, period })}`),
  /** Il budget delle aree in sola lettura, per chi governa il portafoglio o segue la finanza. */
  areas: (period?: string) => call<AreasMoney>("GET", `/portfolio/areas${queryString({ period })}`),
  cabina: (unit?: string, period?: string, budgetCents?: number | null) =>
    call<Cabina>(
      "GET",
      `/portfolio/control-room${queryString({ unit, period, budget_cents: budgetCents != null ? String(budgetCents) : undefined })}`,
    ),
  saveScenario: (s: {
    simulation?: SavedSimulation;
    name: string;
    cut: number;
    budget_cents: number | null;
    item_keys: string[];
  }) => call<PortfolioScenario>("POST", "/portfolio/scenarios", s),
  deleteScenario: (id: string) => call<void>("DELETE", `/portfolio/scenarios/${q(id)}`),
  sessionPackage: (id: string) => call<MeetingPackage>("GET", `/portfolio/meetings/${q(id)}/pack`),
  generateMinutes: (id: string, space?: string) =>
    call<MinutesResult>("POST", `/portfolio/meetings/${q(id)}/minutes`, { space: space ?? "" }),
  rankingCsvUrl: (budgetCents?: number | null, unit?: string, period?: string) =>
    `/api/v1/portfolio/ranking.csv${queryString({ budget_cents: budgetCents != null ? String(budgetCents) : undefined, unit, period, scope_id: scopeHeader() })}`,
  /** La posizione è quella letta nella graduatoria ristretta all'area e al periodo indicati (nessuno = tutta). */
  move: (ref: string, position: number | null, reason: string, unit?: string, period?: string) =>
    call<Ranking>("PUT", `/portfolio/ranking/${q(ref)}${queryString({ unit, period })}`, { position, reason }),
  updateSettings: (s: Partial<Omit<PortfolioSettings, "updated_at" | "updated_by">> & { clear_budget?: boolean }) =>
    call<PortfolioSettings>("PUT", "/portfolio/settings", s),

  bodies: () =>
    call<{ items: GovBody[]; kinds: Record<string, string>; groups: { id: string; name: string; members: number }[] }>(
      "GET",
      "/governance/bodies",
    ),
  /** Anche gli organi archiviati (per ripristinarli). */
  bodiesAll: () =>
    call<{ items: GovBody[]; kinds: Record<string, string>; groups: { id: string; name: string; members: number }[] }>(
      "GET",
      "/governance/bodies?archived=true",
    ),
  createBody: (b: BodyInput) => call<GovBody>("POST", "/governance/bodies", b),
  updateBody: (id: string, b: Partial<BodyInput>) => call<GovBody>("PATCH", `/governance/bodies/${q(id)}`, b),
  /** «Riunisci questi organi»: con preview = true dice solo cosa si sposta. */
  mergeBodies: (from: string, into: string, preview: boolean) =>
    call<BodyMerge>("POST", `/governance/bodies/${q(from)}/merge`, { into, preview }),
  /** Dove interviene l'organo: le regole di «Chi approva» che lo nominano. */
  bodyUsage: (id: string) => call<BodyUsage>("GET", `/governance/bodies/${q(id)}/usage`),
  meetings: (from?: string, to?: string) =>
    call<{ items: MeetingSummary[] }>("GET", `/governance/meetings?from=${from ?? ""}&to=${to ?? ""}`),
  meeting: (id: string) => call<MeetingDetail>("GET", mp(id)),
  createMeeting: (m: MeetingInput) => call<MeetingDetail>("POST", "/governance/meetings", m),
  updateMeeting: (id: string, m: MeetingInput) => call<MeetingDetail>("PATCH", mp(id), m),
  meetingStatus: (id: string, status: MeetingStatus) => call<MeetingDetail>("POST", `${mp(id)}/status`, { status }),
  addItem: (id: string, element: string) => call<MeetingDetail>("POST", `${mp(id)}/items`, { element }),
  removeItem: (id: string, element: string, reason: string) =>
    call<MeetingDetail>("DELETE", `${mp(id)}/items/${q(element)}`, { reason }),
  attendance: (id: string, attendance: { member_id: string; present: boolean }[]) =>
    call<MeetingDetail>("PUT", `${mp(id)}/attendance`, { attendance }),
  decide: (id: string, element: string, decision: string, note?: string, conditions?: string) =>
    call<MeetingDetail>("POST", `${mp(id)}/items/${q(element)}/decision`, { decision, note, conditions }),
  saveMinutes: (id: string, text: string, based_at: string | null) =>
    call<MeetingDetail>("PUT", `${mp(id)}/minutes`, { text, based_at }),
  // «Proponi al comitato».
  proposals: (ref: string) => call<CommitteeProposals>("GET", `/governance/requests/${q(ref)}/proposals`),
  propose: (ref: string, body_id: string, ask: string) =>
    call<CommitteeProposals>("POST", `/governance/requests/${q(ref)}/proposals`, { body_id, ask }),
  addProposal: (id: string, meeting_id?: string) =>
    call<MeetingDetail>("POST", `/governance/proposals/${q(id)}/add`, { meeting_id: meeting_id ?? "" }),
  withdrawProposal: (id: string) => call<CommitteeProposals>("POST", `/governance/proposals/${q(id)}/withdraw`),
  declineProposal: (id: string, note: string) =>
    call<{ ok: boolean }>("POST", `/governance/proposals/${q(id)}/decline`, { note }),
  approveMinutes: (id: string) => call<MeetingDetail>("POST", `${mp(id)}/minutes/approve`),
};
