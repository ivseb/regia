// Sintesi della richiesta «decisione prima», con i numeri della graduatoria, del budget gerarchico, delle valutazioni e
// dei requisiti, e cosa manca e a chi tocca.
// Una richiesta sola (summaryApi.ts): i numeri vengono dalle funzioni delle pagine che li mostrano.
import { lazy, Suspense, type ReactNode } from "react";
import { Link } from "@tanstack/react-router";
import { useQuery } from "@tanstack/react-query";
import type { ElementDetail } from "../../api";
import { tabApi, type RequestSummary } from "../../api/summaryApi";
import { ErrorNote, Loading, date, euro, euroRange } from "../../components/ui";
import { periodLabel } from "./quarters";
import { lookup } from "../../i18n/core";
import { useT } from "../../i18n/react";
import { fmtNumber } from "../../i18n/format";
import { BudgetCheckBlock, DecisionNumbers } from "../budget/SummaryBudget";
import { OpenConditions } from "../committees/OpenConditions";
import { withoutBlocked } from "../../lib/block";
import { Collapsible } from "../../components/Collapsible";
import { Actions, Block, RemedyOpen, RiskList, Stat, ToTab, keyCls, link, type SummaryTab } from "./summaryParts";

// «È nato il progetto»: il modulo dei progetti si carica a parte.
const RequestProjectBanner = lazy(() =>
  import("../projects/RequestProject").then((m) => ({ default: m.RequestProjectBanner })),
);

/** «I numeri per decidere»: in vista quando c'è una decisione da prendere, altrimenti chiuso con il titolo. */
function NumbersBlock({ title, inView, children }: { title: string; inView: boolean; children: ReactNode }) {
  if (inView) return <Block title={title}>{children}</Block>;
  return (
    <Collapsible title={title} testId="numeri-per-decidere">
      {children}
    </Collapsible>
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
