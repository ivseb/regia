// Sintesi di scheda: ogni scheda si apre sulla sintesi giusta.
// - RequestSummaryTab: la richiesta «decisione prima», con i numeri della graduatoria, del budget gerarchico,
//   delle valutazioni e dei requisiti, e cosa manca e a chi tocca;
// - Application360: la vista unica dell'applicazione, con ciò che richiede azione in cima e un riquadro per
//   area che porta al dettaglio.
// Una richiesta sola per sintesi (summaryApi.ts): i numeri vengono dalle funzioni delle pagine che li mostrano.
import { environmentName } from "../../components/environments";
import { lazy, Suspense, type ReactNode } from "react";
import { Link } from "@tanstack/react-router";
import { useQuery } from "@tanstack/react-query";
import type { ElementDetail } from "../../api";
import {
  tabApi,
  type App360,
  type App360Node,
  type RequestSummary,
  type SummaryAction,
  type SumRisk,
} from "../../api/summaryApi";
import { Criticality, ErrorNote, Loading, SectionTitle, ago, date, euro, euroRange } from "../../components/ui";
import { periodLabel } from "./quarters";
import { dataText } from "../ea/ApplicationData";
import { lookup, tr } from "../../i18n/core";
import { useT } from "../../i18n/react";
import { fmtNumber } from "../../i18n/format";
import { RemedyButton, announceRemedy, remedyLabel, remedyTab } from "../../components/Remedy";
import { BudgetCheckBlock, DecisionNumbers } from "../budget/SummaryBudget";
import { OpenConditions } from "../committees/OpenConditions";
import { sentence, withoutBlocked } from "../../lib/block";
import { Collapsible } from "../../components/Collapsible";

// «È nato il progetto»: il modulo dei progetti si carica a parte.
const RequestProjectBanner = lazy(() =>
  import("../projects/RequestProject").then((m) => ({ default: m.RequestProjectBanner })),
);
// Il blocco «Continuità» dell'applicazione, con il suo modulo.
const ContinuityBlock = lazy(() =>
  import("../continuity/ContinuityBlock").then((m) => ({ default: m.ContinuityBlock })),
);
// Fornitore delegato a cui è affidata l'applicazione (fornitori/AssignedTo.tsx).
const AssignedTo = lazy(() => import("../suppliers/AssignedTo").then((m) => ({ default: m.AssignedTo })));

/** Il TabKey di ElementPage che questa sintesi sa aprire (dichiarato qui per non importare la pagina). */
export type SummaryTab = "details" | "analysis" | "assessments" | "requirements" | "approvals" | "production" | "gate";

const link = "inline-flex min-h-[44px] items-center text-accent underline md:min-h-0";
const keyCls = "font-mono text-[11.5px] font-medium text-accent";

// ---------------------------------------------------------------------
// Pezzi comuni

function Block({
  title,
  aside,
  attention,
  children,
}: {
  title: string;
  aside?: ReactNode;
  attention?: boolean;
  children: ReactNode;
}) {
  return (
    <section className="flex min-w-0 flex-col gap-2" aria-label={title}>
      <SectionTitle aside={aside}>
        {attention && <span aria-hidden="true" className="mr-1.5 inline-block size-1.5 bg-flag align-middle" />}
        {title}
      </SectionTitle>
      {children}
    </section>
  );
}

/** «I numeri per decidere»: in vista quando c'è una decisione da prendere, altrimenti chiuso con il titolo. */
function NumbersBlock({ title, inView, children }: { title: string; inView: boolean; children: ReactNode }) {
  if (inView) return <Block title={title}>{children}</Block>;
  return (
    <Collapsible title={title} testId="numeri-per-decidere">
      {children}
    </Collapsible>
  );
}

function Stat({
  label,
  value,
  tone,
  children,
}: {
  label: string;
  value: ReactNode;
  tone?: "ok" | "flag" | "danger";
  children?: ReactNode;
}) {
  const cls = tone === "ok" ? "text-ok" : tone === "flag" ? "text-flag" : tone === "danger" ? "text-danger" : "";
  return (
    <div className="flex min-w-0 flex-col gap-0.5">
      <dt className="label">{label}</dt>
      <dd className={`m-0 text-[18px] leading-tight font-bold tabular ${cls}`}>{value}</dd>
      {children && <dd className="m-0 flex flex-col text-[12.5px] text-muted">{children}</dd>}
    </div>
  );
}

export function actionText(a: SummaryAction): string {
  // Un blocco che nomina già la fase d'arrivo arriva senza il nome del passaggio: si legge da solo.
  if (a.kind === "blocked" && !a.step) return sentence(a.detail ?? "");
  return (
    lookup(`summary.action.${a.kind}`, {
      count: a.count ?? 0,
      detail: a.detail ?? "",
      who: a.who ?? "",
      step: a.step ?? a.who ?? "",
      amount: euro(a.count ?? 0),
    }) ?? a.kind
  );
}

/** Il pulsante di un blocco: porta dove si rimedia, nella scheda giusta o fuori (budget, ruoli). */
export function RemedyOpen({
  a,
  elementKey,
  onTab,
}: {
  a: SummaryAction;
  elementKey: string;
  onTab: (t: SummaryTab) => void;
}) {
  const t = useT();
  const r = a.remedy;
  if (!r) return <ToTab tab={a.tab} onTab={onTab} />;
  const tab = remedyTab(r);
  if (!tab) return <RemedyButton remedy={r} elementKey={elementKey} className="btn" />;
  return (
    <button
      type="button"
      className="btn"
      onClick={() => {
        onTab(tab as SummaryTab);
        announceRemedy(r);
      }}
    >
      {remedyLabel(r, t)}
    </button>
  );
}

