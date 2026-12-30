// Vista breve della richiesta e del progetto: per chi non pianifica (sponsor,
// richiedente, legale, chi passa a dare un'occhiata) una pagina sola con quattro cose: come va e dove siamo,
// cosa tocca a te, i numeri chiave, chi è coinvolto. Il resto resta nelle schede di dettaglio («Mostra tutto»).
// Si carica solo quando serve; l'interruttore e la preferenza stanno in BriefViewChoice.tsx.
import type { ReactNode } from "react";
import { Link } from "@tanstack/react-router";
import { useQuery } from "@tanstack/react-query";
import type { ElementDetail, Stakeholder } from "../../api";
import { tabApi, type RequestSummary, type SummaryAction } from "../../api/summaryApi";
import { projectsApi, projectKeys, type Overview } from "../../api/projectsApi";
import { todoApi } from "../../api/todoApi";
import { pathApi, type PcTodo, type DependencyPath } from "../../api/requestPathApi";
import { primaryFirst } from "../../lib/transitions";
import { lookup } from "../../i18n/core";
import { useStateName } from "../../lib/stateLabels";
import { reportsOf, RAG_LABEL, type RAG } from "../../api/reportApi";
import { ErrorNote, Loading, SectionTitle, date, euro, euroRange } from "../../components/ui";
import { useT } from "../../i18n/react";
import { RagMark } from "../demand/StatusReports";
import { SignalMark } from "../projects/shared";
import { RemedyOpen, actionText } from "../demand/summaryParts";
import { openQuestions } from "../demand/openQuestions";
import { todoText } from "../demand/pathTodo";
import { StageChip } from "../../components/stageChip";
import type { TabKey } from "../elements/ElementPage";
import { yourApproval } from "../approvals/DecideStep";

// ---------------------------------------------------------------------
// Pezzi comuni

function Part({ title, id, children }: { title: string; id: string; children: ReactNode }) {
  return (
    <section aria-labelledby={id} className="flex min-w-0 flex-col gap-2">
      <SectionTitle>
        <span id={id}>{title}</span>
      </SectionTitle>
      {children}
    </section>
  );
}

function Num({
  label,
  value,
  tone,
  sub,
}: {
  label: string;
  value: ReactNode;
  tone?: "flag" | "danger" | "ok";
  sub?: ReactNode;
}) {
  const cls = tone === "ok" ? "text-ok" : tone === "flag" ? "text-flag" : tone === "danger" ? "text-danger" : "";
  return (
    <div className="flex min-w-0 flex-col gap-0.5">
      <dt className="label text-muted">{label}</dt>
      <dd className={`m-0 text-[20px] leading-tight font-bold tabular ${cls}`}>{value}</dd>
      {sub && <dd className="m-0 text-[12.5px] text-muted">{sub}</dd>}
    </div>
  );
}

/** Una cosa da fare: che cosa, perché e il pulsante che porta dove si fa. */
function Todo({ text, sub, action }: { text: ReactNode; sub?: ReactNode; action?: ReactNode }) {
  return (
    <li className="grid grid-cols-[auto_minmax(0,1fr)_auto] items-center gap-x-3 border-b border-hair py-2">
      <span aria-hidden="true" className="size-2 bg-accent" />
      <span className="flex min-w-0 flex-col">
        <span className="font-semibold break-words">{text}</span>
        {sub && <span className="text-[12.5px] text-muted">{sub}</span>}
      </span>
      {action ?? <span />}
    </li>
  );
}

/** «I numeri»: solo le caselle che hanno un valore; senza nessuna il riquadro non c'è. */
function Numbers({ children }: { children: ReactNode[] }) {
  const t = useT();
  if (!children.some(Boolean)) return null;
  return (
    <Part title={t("shortView.numbers")} id="breve-numeri">
      <dl className="m-0 grid grid-cols-2 gap-x-6 gap-y-4 sm:grid-cols-4">{children}</dl>
    </Part>
  );
}