/** Elenco di cosa manca: ogni riga dice che cosa, a chi tocca e porta dove si risolve. */
function Actions({
  items,
  open,
  empty,
  label,
}: {
  items: SummaryAction[];
  open: (a: SummaryAction) => ReactNode;
  empty: string;
  label: string;
}) {
  const t = useT();
  if (items.length === 0)
    return empty === "" ? null : (
      <p className="m-0 flex items-center gap-2" role="status">
        <span aria-hidden="true" className="text-ok">
          ✓
        </span>
        {empty}
      </p>
    );
  return (
    <ul aria-label={label} className="m-0 flex list-none flex-col p-0">
      {items.map((a, i) => (
        <li
          key={`${a.kind}-${i}`}
          className="grid grid-cols-[auto_minmax(0,1fr)_auto] items-center gap-x-3 border-b border-hair py-1.5"
        >
          <span aria-hidden="true" className={`size-2 ${a.mine ? "bg-accent" : "border border-flag"}`} />
          <span className="flex min-w-0 flex-col">
            <span className="break-words">{actionText(a)}</span>
            {(a.who && a.kind !== "blocked") || a.mine ? (
              <span className="text-[12.5px] text-muted">
                {a.mine ? t("summary.mine") : t("summary.who", { who: a.who ?? "" })}
              </span>
            ) : null}
          </span>
          {open(a)}
        </li>
      ))}
    </ul>
  );
}

function ToTab({ tab, onTab, primary }: { tab?: string; onTab: (t: SummaryTab) => void; primary?: boolean }) {
  const t = useT();
  if (!tab) return <span />;
  return (
    <button type="button" className={`btn ${primary ? "btn-primary" : ""}`} onClick={() => onTab(tab as SummaryTab)}>
      {t("summary.open")}
    </button>
  );
}

/** La chiave di un collegato in breve: un collegamento, o solo il testo se chi guarda non può aprirlo. */
function BriefKey({ k, noAccess }: { k: string; noAccess?: boolean }) {
  const t = useT();
  if (noAccess)
    return (
      <span className={`${keyCls} text-muted`} aria-label={t("reads.link.noAccessAria", { key: k })}>
        {k}
      </span>
    );
  return (
    <Link to="/e/$key" params={{ key: k }} className={`${keyCls} no-underline`}>
      {k}
    </Link>
  );
}

function RiskList({ items, empty }: { items: SumRisk[]; empty: string }) {
  const t = useT();
  if (items.length === 0) return <p className="m-0 text-muted">{empty}</p>;
  return (
    <ul className="m-0 flex list-none flex-col p-0">
      {items.map((r) => (
        <li key={r.key} className="flex flex-wrap items-baseline gap-x-2 border-b border-hair py-1.5">
          <BriefKey k={r.key} noAccess={r.no_access} />
          <span className="min-w-0 flex-[1_1_10rem] break-words">{r.title}</span>
          <span className="text-[12.5px] text-muted">
            {r.phase}
            {r.band && (
              <>
                {" "}
                · <span className={r.over_appetite ? "font-semibold text-danger" : ""}>{r.band}</span>
              </>
            )}
            {r.over_appetite && <> · {t("summary.req.riskOver")}</>}
            {r.via && <> · {t("summary.req.riskVia", { key: r.via })}</>}
            {r.no_access && <> · {t("reads.link.noAccess")}</>}
          </span>
        </li>
      ))}
    </ul>
  );
}

// ---------------------------------------------------------------------
// Richiesta «decisione prima»

export function RequestSummaryTab({ detail, onTab }: { detail: ElementDetail; onTab: (t: SummaryTab) => void }) {
  const key = detail.element.key || detail.element.id;
  const q = useQuery({ queryKey: ["element", key, "summary"], queryFn: () => tabApi.request(key) });
  if (q.isPending) return <Loading className="text-muted" />;
  if (!q.data) return <ErrorNote error={q.error} />;
  return <RequestSummaryBody detail={detail} s={q.data} onTab={onTab} />;
}

function RequestSummaryBody({
  detail,
  s,
  onTab,
}: {
  detail: ElementDetail;
  s: RequestSummary;
  onTab: (t: SummaryTab) => void;
}) {
  const t = useT();
  const d = detail.demand;
  const rank = s.rank;
  const evaluated = s.score?.value != null;
  const area = rank?.area;
  const decision = s.decision;
  const stageName = (st: string) => lookup(`work.reviews.stage${st.charAt(0).toUpperCase()}${st.slice(1)}`) ?? st;
  const missing = withoutBlocked(s.missing.filter((a) => a.kind !== "decision"));
  // I riquadri senza niente dentro («Nessun…») si raccolgono in una riga sola in fondo.
  const noReviews = !!s.reviews && s.reviews.items.length === 0;
  const noReqs = !!s.requirements && s.requirements.total === 0;
  const noRisks = s.risks.length === 0;
  const emptyBlocks = [
    noReviews && t("summary.emptyState.reviews"),
    noReqs && t("summary.emptyState.requirements"),
    noRisks && t("summary.emptyState.risks"),
  ].filter(Boolean) as string[];
  return (
    <div className="flex min-w-0 flex-col gap-6" aria-label={t("summary.req.label")}>
      <Suspense fallback={null}>
        <RequestProjectBanner refKey={detail.element.key || detail.element.id} summary />
      </Suspense>
      {decision && (
        <section
          aria-label={t("summary.req.decision")}
          className="flex max-w-3xl flex-wrap items-center gap-x-4 gap-y-2 border-l-[3px] border-accent bg-sel/40 px-3 py-2"
        >
          <span className="flex min-w-0 flex-1 flex-col">
            <span className="font-semibold">{t("summary.req.decision")}</span>
            <span className="text-[12.5px] text-muted">
              {decision.amount_cents
                ? t("summary.req.decisionLine", { stage: decision.stage, amount: euro(decision.amount_cents) })
                : t("summary.req.decisionStage", { stage: decision.stage })}
              {" · "}
              {t("summary.req.decisionProgress", { done: decision.steps_done + 1, all: decision.steps_all })}
            </span>
            {decision.waiting.length > 0 && (
              <span className="text-[12.5px] text-muted">
                {t("summary.req.decisionWaiting", { who: decision.waiting.join(", ") })}
              </span>
            )}
            <DecisionNumbers d={decision} />
          </span>
          <button
            type="button"
            className={`btn touch-44 ${decision.can_decide ? "btn-primary" : ""}`}
            onClick={() => onTab("approvals")}
          >
            {decision.can_decide ? t("summary.req.decide") : t("summary.req.openDecision")}
          </button>
        </section>
      )}

      <OpenConditions refKey={detail.element.key || detail.element.id} />

      {s.budget?.warning && (
        <p
          role="note"
          className="m-0 max-w-3xl border-l-[3px] border-flag bg-sel/40 px-3 py-2"
          data-testid="budget-non-approvato"
        >
          <span className="font-semibold">{t("budgetCheck.warning")}</span>{" "}
          <span className="text-[12.5px]">
            {t(
              `budgetCheck.warningState.${s.budget.state === "draft" || s.budget.state === "submitted" ? s.budget.state : "none"}`,
            )}
          </span>
        </p>
      )}

      <Block title={t("summary.req.missing")}>
        {/* I passaggi bloccati si leggono in cima, sotto i pulsanti e con il rimedio: qui solo un rimando. */}
        {missing.blocked && <p className="m-0 text-[13px]">{t("summary.req.blockedTop")}</p>}
        <Actions
          items={missing.rest}
          empty={missing.blocked ? "" : t("summary.req.missingNone")}
          label={t("summary.req.missing")}
          open={(a) =>
            a.remedy ? (
              <RemedyOpen a={a} elementKey={detail.element.key || detail.element.id} onTab={onTab} />
            ) : (
              <ToTab tab={a.tab} onTab={onTab} />
            )
          }
        />
      </Block>

      <NumbersBlock title={t("summary.req.numbers")} inView={!!decision}>
        <dl className="m-0 grid grid-cols-2 gap-x-4 gap-y-4 lg:grid-cols-4">
          <Stat
            label={t("summary.req.score")}
            value={
              s.score?.value != null
                ? fmtNumber(s.score.value, { maximumFractionDigits: 1 })
                : t("summary.req.scoreNone")
            }
            tone={s.score?.value == null ? "flag" : undefined}
          >
            {s.score?.version != null && <span>{t("summary.req.scoreVersion", { version: s.score.version })}</span>}
            {s.score?.stale && <span className="text-flag">{t("summary.req.scoreStale")}</span>}
          </Stat>
          <Stat
            label={t("summary.req.rank")}
            value={
              evaluated
                ? rank?.in_ranking
                  ? t("summary.req.rankOf", { position: rank.position, total: rank.total })
                  : t("summary.req.rankOut")
                : t("summary.vista.rankAfterEval")
            }
            tone={evaluated && rank?.in_ranking && rank.funded === false ? "flag" : undefined}
          >
            {/* Finché la richiesta non è valutata (nessun punteggio) non ha una posizione che valga: niente «8 di 8, sotto la linea». */}
            {evaluated && rank?.in_ranking && rank.funded != null && (
              <span className={rank.funded ? "text-ok" : "text-flag"}>
                {rank.funded ? t("summary.req.rankFunded") : t("summary.req.rankUnfunded")}
              </span>
            )}
            {evaluated && rank?.in_ranking && rank.funded == null && <span>{t("summary.req.rankNoBudget")}</span>}
            {evaluated && rank?.in_ranking && rank.budget_cents != null && (
              <span>
                {t("summary.req.rankBudget", {
                  budget: euro(rank.budget_cents),
                  cumulative: euro(rank.cumulative_cents),
                })}
              </span>
            )}
            {evaluated && rank?.pinned && <span>{t("summary.req.rankPinned")}</span>}
          </Stat>
          <Stat
            label={t("summary.req.estimate")}
            value={
              d && (d.estimate_low_cents != null || d.estimate_high_cents != null)
                ? euroRange(d.estimate_low_cents, d.estimate_high_cents)
                : t("summary.req.estimateNone")
            }
            tone={d && d.estimate_low_cents == null && d.estimate_high_cents == null ? "flag" : undefined}
          />
          <Stat
            label={t("summary.req.deadline")}
            value={
              d?.regulatory_deadline
                ? date(d.regulatory_deadline)
                : d?.desired_date
                  ? date(d.desired_date)
                  : t("summary.req.deadlineNone")
            }
            tone={d?.regulatory_deadline ? "flag" : undefined}
          >
            {d?.regulatory_deadline && (
              <span className="text-flag">
                {t("summary.req.deadlineMandatory", { date: date(d.regulatory_deadline) })}
              </span>
            )}
            {d?.desired_date && d.regulatory_deadline && (
              <span>{t("summary.req.deadlineDesired", { date: date(d.desired_date) })}</span>
            )}
            {d?.period_from && d.period_to && (
              <span data-testid="sintesi-periodo">
                {t("summary.req.period", { period: periodLabel(d.period_from, d.period_to, t) })}
              </span>
            )}
          </Stat>
        </dl>
        <div className="flex flex-wrap items-center gap-x-5 gap-y-0 text-[12.5px]">
          {rank?.in_ranking && (
            <Link to="/control-room" className={link}>
              {t("summary.req.openRanking")}
            </Link>
          )}
          {s.days_in_stage != null && (
            <span className="text-muted">{t("summary.req.stageDays", { count: s.days_in_stage })}</span>
          )}
        </div>
        {rank?.in_ranking && (
          <div className="flex max-w-3xl flex-col gap-0.5 border-t border-hair pt-2" aria-label={t("summary.req.area")}>
            <span className="label">{t("summary.req.area")}</span>
            {area ? (
              <>
                <span className="font-semibold">
                  {t("summary.req.areaPos", { unit: area.unit, position: area.position, total: area.total })}
                </span>
                <span className="text-[12.5px] text-muted">
                  {area.period && <>{t("summary.req.areaPeriod", { period: area.period })} · </>}
                  {area.has_allocation
                    ? t("summary.req.areaAlloc", {
                        allocated: euro(area.allocated_cents),
                        residual: euro(area.residual_cents),
                      })
                    : t("summary.req.areaNoAlloc", { unit: area.unit })}
                </span>
                {(() => {
                  // Numeri omogenei: quanto chiede la richiesta, quanto chiede chi la precede e quanto resta nell'area.
                  const a = area as typeof area & {
                    requested_cents?: number | null;
                    before_cents?: number;
                    budget_approved?: boolean;
                  };
                  if (a.has_allocation && a.budget_approved)
                    return (
                      <span className="text-[12.5px] text-ok">
                        {t("budget.plafond.areaApproved", { residual: euro(a.residual_cents) })}
                      </span>
                    );
                  if (a.has_allocation && a.funded === true && a.requested_cents != null)
                    return (
                      <span className="text-[12.5px] text-ok">
                        {t("budget.plafond.areaInside", {
                          requested: euro(a.requested_cents),
                          residual: euro(a.residual_cents),
                        })}
                      </span>
                    );
                  if (a.has_allocation && a.funded === false)
                    return (
                      <span className="text-[12.5px] text-flag">
                        {t("budget.plafond.areaOutside", {
                          before: euro(a.before_cents ?? 0),
                          residual: euro(a.residual_cents),
                        })}
                      </span>
                    );
                  return a.fits_residual != null ? (
                    <span className={`text-[12.5px] ${a.fits_residual ? "text-ok" : "text-flag"}`}>
                      {a.fits_residual ? t("summary.req.areaFits") : t("summary.req.areaNoFit")}
                    </span>
                  ) : null;
                })()}
                <span className="flex flex-wrap gap-x-5">
                  <Link to="/control-room" search={{ unit: area.unit_id, period: area.period_id }} className={link}>
                    {t("summary.req.openRanking")}
                  </Link>
                  <Link to="/budget" search={{ period: area.period_id }} className={link}>
                    {t("summary.req.openBudget")}
                  </Link>
                </span>
              </>
            ) : (
              <span className="text-[12.5px] text-muted">{t("summary.req.areaNone")}</span>
            )}
          </div>
        )}
      </NumbersBlock>

      {/* senza nessun riquadro la griglia non si disegna (restava uno spazio vuoto sopra la riga «Niente da segnalare»). */}
      <div
        className={`min-w-0 grid-cols-1 gap-6 lg:grid-cols-2 ${(s.reviews && !noReviews) || (s.requirements && !noReqs) || !noRisks || s.impacts > 0 ? "grid" : "hidden"}`}
      >
        {s.reviews && !noReviews && (
          <Block
            title={t("summary.req.reviews")}
            attention={s.reviews.mandatory_open > 0}
            aside={
              <button
                type="button"
                className="text-[12.5px] text-accent underline"
                onClick={() => onTab("assessments")}
              >
                {t("summary.req.reviewsAll")}
              </button>
            }
          >
            {s.reviews.items.length === 0 ? (
              <p className="m-0 text-muted">{t("summary.req.reviewsNone")}</p>
            ) : (
              <ul className="m-0 flex list-none flex-col p-0">
                {s.reviews.items.map((r) => (
                  <li key={r.key} className="flex flex-col border-b border-hair py-1.5">
                    <span className="flex flex-wrap items-baseline gap-x-2">
                      <Link to="/assessments/$key" params={{ key: r.key }} className={`${keyCls} no-underline`}>
                        {r.key}
                      </Link>
                      <span className="min-w-0 flex-[1_1_10rem] break-words">
                        {r.type}
                        {r.impact ? ` · ${r.impact}` : ""}
                      </span>
                    </span>
                    <span className="text-[12.5px] text-muted">
                      {t("summary.req.reviewLine", { team: r.team, stage: stageName(r.stage) })}
                      {r.required_missing > 0 && (
                        <>
                          {" "}
                          ·{" "}
                          <span className="text-flag">
                            {t("summary.req.reviewMissing", { count: r.required_missing })}
                          </span>
                        </>
                      )}
                      {r.late_days > 0 && (
                        <>
                          {" "}
                          · <span className="text-danger">{t("summary.req.reviewLate", { count: r.late_days })}</span>
                        </>
                      )}
                    </span>
                  </li>
                ))}
                {s.reviews.open > s.reviews.items.length && (
                  <li className="py-1.5 text-[12.5px] text-muted">
                    {t("summary.more", { count: s.reviews.open - s.reviews.items.length })}
                  </li>
                )}
              </ul>
            )}
          </Block>
        )}

        {s.requirements && !noReqs && (
          <Block
            title={t("summary.req.requirements")}
            attention={s.requirements.to_accept + s.requirements.open + s.requirements.to_verify > 0}
            aside={
              <button
                type="button"
                className="text-[12.5px] text-accent underline"
                onClick={() => onTab("requirements")}
              >
                {t("summary.req.reqsAll")}
              </button>
            }
          >
            {s.requirements.total === 0 ? (
              <p className="m-0 text-muted">{t("summary.req.reqNone")}</p>
            ) : (
              <>
                <dl className="m-0 grid grid-cols-2 gap-x-4 gap-y-3 sm:grid-cols-4">
                  <Stat
                    label={t("summary.req.reqAccept")}
                    value={s.requirements.to_accept}
                    tone={s.requirements.to_accept > 0 ? "flag" : undefined}
                  />
                  <Stat
                    label={t("summary.req.reqOpen")}
                    value={s.requirements.open}
                    tone={s.requirements.open > 0 ? "flag" : undefined}
                  />
                  <Stat label={t("summary.req.reqVerify")} value={s.requirements.to_verify} />
                  <Stat label={t("summary.req.reqDone")} value={s.requirements.verified} tone="ok" />
                </dl>
                {s.requirements.ready && <p className="m-0 text-ok">{t("summary.req.reqReady")}</p>}
                <ul className="m-0 flex list-none flex-col p-0">
                  {s.requirements.top.map((r) => (
                    <li key={r.key} className="flex flex-wrap items-baseline gap-x-2 border-b border-hair py-1.5">
                      <Link to="/e/$key" params={{ key: r.key }} className={`${keyCls} no-underline`}>
                        {r.key}
                      </Link>
                      <span className="min-w-0 flex-[1_1_10rem] break-words">{r.title}</span>
                      <span className="text-[12.5px] text-muted">
                        {lookup(`summary.req.reqStatus.${r.status}`) ?? r.status}
                      </span>
                    </li>
                  ))}
                </ul>
              </>
            )}
          </Block>
        )}

        {!noRisks && (
          <Block title={t("summary.req.risks")} attention={s.risks.some((r) => r.over_appetite)}>
            <RiskList items={s.risks} empty={t("summary.req.risksNone")} />
          </Block>
        )}

        {s.impacts > 0 && (
          <Block title={detail.project_led ? t("summary.req.areas") : t("summary.req.impactsOpen")}>
            <p className="m-0 flex flex-wrap items-center gap-x-4">
              <span>{t("summary.req.impacts", { count: s.impacts })}</span>
              <button type="button" className="text-accent underline" onClick={() => onTab("analysis")}>
                {t("summary.open")}
              </button>
            </p>
          </Block>
        )}
      </div>
      {s.budget_check && <BudgetCheckBlock check={s.budget_check} refKey={detail.element.key || detail.element.id} />}
      {emptyBlocks.length > 0 && (
        <p className="m-0 border-t border-hair pt-3 text-[12.5px] text-muted" data-testid="riquadri-vuoti">
          {t("summary.emptyLine", { what: emptyBlocks.join(", ") })}
        </p>
      )}
    </div>
  );
}