function NothingForYou({ next }: { next?: string }) {
  const t = useT();
  return (
    <div className="flex flex-col gap-0.5" role="status">
      <p className="m-0 flex items-center gap-2">
        <span aria-hidden="true" className="text-ok">
          ✓
        </span>
        {t("shortView.nothing")}
      </p>
      {next && <p className="m-0 text-[12.5px] text-muted">{next}</p>}
    </div>
  );
}

/** Porta ai pulsanti dei passaggi, in testata: lì si fa ciò che la riga «Tocca a te» annuncia. */
function GoToButtons() {
  const t = useT();
  return (
    <button
      type="button"
      className="btn btn-primary touch-44"
      onClick={() => {
        window.scrollTo({ top: 0, behavior: "smooth" });
        (
          document.querySelector<HTMLElement>("header button.btn-primary") ??
          document.querySelector<HTMLElement>("header button:not([aria-pressed])")
        )?.focus({ preventScroll: true });
      }}
    >
      {t("brief.goTop")}
    </button>
  );
}

const hasRemedy = (a: SummaryAction) => !!a.remedy || !!a.tab;

/** I pulsanti che portano dove si rimedia; due controlli con lo stesso rimedio danno un pulsante solo. */
function Remedies({
  items,
  elementKey,
  onTab,
}: {
  items: SummaryAction[];
  elementKey: string;
  onTab: (t: TabKey) => void;
}) {
  const byPlace = new Map(
    items.filter(hasRemedy).map((a) => [a.remedy ? `${a.remedy.kind}:${a.remedy.target ?? ""}` : a.tab, a]),
  );
  return (
    <span className="flex flex-col items-end gap-1">
      {[...byPlace].map(([place, a]) => (
        <RemedyOpen key={place} a={a} elementKey={elementKey} onTab={onTab} />
      ))}
    </span>
  );
}

const NOT_AN_ACTION = ["decide", "nudge_approval", "nothing"];

/**
 * Le cose «che toccano a te» secondo il Percorso (stessa fonte di «Cosa faccio adesso»): far avanzare la
 * richiesta, compilare o esaminare un parere. La decisione ha la sua riga (MyDecision) e sollecitare
 * un'approvazione non è un obbligo.
 */
function PathTodos({
  p,
  blocked,
  elementKey,
  onTab,
}: {
  p: DependencyPath;
  /** Ciò che ferma il passaggio, con il suo rimedio. */
  blocked: SummaryAction[];
  elementKey: string;
  onTab: (t: TabKey) => void;
}) {
  const t = useT();
  const stateName = useStateName();
  const mine = p.todo.filter((d) => d.mine && !NOT_AN_ACTION.includes(d.kind));
  const text = (d: PcTodo): string => {
    if (d.kind === "advance")
      return t("brief.canAdvance", {
        phase: stateName(d.detail ?? "", p.phases.find((x) => x.name === d.detail)?.labels),
      });
    // Senza i nomi dei controlli si dicono i motivi del passaggio.
    if (d.kind === "unblock")
      return todoText(t, d.missing?.length ? d : { ...d, missing: p.next.find((x) => x.to === d.detail)?.blocked });
    return (
      lookup(`path.richiesta.todo.${d.kind}`, {
        detail: d.detail ?? "",
        who: d.who ?? "",
        key: d.key ?? "",
        count: d.count ?? 0,
      }) ?? ""
    );
  };
  return (
    <>
      {mine.map((d, i) => (
        <Todo
          key={`${d.kind}-${d.key ?? ""}-${i}`}
          text={text(d)}
          action={
            d.kind === "unblock" && blocked.some(hasRemedy) ? (
              <Remedies items={blocked} elementKey={elementKey} onTab={onTab} />
            ) : d.kind === "advance" || d.kind === "unblock" ? (
              <GoToButtons />
            ) : d.link?.startsWith("/assessments/") && d.key ? (
              <Link to="/assessments/$key" params={{ key: d.key }} className="btn touch-44 no-underline">
                {lookup(`path.richiesta.act.${d.kind}`) ?? ""}
              </Link>
            ) : d.tab ? (
              <button
                type="button"
                className="btn touch-44"
                onClick={() => (d.kind === "answer_questions" ? openQuestions(onTab) : onTab(d.tab as TabKey))}
              >
                {lookup(`path.richiesta.act.${d.kind}`) ?? ""}
              </button>
            ) : undefined
          }
        />
      ))}
    </>
  );
}