// ---------------------------------------------------------------------
// Applicazione 360

export function Application360({ detail, onTab }: { detail: ElementDetail; onTab: (t: SummaryTab) => void }) {
  const key = detail.element.key || detail.element.id;
  const q = useQuery({ queryKey: ["element", key, "360"], queryFn: () => tabApi.application(key) });
  if (q.isPending) return <Loading className="text-muted" />;
  if (!q.data) return <ErrorNote error={q.error} />;
  return <Application360Body detail={detail} s={q.data} onTab={onTab} />;
}

function Application360Body({
  detail,
  s,
  onTab,
}: {
  detail: ElementDetail;
  s: App360;
  onTab: (t: SummaryTab) => void;
}) {
  const t = useT();
  const app = detail.application;
  const name = detail.element.title;
  // Dove porta ogni azione: una scheda della stessa pagina o la pagina che la risolve.
  const open = (a: SummaryAction): ReactNode => {
    switch (a.kind) {
      case "vuln_overdue":
      case "vuln_critical":
      case "vuln_kev":
        return (
          <Link to="/devsecops/vulnerabilities" search={{ view: "list", q: name }} className="btn no-underline">
            {t("summary.open")}
          </Link>
        );
      case "pipeline_gap":
        return (
          <Link to="/settings/devsecops/policy" search={{ tab: "adherence" }} className="btn no-underline">
            {t("summary.open")}
          </Link>
        );
      case "incident_open":
        return s.incidents[0] && !s.incidents[0].no_access ? (
          <Link to="/e/$key" params={{ key: s.incidents[0].key }} className="btn no-underline">
            {t("summary.open")}
          </Link>
        ) : (
          <span />
        );
      case "risk_over": {
        const r = s.risks.find((x) => x.over_appetite);
        return r && !r.no_access ? (
          <Link to="/e/$key" params={{ key: r.key }} className="btn no-underline">
            {t("summary.open")}
          </Link>
        ) : (
          <span />
        );
      }
      case "controls_invalid":
      case "compliance_gap":
        return (
          <Link
            to="/compliance"
            search={{ tab: "applications", perimeter: `application:${s.key}` }}
            className="btn no-underline"
          >
            {t("summary.open")}
          </Link>
        );
      default:
        return <ToTab tab={a.tab} onTab={onTab} />;
    }
  };
  const v = s.vulns;
  const vulnAttn = !!v && (v.overdue > 0 || v.critical_open > 0);
  const gateAttn = !!s.gate && (s.gate.failing > 0 || s.gate.overrides_pending > 0);
  const pipeAttn =
    !!s.pipeline && s.pipeline.configured && (s.pipeline.status === "partial" || s.pipeline.status === "out_of_policy");
  const compAttn = !!s.compliance && (s.compliance.controls_invalid > 0 || s.compliance.gaps > 0);
  const relAttn = !!s.releases && (s.releases.services === 0 || s.releases.stale > 0);
  const blocks: { attn: boolean; node: ReactNode }[] = [];
  const add = (attn: boolean, node: ReactNode) => blocks.push({ attn, node });

  // Il software di terze parti ha la sua scheda («Software di terze parti»): questi numeri la duplicano.
  if (v && detail.application?.origin !== "third_party") {
    add(
      vulnAttn,
      <Block
        key="vulns"
        title={t("summary.app.vulns")}
        attention={vulnAttn}
        aside={
          <Link to="/devsecops/vulnerabilities" search={{ view: "list", q: name }} className="text-[12.5px]">
            {t("summary.app.vulnAll")}
          </Link>
        }
      >
        <dl className="m-0 grid grid-cols-2 gap-x-4 gap-y-3 sm:grid-cols-4">
          <Stat label={t("summary.app.vulnOpen")} value={v.open} />
          <Stat label={t("summary.app.vulnOverdue")} value={v.overdue} tone={v.overdue > 0 ? "danger" : undefined} />
          <Stat label={t("summary.app.vulnSoon")} value={v.soon} tone={v.soon > 0 ? "flag" : undefined} />
          <Stat
            label={t("summary.app.vulnCritical")}
            value={v.critical_open}
            tone={v.critical_open > 0 ? "danger" : undefined}
          />
        </dl>
        {v.critical_open > 0 && (
          <p className="m-0 text-[12.5px] text-muted">{t("summary.app.vulnProd", { count: v.critical_prod })}</p>
        )}
        {v.items.length === 0 ? (
          <p className="m-0 text-muted">{t("summary.app.vulnNone")}</p>
        ) : (
          <ul className="m-0 flex list-none flex-col p-0">
            {v.items.map((i) => (
              <li key={i.id} className="flex flex-wrap items-baseline gap-x-2 border-b border-hair py-1.5">
                <Link
                  to="/devsecops/vulnerabilities"
                  search={{ view: "list", q: i.cve }}
                  className={`${keyCls} no-underline`}
                >
                  {i.cve}
                </Link>
                <span className="min-w-0 flex-[1_1_10rem] break-words">{i.package ?? ""}</span>
                <span className="text-[12.5px] text-muted">
                  {lookup(`summary.app.sev.${i.severity}`) ?? i.severity}
                  {i.overdue ? (
                    <>
                      {" "}
                      · <span className="font-semibold text-danger">{t("summary.app.vulnLate")}</span>
                    </>
                  ) : i.days_left != null ? (
                    <> · {t("summary.app.vulnDays", { count: i.days_left })}</>
                  ) : null}
                </span>
              </li>
            ))}
          </ul>
        )}
      </Block>,
    );
  }

  if (s.releases) {
    const r = s.releases;
    add(
      relAttn,
      <Block
        key="releases"
        title={t("summary.app.releases")}
        attention={relAttn}
        aside={
          <button type="button" className="text-[12.5px] text-accent underline" onClick={() => onTab("production")}>
            {t("summary.app.releasesAll")}
          </button>
        }
      >
        {r.latest.length === 0 ? (
          <p className="m-0 text-muted">{t("summary.app.releasesNone")}</p>
        ) : (
          <ul className="m-0 flex list-none flex-col p-0">
            {r.latest.map((x, i) => (
              <li key={`${x.service}-${x.version}-${i}`} className="flex flex-col border-b border-hair py-1.5">
                <span className="break-words">
                  {t("summary.app.releaseLine", {
                    service: x.service,
                    version: x.version,
                    env: environmentName(x.environment),
                  })}
                </span>
                <span className="text-[12.5px] text-muted">
                  {ago(x.at)}
                  {x.request_key && <> · {t("summary.app.releaseRequest", { key: x.request_key })}</>}
                </span>
              </li>
            ))}
          </ul>
        )}
        <p className="m-0 text-[12.5px] text-muted">
          {t("summary.app.releaseServices", { count: r.services })}
          {r.stale > 0 && (
            <>
              {" "}
              · <span className="text-flag">{t("summary.app.releaseStale", { count: r.stale })}</span>
            </>
          )}
          {r.unscanned > 0 && <> · {t("summary.app.releaseUnscanned", { count: r.unscanned })}</>}
        </p>
      </Block>,
    );
  }

  if (s.gate) {
    const g = s.gate;
    add(
      gateAttn,
      <Block
        key="gate"
        title={t("summary.app.gate")}
        attention={gateAttn}
        aside={
          <button type="button" className="text-[12.5px] text-accent underline" onClick={() => onTab("gate")}>
            {t("summary.app.gateAll")}
          </button>
        }
      >
        {g.cells.length === 0 ? (
          <p className="m-0 text-muted">{t("summary.app.gateNone")}</p>
        ) : (
          <ul className="m-0 flex list-none flex-col p-0">
            {g.cells.map((c) => (
              <li key={c.environment} className="flex flex-wrap items-baseline gap-x-2 border-b border-hair py-1.5">
                <span className={`min-w-0 flex-1 ${c.result === "fail" ? "font-semibold text-danger" : ""}`}>
                  {t("summary.app.gateCell", {
                    env: environmentName(c.environment),
                    result: c.result
                      ? (lookup(`summary.app.gateResult.${c.result}`) ?? c.result)
                      : t("summary.app.gateNoDecision"),
                  })}
                </span>
                {c.version && <span className="font-mono text-[11.5px] text-muted">{c.version}</span>}
              </li>
            ))}
          </ul>
        )}
        {g.overrides_pending > 0 && (
          <p className="m-0 text-[12.5px] text-flag">
            {t("summary.app.gateOverrides", { count: g.overrides_pending })}
          </p>
        )}
      </Block>,
    );
  }

  if (s.pipeline) {
    const p = s.pipeline;
    add(
      pipeAttn,
      <Block
        key="pipeline"
        title={t("summary.app.pipeline")}
        attention={pipeAttn}
        aside={
          <Link to="/settings/devsecops/policy" search={{ tab: "adherence" }} className="text-[12.5px]">
            {t("summary.app.pipelineAll")}
          </Link>
        }
      >
        {!p.configured ? (
          <p className="m-0 text-muted">{t("summary.app.pipelineNone")}</p>
        ) : (
          <>
            <p className="m-0">
              <span className={`font-semibold ${p.status === "adherent" ? "text-ok" : "text-flag"}`}>
                {lookup(`summary.app.pipelineStatus.${p.status}`) ?? p.status}
              </span>
              <span className="text-muted"> · {t("summary.app.pipelineClass", { class: p.class })}</span>
            </p>
            {p.missing.length > 0 ? (
              <p className="m-0 text-[12.5px] text-muted">
                {t("summary.app.pipelineMissing", { list: p.missing.join(", ") })}
              </p>
            ) : p.status === "adherent" ? (
              <p className="m-0 text-[12.5px] text-muted">{t("summary.app.pipelineOk")}</p>
            ) : (
              <p className="m-0 text-[12.5px] text-muted">{t("summary.app.pipelineNoRun")}</p>
            )}
          </>
        )}
      </Block>,
    );
  }

  if (s.has_compliance) {
    const c = s.compliance;
    add(
      compAttn,
      <Block
        key="compliance"
        title={t("summary.app.compliance")}
        attention={compAttn}
        aside={
          <Link
            to="/compliance"
            search={{ tab: "applications", perimeter: `application:${s.key}` }}
            className="text-[12.5px]"
          >
            {t("summary.app.complianceAll")}
          </Link>
        }
      >
        {!c || c.applicable === 0 ? (
          <p className="m-0 text-muted">{t("summary.app.complianceNone")}</p>
        ) : (
          <>
            <p className="m-0 font-semibold">
              {t("summary.app.complianceLine", { percent: c.percent, covered: c.covered, applicable: c.applicable })}
            </p>
            <ul className="m-0 flex list-none flex-col p-0">
              {c.controls.map((x) => (
                <li key={x.key} className="flex flex-wrap items-baseline gap-x-2 border-b border-hair py-1.5">
                  <Link to="/e/$key" params={{ key: x.key }} className={`${keyCls} no-underline`}>
                    {x.key}
                  </Link>
                  <span className="min-w-0 flex-[1_1_10rem] break-words">{x.title}</span>
                  <span className={`text-[12.5px] ${x.valid ? "text-muted" : "font-semibold text-flag"}`}>
                    {x.valid ? t("summary.app.controlValid") : t("summary.app.controlInvalid")}
                  </span>
                </li>
              ))}
            </ul>
          </>
        )}
      </Block>,
    );
  }

  if (s.has_risks) {
    const over = s.risks.some((r) => r.over_appetite);
    add(
      over,
      <Block key="risks" title={t("summary.app.risks")} attention={over}>
        <RiskList items={s.risks} empty={t("summary.app.risksNone")} />
      </Block>,
    );
  }

  if (s.has_incidents) {
    add(
      s.incidents_open > 0,
      <Block key="incidents" title={t("summary.app.incidents")} attention={s.incidents_open > 0}>
        {s.incidents.length === 0 ? (
          <p className="m-0 text-muted">{t("summary.app.incidentsNone")}</p>
        ) : (
          <ul className="m-0 flex list-none flex-col p-0">
            {s.incidents.map((i) => (
              <li key={i.key} className="flex flex-wrap items-baseline gap-x-2 border-b border-hair py-1.5">
                <BriefKey k={i.key} noAccess={i.no_access} />
                <span className="min-w-0 flex-[1_1_10rem] break-words">{i.title}</span>
                <span className="text-[12.5px] text-muted">
                  {i.state}
                  {i.major && (
                    <>
                      {" "}
                      · <span className="font-semibold text-danger">{t("summary.app.incidentMajor")}</span>
                    </>
                  )}{" "}
                  · {ago(i.detected_at)}
                  {i.no_access && <> · {t("reads.link.noAccess")}</>}
                </span>
              </li>
            ))}
          </ul>
        )}
      </Block>,
    );
  }

  add(
    false,
    <Block
      key="requests"
      title={t("summary.app.requests")}
      aside={
        s.requests_open > 5 ? (
          <span className="font-mono text-[11.5px] text-muted tabular">{s.requests_open}</span>
        ) : undefined
      }
    >
      {s.requests.length === 0 ? (
        <p className="m-0 text-muted">{t("summary.app.requestsNone")}</p>
      ) : (
        <ul className="m-0 flex list-none flex-col p-0">
          {s.requests.map((r) => (
            <li key={r.key} className="flex flex-col border-b border-hair py-1.5">
              <span className="flex flex-wrap items-baseline gap-x-2">
                <Link to="/e/$key" params={{ key: r.request_key }} className={`${keyCls} no-underline`}>
                  {r.request_key}
                </Link>
                <span className="min-w-0 flex-[1_1_10rem] break-words">{r.request_title}</span>
              </span>
              <span className="text-[12.5px] text-muted">
                <Link to="/e/$key" params={{ key: r.key }} className="text-muted">
                  {r.key}
                </Link>{" "}
                · {t("summary.app.requestLine", { request: r.state, stage: r.request_state })}
              </span>
            </li>
          ))}
        </ul>
      )}
    </Block>,
  );

  if (s.deps) add(false, <DepsBlock key="deps" name={name} deps={s.deps} />);

  if (s.has_documents) {
    add(
      false,
      <Block key="docs" title={t("summary.app.documents")}>
        {s.documents.length === 0 ? (
          <p className="m-0 text-muted">{t("summary.app.documentsNone")}</p>
        ) : (
          <ul className="m-0 flex list-none flex-col p-0">
            {s.documents.map((d) => (
              <li key={d.key} className="flex flex-wrap items-baseline gap-x-2 border-b border-hair py-1.5">
                <Link to="/documents/$key" params={{ key: d.key }} className={`${keyCls} no-underline`}>
                  {d.key}
                </Link>
                <span className="min-w-0 flex-[1_1_10rem] break-words">{d.title}</span>
                <span className="text-[12.5px] text-muted">
                  {d.space}
                  {d.controlled && <> · {t("summary.app.documentControlled")}</>}
                </span>
              </li>
            ))}
          </ul>
        )}
      </Block>,
    );
  }

  // Ciò che richiede azione sta in cima, anche tra i riquadri.
  const ordered = [...blocks.filter((b) => b.attn), ...blocks.filter((b) => !b.attn)];
  return (
    <div className="flex min-w-0 flex-col gap-6" aria-label={t("summary.app.label")}>
      <Block title={t("summary.app.attention")} attention={s.actions.length > 0}>
        <Actions
          items={s.actions}
          empty={t("summary.app.attentionNone")}
          label={t("summary.app.attention")}
          open={open}
        />
      </Block>
      <Block title={t("summary.app.owners")}>
        <dl className="m-0 grid grid-cols-[minmax(96px,34%)_minmax(0,1fr)]">
          {app && (
            <>
              <dt className="border-b border-hair py-1.5 text-muted">{t("summary.app.criticality")}</dt>
              <dd className="m-0 border-b border-hair py-1.5">
                <Criticality value={app.criticality} critical={app.supports_critical_function} />
              </dd>
              {app.rto_minutes != null || app.rpo_minutes != null ? (
                <>
                  <dt className="border-b border-hair py-1.5 text-muted">RTO / RPO</dt>
                  <dd className="m-0 border-b border-hair py-1.5">
                    {t("summary.app.rtoRpo", { rto: app.rto_minutes ?? "—", rpo: app.rpo_minutes ?? "—" })}
                  </dd>
                </>
              ) : null}
              {app.data_classification && (
                <>
                  <dt className="border-b border-hair py-1.5 text-muted">{t("summary.app.data")}</dt>
                  <dd className="m-0 border-b border-hair py-1.5">{dataText(app)}</dd>
                </>
              )}
            </>
          )}
          {s.team && (
            <>
              <dt className="border-b border-hair py-1.5 text-muted">{t("summary.app.teamLabel")}</dt>
              <dd className="m-0 border-b border-hair py-1.5">
                {s.team}
                {s.team_lead && (
                  <span className="text-muted"> · {t("summary.app.teamLead", { name: s.team_lead })}</span>
                )}
              </dd>
            </>
          )}
          {s.owners.map((o, i) => (
            <div key={`${o.role}-${i}`} className="contents">
              <dt className="border-b border-hair py-1.5 text-muted">{o.role}</dt>
              <dd className="m-0 border-b border-hair py-1.5">{o.name}</dd>
            </div>
          ))}
        </dl>
        {!s.team && s.owners.length === 0 && <p className="m-0 text-muted">{t("summary.app.ownersNone")}</p>}
        <Suspense fallback={null}>
          <AssignedTo appKey={s.key} />
        </Suspense>
      </Block>
      {/* «Continuità» nella sintesi, dove si arriva: le
          capability servite con la loro BIA, «Apri» e «Avvia la BIA». Con il modulo spento non c'è. */}
      <Suspense fallback={null}>
        <ContinuityBlock kind="application" refKey={s.key} />
      </Suspense>
      <div className="grid min-w-0 grid-cols-[repeat(auto-fit,minmax(min(100%,20rem),1fr))] gap-6">
        {ordered.map((b) => b.node)}
      </div>
    </div>
  );
}