/** Chi è coinvolto: i ruoli con le persone (o i gruppi), nell'ordine in cui arrivano. Senza nessuno non c'è. */
function People({ people }: { people: Stakeholder[] }) {
  const t = useT();
  const byRole = new Map<string, string[]>();
  for (const s of people) byRole.set(s.role_name || s.role, [...(byRole.get(s.role_name || s.role) ?? []), s.name]);
  if (byRole.size === 0) return null;
  return (
    <Part title={t("shortView.people")} id="breve-persone">
      <dl className="m-0 grid grid-cols-[minmax(120px,30%)_minmax(0,1fr)] text-[13.5px]">
        {[...byRole.entries()].map(([role, names]) => (
          <div key={role} className="contents">
            <dt className="border-b border-hair py-1.5 text-muted">{role}</dt>
            <dd className="m-0 border-b border-hair py-1.5 break-words">{names.join(", ")}</dd>
          </div>
        ))}
      </dl>
    </Part>
  );
}

/** Le prime righe della descrizione, senza la formattazione. */
function excerpt(text: string, max = 280): string {
  const plain = text
    .replace(/[#*_`>[\]]/g, "")
    .replace(/\(https?:[^)]*\)/g, "")
    .replace(/\s+/g, " ")
    .trim();
  return plain.length > max ? plain.slice(0, max).replace(/\s\S*$/, "") + "…" : plain;
}

function About({ detail }: { detail: ElementDetail }) {
  const t = useT();
  const body = detail.element.body_text?.trim();
  if (!body) return null;
  return (
    <Part title={t("shortView.about")} id="breve-cosa">
      <p className="m-0 max-w-3xl leading-relaxed">{excerpt(body)}</p>
    </Part>
  );
}

function Where({ detail, extra }: { detail: ElementDetail; extra?: ReactNode }) {
  const t = useT();
  if ((detail.phases ?? []).length === 0) return null;
  return (
    <p className="m-0 flex flex-wrap items-center gap-x-2 gap-y-1">
      <span className="text-muted">{t("shortView.phase")}</span>
      <StageChip states={detail.phases} current={detail.element.state} bare />
      {extra}
    </p>
  );
}

/** La decisione che aspetta proprio te, dalla richiesta di approvazione in corso. */
function MyDecision({ detail, onTab }: { detail: ElementDetail; onTab: (t: TabKey) => void }) {
  const t = useT();
  const waiting = yourApproval(detail);
  if (!waiting) return null;
  return (
    <Todo
      text={t("shortView.decide", { stage: waiting.stage })}
      sub={waiting.amount_cents ? t("shortView.decideAmount", { amount: euro(waiting.amount_cents) }) : undefined}
      action={
        <button type="button" className="btn btn-primary touch-44" onClick={() => onTab("approvals")}>
          {t("shortView.goDecide")}
        </button>
      }
    />
  );
}

/** Pulsante in fondo: la vista completa. */
function ShowAll({ onFull }: { onFull: () => void }) {
  const t = useT();
  return (
    <p className="m-0 flex flex-wrap items-center gap-x-3 gap-y-1 border-t border-hair pt-3 text-[12.5px] text-muted">
      <button type="button" className="btn" onClick={onFull}>
        {t("shortView.showAll")}
      </button>
      {t("shortView.showAllHint")}
    </p>
  );
}

// ---------------------------------------------------------------------
// Richiesta

export function RequestBrief({
  detail,
  onTab,
  onFull,
}: {
  detail: ElementDetail;
  onTab: (t: TabKey) => void;
  onFull: () => void;
}) {
  const key = detail.element.key || detail.element.id;
  const q = useQuery({ queryKey: ["element", key, "summary"], queryFn: () => tabApi.request(key) });
  // Lo stesso Percorso del pannello «Cosa faccio adesso» (stessa chiave: una richiesta sola): se non arriva, la vista
  // breve resta com'era, solo senza i passaggi.
  const pc = useQuery({ queryKey: ["element", key, "percorso"], queryFn: () => pathApi.get(key), retry: false });
  if (q.isPending || pc.isPending) return <Loading className="text-muted" />;
  if (!q.data) return <ErrorNote error={q.error} />;
  return <RequestBriefBody detail={detail} s={q.data} pc={pc.data} onTab={onTab} onFull={onFull} />;
}

const requestReports = reportsOf("request");
const projectReports = reportsOf("project");

/** L'ultimo status report inviato: il semaforo e il suo motivo. */
function LastReport({ refKey, kind }: { refKey: string; kind: "request" | "project" }) {
  const t = useT();
  const api = kind === "project" ? projectReports : requestReports;
  const q = useQuery({ queryKey: ["status-reports", refKey], queryFn: () => api.list(refKey), retry: false });
  const last = (q.data?.items ?? []).find((r) => r.status === "submitted");
  if (!last) return null;
  return (
    <div className="flex flex-col gap-0.5" data-testid="breve-report">
      <span className="flex items-center gap-2 font-semibold">
        <RagMark value={last.overall as RAG} size={12} />
        {t("shortView.report", { rag: RAG_LABEL[last.overall as RAG], date: date(last.period_end) })}
      </span>
      {last.sections.summary && <span className="max-w-3xl text-[13px]">{excerpt(last.sections.summary, 240)}</span>}
    </div>
  );
}

function RequestBriefBody({
  detail,
  s,
  pc,
  onTab,
  onFull,
}: {
  detail: ElementDetail;
  s: RequestSummary;
  pc?: DependencyPath;
  onTab: (t: TabKey) => void;
  onFull: () => void;
}) {
  const t = useT();
  const d = detail.demand;
  const key = detail.element.key || detail.element.id;
  // Le domande da rispondere le dice già il percorso, con il loro testo.
  const asked = !!pc?.todo.some((d) => d.kind === "answer_questions");
  const mine = s.missing.filter((a) => a.mine && a.kind !== "decision" && !(asked && a.kind === "questions"));
  const decision = !!yourApproval(detail);
  const notMine = s.missing.filter((a) => !a.mine && a.kind !== "decision");
  const others = notMine.filter((a) => a.kind !== "blocked");
  // Un passaggio che aspetta solo il progetto nato dalla richiesta non manca di niente qui.
  const blocked = notMine.filter((a) => a.kind === "blocked" && a.remedy?.kind !== "project");
  const unblockTold = !!pc?.todo.some((d) => d.kind === "unblock" && d.mine);
  const next = others[0];
  const hasPercorsoTodo = !!pc?.todo.some((d) => d.mine && !NOT_AN_ACTION.includes(d.kind));
  const deadline = d?.regulatory_deadline ?? d?.desired_date ?? null;
  const budget = s.budget;
  const budgetCents = budget?.approved ? budget.approved_cents : budget?.total_cents;
  return (
    <div className="flex max-w-3xl min-w-0 flex-col gap-6" data-testid="vista-breve">
      <Part title={t("shortView.how")} id="breve-come">
        <Where
          detail={detail}
          extra={
            s.days_in_stage != null ? (
              <span className="text-[12.5px] text-muted">{t("shortView.since", { count: s.days_in_stage })}</span>
            ) : undefined
          }
        />
        {s.decision && !decision && (
          <p className="m-0 text-[13px]">
            {t("shortView.decisionOpen", { stage: s.decision.stage })}
            {s.decision.waiting.length > 0 && (
              <span className="text-muted"> · {t("shortView.waitingOn", { who: s.decision.waiting.join(", ") })}</span>
            )}
          </p>
        )}
        <LastReport refKey={key} kind="request" />
      </Part>

      <Part title={t("shortView.mine")} id="breve-mio">
        {mine.length === 0 && !decision && blocked.length === 0 && !hasPercorsoTodo ? (
          <NothingForYou
            next={
              next ? `${actionText(next)}${next.who ? ` · ${t("summary.who", { who: next.who })}` : ""}` : undefined
            }
          />
        ) : (
          <ul className="m-0 flex list-none flex-col p-0" aria-labelledby="breve-mio">
            <MyDecision detail={detail} onTab={onTab} />
            {pc && <PathTodos p={pc} blocked={blocked} elementKey={key} onTab={onTab} />}
            {(unblockTold ? mine : [...mine, ...blocked]).map((a: SummaryAction, i) => (
              <Todo
                key={`${a.kind}-${i}`}
                text={actionText(a)}
                action={<RemedyOpen a={a} elementKey={key} onTab={onTab} />}
              />
            ))}
          </ul>
        )}
      </Part>

      <Numbers>
        {d && (d.estimate_low_cents != null || d.estimate_high_cents != null) && (
          <Num label={t("shortView.estimate")} value={euroRange(d.estimate_low_cents, d.estimate_high_cents)} />
        )}
        {/* Approvato: l'importo approvato; la proposta in preparazione (per esempio dell'esercizio dopo) a parte. */}
        {budget && budgetCents != null && (
          <Num
            label={t("shortView.budget")}
            value={euro(budgetCents)}
            tone={!budget.approved ? "flag" : undefined}
            sub={
              <>
                {budget.approved ? t("shortView.budgetApproved") : t("shortView.budgetNotApproved")}
                {budget.approved && budget.pending && (
                  <span className="block" data-testid="breve-budget-in-preparazione">
                    {t(
                      budget.pending.state === "submitted"
                        ? "shortView.budgetSubmittedFor"
                        : "shortView.budgetPreparingFor",
                      {
                        year: budget.pending.year,
                        amount: euro(budget.pending.total_cents),
                      },
                    )}
                  </span>
                )}
              </>
            }
          />
        )}
        {deadline && (
          <Num
            label={t("shortView.deadline")}
            value={date(deadline)}
            tone={d?.regulatory_deadline ? "flag" : undefined}
            sub={
              d?.regulatory_deadline
                ? t("shortView.deadlineMandatory")
                : d?.desired_date
                  ? t("shortView.deadlineDesired")
                  : undefined
            }
          />
        )}
        {s.rank?.in_ranking && (
          <Num
            label={t("shortView.rank")}
            value={t("shortView.rankOf", { position: s.rank.position, total: s.rank.total })}
            sub={s.rank.funded != null ? (s.rank.funded ? t("shortView.funded") : t("shortView.unfunded")) : undefined}
          />
        )}
      </Numbers>

      <People people={detail.stakeholders} />

      <About detail={detail} />
      <ShowAll onFull={onFull} />
    </div>
  );
}

// ---------------------------------------------------------------------
// Progetto

export function ProjectBrief({
  detail,
  onTab,
  onFull,
}: {
  detail: ElementDetail;
  onTab: (t: TabKey) => void;
  onFull: () => void;
}) {
  const key = detail.element.key || detail.element.id;
  const q = useQuery({ queryKey: projectKeys.overview(key), queryFn: () => projectsApi.overview(key) });
  if (q.error) return <ErrorNote error={q.error} />;
  if (!q.data) return <Loading className="text-muted" />;
  return <ProjectBriefBody detail={detail} o={q.data} onTab={onTab} onFull={onFull} />;
}

function ProjectBriefBody({
  detail,
  o,
  onTab,
  onFull,
}: {
  detail: ElementDetail;
  o: Overview;
  onTab: (t: TabKey) => void;
  onFull: () => void;
}) {
  const t = useT();
  const key = detail.element.key || detail.element.id;
  const n = o.numbers;
  const waiting = useQuery({
    queryKey: ["project-waiting", key],
    queryFn: () => todoApi.supplierWaiting(key),
    retry: false,
  });
  const toDecide = (waiting.data?.items ?? []).filter((x) => x.can_decide).length;
  const decision = !!yourApproval(detail);
  const b = n.budget;
  const target = o.project.target;
  // Il passaggio principale che la persona può fare (lo stesso in testata) e ciò che non torna nel progetto.
  const step = primaryFirst(detail.transitions)[0];
  const canStep = !!step && step.forward !== false && step.blocked.length === 0;
  const coherence = n.coherence ?? [];
  return (
    <div className="flex max-w-3xl min-w-0 flex-col gap-6" data-testid="vista-breve">
      <Part title={t("shortView.how")} id="breve-come">
        <Where detail={detail} />
        <div className="flex flex-col gap-1" data-testid="breve-semaforo">
          <span className="flex items-center gap-2 text-[17px] font-semibold">
            <SignalMark value={n.signal} size={13} />
            {t(`projects.common.signal.${n.signal}`)}
          </span>
          {n.reasons.length === 0 ? (
            <span className="text-[13px] text-muted">{t("projects.overview.noReasons")}</span>
          ) : (
            <ul className="m-0 list-none p-0 text-[13px]">
              {n.reasons.map((r) => (
                <li key={r}>{t(`projects.overview.reason.${r}`)}</li>
              ))}
            </ul>
          )}
        </div>
        <LastReport refKey={key} kind="project" />
      </Part>

      <Part title={t("shortView.mine")} id="breve-mio">
        {!decision && toDecide === 0 && !canStep && coherence.length === 0 ? (
          <NothingForYou />
        ) : (
          <ul className="m-0 flex list-none flex-col p-0" aria-labelledby="breve-mio">
            <MyDecision detail={detail} onTab={onTab} />
            {canStep && <Todo text={t("brief.canDo", { step: step!.label })} action={<GoToButtons />} />}
            {coherence.map((c) => (
              <Todo
                key={c.code + (c.ref?.id ?? "")}
                text={t(`projects.coerenza.${c.code}`, {
                  count: c.count,
                  key: c.ref?.key ?? "",
                  state: c.state ?? "",
                  date: c.date ? date(c.date) : "",
                })}
                sub={
                  c.ref ? (
                    <Link to="/e/$key" params={{ key: c.ref.key }} className="text-accent">
                      {c.ref.title}
                    </Link>
                  ) : undefined
                }
              />
            ))}
            {toDecide > 0 && (
              <Todo
                text={t("shortView.claims", { count: toDecide })}
                action={
                  <button type="button" className="btn touch-44" onClick={() => onTab("overview")}>
                    {t("shortView.open")}
                  </button>
                }
              />
            )}
          </ul>
        )}
      </Part>

      <Numbers>
        {n.work_packages > 0 && (
          <Num
            label={t("shortView.progress")}
            value={`${Math.round(n.progress)}%`}
            sub={t("projects.overview.progressSub", { done: n.work_packages_done, total: n.work_packages })}
          />
        )}
        {n.end ? (
          <Num
            label={t("shortView.end")}
            value={date(n.end)}
            tone={n.margin_days != null && n.margin_days < 0 ? "danger" : undefined}
            sub={
              target
                ? n.margin_days != null && n.margin_days < 0
                  ? t("shortView.lateOn", { date: date(target), count: Math.abs(n.margin_days) })
                  : t("shortView.deadlineOn", { date: date(target) })
                : undefined
            }
          />
        ) : (
          target && <Num label={t("shortView.deadline")} value={date(target)} />
        )}
        {/* Anche a chi non può vedere il budget il server manda «niente»: in quel caso la casella non c'è. */}
        {b && (b.approved_cents != null || b.spent_cents > 0) && (
          <Num
            label={t("shortView.spent")}
            value={euro(b.spent_cents)}
            tone={
              b.consumption_pct != null && b.consumption_pct > 100
                ? "danger"
                : b.approved_cents == null
                  ? "flag"
                  : undefined
            }
            sub={
              b.approved_cents != null
                ? t("shortView.ofApproved", { amount: euro(b.approved_cents) })
                : t("shortView.budgetNotApproved")
            }
          />
        )}
        {n.next_milestone && (
          <Num
            label={t("shortView.nextMilestone")}
            value={date(n.next_milestone.date)}
            tone={n.next_milestone.days_late > 0 ? "danger" : undefined}
            sub={
              <Link to="/e/$key" params={{ key: n.next_milestone.key }} className="text-accent">
                {n.next_milestone.title}
              </Link>
            }
          />
        )}
      </Numbers>

      <People people={detail.stakeholders} />

      <About detail={detail} />
      <ShowAll onFull={onFull} />
    </div>
  );
}