/** Mappa piccola: chi questa applicazione usa a sinistra, chi la usa a destra; i nomi sono sempre visibili. */
function DepsBlock({ name, deps }: { name: string; deps: NonNullable<App360["deps"]> }) {
  const t = useT();
  const list = (items: App360Node[]) => {
    const shown = items.slice(0, 5);
    return (
      <ul className="m-0 flex list-none flex-col gap-1 p-0">
        {shown.map((n) => (
          <li key={n.key} className="flex min-w-0 flex-col border border-hair px-2 py-1">
            <Link to="/e/$key" params={{ key: n.key }} className="min-w-0 break-words no-underline">
              <span className={keyCls}>{n.code ?? n.key}</span> <span className="text-fg">{n.name}</span>
            </Link>
            <span className="text-[12px] text-muted">
              {n.via}
              {n.criticality && (
                <>
                  {" "}
                  · <Criticality value={n.criticality} wrap />
                </>
              )}
            </span>
          </li>
        ))}
        {items.length > shown.length && (
          <li className="text-[12.5px] text-muted">{t("summary.more", { count: items.length - shown.length })}</li>
        )}
      </ul>
    );
  };
  const empty = deps.dependencies.length === 0 && deps.dependents.length === 0;
  return (
    <Block
      title={t("summary.app.deps")}
      aside={
        <Link to="/architecture/map" className="text-[12.5px]">
          {t("summary.app.depsOpen")}
        </Link>
      }
    >
      {empty ? (
        <p className="m-0 text-muted">{t("summary.app.depsNone")}</p>
      ) : (
        <div
          role="group"
          aria-label={t("summary.app.depsMap", { name })}
          className="@container/dipendenze grid auto-cols-fr gap-3"
        >
          <div className="flex min-w-0 flex-col gap-1 @min-[31rem]/dipendenze:row-start-1 @min-[31rem]/dipendenze:self-center">
            <span className="label">{t("summary.app.depsUses")}</span>
            {deps.dependencies.length > 0 ? (
              list(deps.dependencies)
            ) : (
              <span className="text-muted">{tr("summary.none")}</span>
            )}
          </div>
          <div className="min-w-0 border-2 border-fg px-3 py-2 text-center font-semibold break-words @min-[31rem]/dipendenze:row-start-1 @min-[31rem]/dipendenze:self-center">
            {name}
          </div>
          <div className="flex min-w-0 flex-col gap-1 @min-[31rem]/dipendenze:row-start-1 @min-[31rem]/dipendenze:self-center">
            <span className="label">{t("summary.app.depsUsedBy")}</span>
            {deps.dependents.length > 0 ? (
              list(deps.dependents)
            ) : (
              <span className="text-muted">{tr("summary.none")}</span>
            )}
          </div>
        </div>
      )}
    </Block>
  );
}
