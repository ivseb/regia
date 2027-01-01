import { moduleOn } from "../../modules";
// «Panoramica» del PM: semaforo con i motivi, avanzamento, prossima milestone,
// baseline, budget e margine; sotto, ciò che chiede attenzione. Tutti i numeri li calcola il server.
import { useEffect, useState, type ReactNode } from "react";
import { Link } from "@tanstack/react-router";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import { Select } from "../../components/select";
import type { TabKey } from "../elements/ElementPage";
import { projectKeys, projectsApi, type ItemRef, type Overview } from "../../api/projectsApi";
import { todoApi } from "../../api/todoApi";
import { EmptyState } from "../../components/emptyState";
import { ErrorNote, Loading, SectionTitle, date } from "../../components/ui";
import { useT } from "../../i18n/react";
import { BudgetMissing } from "./BudgetMissing";
import { planOver } from "../../api/planMoney";
import { moneyExact } from "../../lib/money";
import { ProjectBudget } from "./ProjectBudget";
import { ProjectMoney } from "./ProjectMoney";
import { ItemLink, ProgressBar, SignalMark, useConflictText } from "./shared";
import { WaitingList } from "./WaitingAcceptance";
import { useMe } from "../../shell";
import { RAG_LABEL, reportsOf, type RAG } from "../../api/reportApi";
import { RagMark } from "../demand/StatusReports";
import { AssignRoleButton } from "../elements/PeopleRoles";
import { ProjectFrame } from "./Consistency";
import { BusinessRequest } from "../demand/WhatIsAsked";
import { RisksList, useCanManageRisks } from "./ProjectRisks";
import { RequestSendback } from "./RequestSendback";
import { ChangeScope } from "./ChangeScope";
import { MoneyAsks } from "../budget/MoneyAsks";
import { CRProposal } from "./ProjectBaseline";
import { TermHint, type TermKey } from "../../components/help";
import { daysSince } from "../../lib/dates";

// «Attinge da» (docs/development/budget-link.md) per chi vede la finanza: lo stesso componente della richiesta.
const projectReports = reportsOf("project");

export function ProjectOverview({ refKey, onTab }: { refKey: string; onTab: (t: TabKey) => void }) {
  const t = useT();
  const manageRisks = useCanManageRisks();
  const enabled = useMe().data;
  const conflictText = useConflictText();
  const q = useQuery({ queryKey: projectKeys.overview(refKey), queryFn: () => projectsApi.overview(refKey) });
  // Stessa richiesta (e stessa cache) dell'elenco «In attesa di accettazione»: serve a sapere se il riquadro è vuoto.
  const waiting = useQuery({ queryKey: ["project-waiting", refKey], queryFn: () => todoApi.supplierWaiting(refKey) });
  // Dopo l'ultima decisione l'elenco si svuota, ma il riquadro resta: dentro c'è la conferma («SAL-1: accettato.»).
  const [hadWaiting, setHadWaiting] = useState(false);
  useEffect(() => {
    if ((waiting.data?.items.length ?? 0) > 0) setHadWaiting(true);
  }, [waiting.data]);
  if (q.error) return <ErrorNote error={q.error} />;
  if (!q.data) return <Loading className="m-0 text-muted" />;
  const { numbers: n, can_link_risks: canRisks } = q.data;
  const conflicts = n.conflicts ?? [];
  const empty = n.work_packages === 0 && n.milestones === 0;
  // I riquadri senza niente da dire non compaiono.
  const noChanges =
    n.open_change_requests === 0 &&
    n.over_tolerance.length === 0 &&
    !n.end_over_tolerance &&
    n.scope_added.length === 0 &&
    n.scope_removed.length === 0;
  const emptyBlocks: Record<
    "late" | "blocked" | "changes" | "conflicts" | "waiting" | "risks" | "roles" | "byMode",
    boolean
  > = {
    late: n.late.length === 0,
    blocked: n.blocked.length === 0 && n.external_late.length === 0,
    changes: noChanges,
    conflicts: conflicts.length === 0,
    waiting: !!waiting.data && waiting.data.items.length === 0 && !hadWaiting,
    // Se chi guarda può collegarne uno, il riquadro resta: dentro c'è il comando.
    risks: n.risks.length === 0 && !canRisks,
    roles: n.missing_roles.length === 0,
    byMode: n.by_mode.length === 0,
  };
  return (
    <div className="flex max-w-[1000px] flex-col gap-7">
      {/* Stato: se la richiesta è tornata al business e si attende la sua decisione, si vede subito; il resto sta in fondo. */}
      <RequestSendback refKey={refKey} part="attesa" />
      <MoneyAsks refKey={refKey} />
      {/* Da quale richiesta nasce il progetto: cosa si chiede, con obiettivi e requisiti. */}
      <BusinessRequest requests={q.data.project.requests} projectKey={refKey} />
      {empty ? (
        <EmptyState
          title={t("projects.overview.emptyTitle")}
          text={t("projects.overview.emptyText")}
          action={
            <button type="button" className="btn btn-primary" onClick={() => onTab("plan")}>
              {t("projects.overview.openPlan")}
            </button>
          }
        />
      ) : null}
      {/* Col piano ancora vuoto restano in vista i cancelli in attesa; la fase in corso è in testata. */}
      {empty && <GatesWaiting data={q.data} />}
      {empty ? null : (
        <>
          <Head data={q.data} refKey={refKey} />
          {/*: ciò che non torna, scadenza e richieste collegate. */}
          <ProjectFrame data={q.data} refKey={refKey} part="alert" />
          <div className="grid gap-7 empty:hidden md:grid-cols-2">
            {!emptyBlocks.late && (
              <Block title={t("projects.overview.late")}>
                <ul className="m-0 list-none p-0">
                  {n.late.map((i) => (
                    <LateRow key={i.id} item={i} />
                  ))}
                </ul>
              </Block>
            )}
            {!emptyBlocks.blocked && (
              <Block title={t("projects.overview.blocked")}>
                {n.blocked.length === 0 ? null : (
                  <ul className="m-0 list-none p-0">
                    {n.blocked.map((b) => (
                      <li
                        key={`${b.item.id}-${b.waits_on.id}`}
                        className="flex flex-col border-b border-hair py-1 md:flex-row md:flex-wrap md:items-center md:gap-x-2"
                      >
                        <ItemLink itemKey={b.item.key} title={b.item.title} />
                        <span className="text-muted">
                          {/* A parole: il tipo di dipendenza (fine→inizio…) resta nel piano. */}
                          {b.reason === "waiting" ? t("projects.overview.waiting") : t("projects.overview.violated")}
                        </span>
                        <ItemLink itemKey={b.waits_on.key} title={b.waits_on.title} />
                      </li>
                    ))}
                  </ul>
                )}
                {n.external_late.length > 0 && (
                  <ul
                    className="m-0 list-none p-0"
                    aria-label={t("projects.passo6.dep.lateTitle")}
                    data-testid="panoramica-dipendenze"
                  >
                    {n.external_late.map((d) => (
                      <li key={d.id} className="flex flex-col border-b border-hair py-1">
                        <span>
                          {d.item ? `${d.item.key} ${d.item.title}` : t("projects.passo6.dep.wholeProject")}{" "}
                          {t("projects.passo6.dep.needs")}{" "}
                          {d.milestone_project
                            ? `${d.milestone_project.key} · ${d.milestone?.title ?? t("projects.restricted")}`
                            : t("projects.restricted")}
                        </span>
                        <span className="tabular text-[12.5px] font-semibold text-danger">
                          {t("projects.passo6.dep.dates", {
                            need: d.need_by ? date(d.need_by) : "—",
                            date: d.milestone_date ? date(d.milestone_date) : "—",
                          })}{" "}
                          · {t("projects.passo6.dep.late", { count: d.late_days })}
                        </span>
                      </li>
                    ))}
                  </ul>
                )}
              </Block>
            )}
            {!emptyBlocks.changes && (
              // Uno scostamento può esserci anche senza una change request: il titolo dice quale dei due si legge.
              <Block
                title={t(n.open_change_requests > 0 ? "projects.overview.changes" : "projects.overview.deviations")}
              >
                {n.open_change_requests > 0 && (
                  <p className="m-0 font-semibold">
                    {t("projects.overview.changesCount", { count: n.open_change_requests })}
                  </p>
                )}
                {n.open_change_requests > 0 && <OpenChangeRequests refKey={refKey} />}
                {(n.scope_added.length > 0 || n.scope_removed.length > 0) && (
                  <ul
                    className="m-0 list-none p-0"
                    aria-label={t("projects.passo5.scope.title")}
                    data-testid="panoramica-perimetro"
                  >
                    {n.scope_added.map((i) => (
                      <li
                        key={"a" + i.id}
                        className="flex flex-wrap items-center justify-between gap-x-3 border-b border-hair py-1"
                      >
                        <ItemLink itemKey={i.key} title={i.title} />
                        <span className="text-[12.5px] font-semibold">{t("projects.passo5.scope.added")}</span>
                      </li>
                    ))}
                    {n.scope_removed.map((i) => (
                      <li
                        key={"r" + i.id}
                        className="flex flex-wrap items-center justify-between gap-x-3 border-b border-hair py-1"
                      >
                        <ItemLink itemKey={i.key} title={i.title} />
                        <span className="text-[12.5px] font-semibold">{t("projects.passo5.scope.removed")}</span>
                      </li>
                    ))}
                  </ul>
                )}
                {n.over_tolerance.length > 0 && (
                  <ul className="m-0 list-none p-0" aria-label={t("projects.baseline.overTolerance")}>
                    {n.over_tolerance.map((i) => (
                      <li
                        key={i.id}
                        className="flex flex-wrap items-center justify-between gap-x-3 border-b border-hair py-1"
                      >
                        <ItemLink itemKey={i.key} title={i.title} />
                        <span className="tabular text-[12.5px] font-semibold text-danger">
                          {t("projects.baseline.shift", { sign: "+", count: i.days_late })}
                        </span>
                      </li>
                    ))}
                  </ul>
                )}
                {(n.open_change_requests > 0 ||
                  n.over_tolerance.length > 0 ||
                  n.end_over_tolerance ||
                  n.scope_added.length > 0 ||
                  n.scope_removed.length > 0) && (
                  <button
                    type="button"
                    className="btn btn-quiet self-start px-0 underline"
                    onClick={() => onTab("plan")}
                  >
                    {t("projects.baseline.openPlan")}
                  </button>
                )}
              </Block>
            )}
            {!emptyBlocks.conflicts && (
              <Block title={t("projects.fornitori.conflict.title")}>
                <ul className="m-0 list-none p-0" data-testid="panoramica-conflitti">
                  {conflicts.map((c) => (
                    <li key={c.item_id + c.application_id} className="border-b border-hair py-1.5">
                      <span aria-hidden="true" className="text-flag">
                        ▲{" "}
                      </span>
                      {conflictText(c)}
                    </li>
                  ))}
                </ul>
              </Block>
            )}
            {/* SAL e deliverable in attesa con il collegamento al work package e la decisione qui. */}
            {!emptyBlocks.waiting && (
              <Block title={t("projects.fornitori.pending.title")} term="sal">
                <WaitingList refKey={refKey} fallback={null} />
              </Block>
            )}
            {moduleOn(enabled, "grc") && !emptyBlocks.risks && (
              <Block title={t("projects.overview.risks")}>
                <RisksList refKey={refKey} risks={n.risks} canManage={manageRisks} canLink={canRisks} />
              </Block>
            )}
            {/* Se il semaforo li nomina già (con «Assegna») non si ripetono qui. */}
            {!emptyBlocks.roles && !n.reasons.includes("missing_roles") && (
              <Block title={t("projects.overview.roles")}>
                <ul className="m-0 list-none p-0">
                  {n.missing_roles.map((r) => (
                    <li
                      key={r.key}
                      className="flex items-center justify-between gap-2 border-b border-hair py-1.5 font-semibold text-flag"
                    >
                      {r.name}
                      <AssignRoleButton refKey={refKey} role={r.key} name={r.name} />
                    </li>
                  ))}
                </ul>
              </Block>
            )}
          </div>
        </>
      )}
      {empty && <ProjectFrame data={q.data} refKey={refKey} />}
      {/* I rischi si collegano anche prima di avere un piano: all'avvio del progetto servono già. */}
      {empty && moduleOn(enabled, "grc") && !emptyBlocks.risks && (
        <Block title={t("projects.overview.risks")}>
          <RisksList refKey={refKey} risks={n.risks} canManage={manageRisks} canLink={canRisks} />
        </Block>
      )}
      {/* I soldi si vedono anche senza un piano: budget e fatture arrivano spesso prima delle attività. */}
      {moduleOn(enabled, "demand") && n.budget_visible && <ProjectBudget data={q.data} refKey={refKey} />}
      {moduleOn(enabled, "demand") && <ProjectMoney refKey={refKey} currency={n.budget?.currency ?? "EUR"} />}
      {/* Il resto, chiuso: serve di rado o sta già in una scheda. Senza piano resta così poco che non serve un contenitore. */}
      {empty ? (
        <>
          <ProgramRow data={q.data} refKey={refKey} />
          <RequestSendback refKey={refKey} part="resto" />
        </>
      ) : (
        <Details title={t("projects.overview.more")} testId="panoramica-altri-dettagli">
          <ProgramRow data={q.data} refKey={refKey} />
          <ProjectFrame data={q.data} refKey={refKey} part="rest" />
          <ReportsBlock refKey={refKey} onTab={onTab} />
          {!emptyBlocks.byMode && (
            <Block title={t("projects.overview.byMode")}>
              <ul className="m-0 flex list-none flex-col gap-2.5 p-0">
                {n.by_mode.map((m) => (
                  <li key={m.mode} className="flex flex-col gap-1">
                    <div className="flex items-baseline justify-between gap-3">
                      <span className="font-semibold">{t(`projects.common.mode.${m.mode}`)}</span>
                      <span className="tabular text-[12.5px] text-muted">
                        {t("projects.overview.byModeCount", { count: m.count })} · {Math.round(m.progress)}%
                      </span>
                    </div>
                    <ProgressBar percent={m.progress} />
                  </li>
                ))}
              </ul>
              <button type="button" className="btn mt-1 self-start touch-44" onClick={() => onTab("wp")}>
                {t("projects.overview.openWp")}
              </button>
            </Block>
          )}
          {/* «Richiesta e budget» e «Altre azioni»: azioni e storia del ritorno alla richiesta. */}
          <RequestSendback refKey={refKey} part="resto" />
        </Details>
      )}
    </div>
  );
}

/** Riga «Programma»: nome (porta alla pagina del programma) e, per chi pianifica, il selettore. */
function ProgramRow({ data, refKey }: { data: Overview; refKey: string }) {
  const t = useT();
  const qc = useQueryClient();
  const settings = useQuery({
    queryKey: ["project-settings"],
    queryFn: () => projectsApi.settings(),
    staleTime: 60_000,
    retry: false,
  });
  const program = data.project.program;
  const canPick = data.can_edit && (settings.data?.programs_enabled ?? false);
  const programs = useQuery({
    queryKey: projectKeys.programs,
    queryFn: () => projectsApi.programs(),
    enabled: canPick,
  });
  const [err, setErr] = useState<unknown>(null);
  const [busy, setBusy] = useState(false);
  if (!program && !canPick) return null;
  const set = async (id: string) => {
    setBusy(true);
    setErr(null);
    try {
      await projectsApi.setProgram(refKey, id);
      await Promise.all([
        qc.invalidateQueries({ queryKey: ["project-overview"] }),
        qc.invalidateQueries({ queryKey: projectKeys.programs }),
        qc.invalidateQueries({ queryKey: ["program"] }),
        qc.invalidateQueries({ queryKey: ["element"] }),
      ]);
    } catch (e) {
      setErr(e);
    } finally {
      setBusy(false);
    }
  };
  const items = programs.data?.items ?? [];
  return (
    <div className="flex flex-col gap-1" data-testid="riga-programma">
      <span className="label text-muted">{t("projects.fornitori.program.label")}</span>
      <div className="flex flex-wrap items-center gap-3">
        {program ? (
          <Link
            to="/e/$key"
            params={{ key: program.key }}
            className="min-h-[44px] content-center text-accent no-underline hover:underline md:min-h-0"
          >
            {program.key} · {program.title}
          </Link>
        ) : (
          <span className="text-muted">{t("projects.fornitori.program.none")}</span>
        )}
        {canPick && (
          <Select
            className="field w-full sm:w-72"
            aria-label={t("projects.fornitori.program.pick")}
            disabled={busy}
            value={program?.id ?? ""}
            onChange={(e) => void set(e.target.value)}
          >
            <option value="">{t("projects.fornitori.program.none")}</option>
            {program && !items.some((p) => p.id === program.id) && (
              <option value={program.id}>
                {program.key} · {program.title}
              </option>
            )}
            {items.map((p) => (
              <option key={p.id} value={p.id}>
                {p.key} · {p.title}
              </option>
            ))}
          </Select>
        )}
      </div>
      <ErrorNote error={err} />
    </div>
  );
}

/** il semaforo qui lo calcola il piano; lo status report lo scrive il responsabile. Se l'ultimo inviato dice altro, si legge. */
function ReportNote({ refKey, signal }: { refKey: string; signal: string }) {
  const t = useT();
  const q = useQuery({
    queryKey: ["status-reports", refKey],
    enabled: moduleOn(useMe().data, "demand"),
    queryFn: () => projectReports.list(refKey),
    retry: false,
  });
  const last = (q.data?.items ?? [])
    .filter((r) => r.status === "submitted")
    .sort((a, b) => b.period_end.localeCompare(a.period_end))[0];
  if (!last) return null;
  const differs =
    (last.overall === "amber" && signal === "green") ||
    (last.overall === "red" && signal !== "red") ||
    (last.overall === "green" && (signal === "amber" || signal === "red"));
  return (
    <p
      className="m-0 flex max-w-prose flex-wrap items-center gap-x-2 text-[12.5px] text-muted"
      data-testid="semaforo-report"
    >
      <RagMark value={last.overall as RAG} />
      <span>
        {t(differs ? "projects.overview.reportDiffers" : "projects.overview.reportSays", {
          rag: RAG_LABEL[last.overall as RAG],
          date: date(last.period_end),
        })}
      </span>
    </p>
  );
}

function Head({ data, refKey }: { data: Overview; refKey: string }) {
  const t = useT();
  const n = data.numbers;
  // un cancello in approvazione ferma il progetto anche se il piano è in regola.
  const waitingGates = data.phases.filter((p) => p.gate_enabled && p.gate_status === "pending");
  const nm = n.next_milestone;
  // Prima dell'avvio un avanzamento a zero non è una notizia.
  const showProgress = n.work_packages > 0 && (data.project.state_category !== "todo" || n.progress > 0);
  return (
    <section aria-label={t("projects.overview.signal")} className="flex flex-col gap-5">
      <div className="flex flex-col gap-1.5 border-l-2 border-rule pl-3" data-testid="semaforo">
        <span className="label text-muted">{t("projects.overview.signal")}</span>
        <span className="flex items-center gap-2 text-[18px] font-semibold">
          <SignalMark value={n.signal} size={14} />
          {t(`projects.common.signal.${n.signal}`)}
        </span>
        {n.reasons.length === 0 && waitingGates.length === 0 ? (
          <span className="text-[13px] text-muted">{t("projects.overview.noReasons")}</span>
        ) : n.reasons.length === 0 ? null : (
          <ul className="m-0 list-none p-0 text-[13px]">
            {/* Per i ruoli mancanti: quali sono e «Assegna», che apre l'editor in «Persone e ruoli» (PeopleRoles.tsx). */}
            {n.reasons.map((r) =>
              r === "missing_roles" && n.missing_roles.length > 0 ? (
                <li key={r} className="flex flex-wrap items-center gap-x-2 gap-y-1">
                  {t("roles.missingReason", { roles: n.missing_roles.map((m) => m.name).join(", ") })}
                  <AssignRoleButton refKey={refKey} role={n.missing_roles[0].key} name={n.missing_roles[0].name} />
                </li>
              ) : r === "spend_ahead" && n.spend_ahead ? (
                <li key={r} data-testid="motivo-spesa-avanti">
                  {t("projects.governance.reason.spendAhead", {
                    spent: n.spend_ahead.consumption_pct,
                    done: n.spend_ahead.progress_pct,
                  })}
                </li>
              ) : r === "plan_over_budget" && n.plan_money ? (
                <li key={r} data-testid="motivo-piano-oltre-budget">
                  {t("planMoney.over", { over: moneyExact(planOver(n.plan_money), n.budget?.currency) })}
                </li>
              ) : r === "past_target" && !n.end && n.margin_days != null ? (
                <li key={r} data-testid="motivo-scadenza-passata">
                  {t("projects.governance.reason.pastTargetNoPlan", { days: Math.abs(n.margin_days) })}
                </li>
              ) : (
                <li key={r}>{t(`projects.overview.reason.${r}`)}</li>
              ),
            )}
          </ul>
        )}
        <GatesWaiting data={data} />
        <ReportNote refKey={refKey} signal={n.signal} />
      </div>
      {/* Budget non approvato: subito dopo lo stato, prima dei numeri. */}
      <BudgetMissing data={data} refKey={refKey} />
      {(showProgress || nm || n.baseline_end || n.end || n.margin_days != null) && (
        <dl className="m-0 grid grid-cols-1 gap-x-8 gap-y-5 sm:grid-cols-2 lg:grid-cols-4">
          {showProgress && (
            <Stat label={t("projects.overview.progress")}>
              <span className="tabular text-[24px] font-bold leading-none">{Math.round(n.progress)}%</span>
              <ProgressBar percent={n.progress} className="mt-1" />
              <span className="text-[12.5px] text-muted">
                {t("projects.overview.progressSub", { done: n.work_packages_done, total: n.work_packages })}
              </span>
            </Stat>
          )}
          {nm && (
            <Stat label={t("projects.overview.nextMilestone")}>
              <ItemLink itemKey={nm.key} title={nm.title} />
              <span className="tabular text-[13px]">
                {date(nm.date)}
                {nm.days_late > 0 && (
                  <span className="ml-2 font-semibold text-danger">
                    {t("projects.common.daysLate", { count: nm.days_late })}
                  </span>
                )}
              </span>
            </Stat>
          )}
          {n.baseline_end ? (
            <Stat label={t("projects.overview.baseline")} term="baseline">
              {n.variance_days != null && (
                <span className={`tabular text-[18px] font-semibold ${n.end_over_tolerance ? "text-danger" : ""}`}>
                  {t("projects.baseline.variance", {
                    sign: n.variance_days > 0 ? "+" : n.variance_days < 0 ? "−" : "",
                    count: Math.abs(n.variance_days),
                  })}
                  {n.variance_pct != null && n.variance_pct !== 0 && (
                    <span className="ml-2 text-[13px] font-normal text-muted">
                      {t("projects.baseline.variancePct", {
                        pct: n.variance_pct > 0 ? `+${n.variance_pct}` : `${n.variance_pct}`,
                      })}
                    </span>
                  )}
                </span>
              )}
              <span className="tabular text-[12.5px] text-muted">
                {t("projects.baseline.endOf", { number: n.baseline ?? 0, date: date(n.baseline_end) })}
              </span>
              {n.budget_variance_pct != null && (
                <span
                  className={`tabular text-[12.5px] ${n.budget_over_tolerance ? "font-semibold text-danger" : "text-muted"}`}
                >
                  {t("projects.baseline.budgetVariance", {
                    pct: n.budget_variance_pct > 0 ? `+${n.budget_variance_pct}` : `${n.budget_variance_pct}`,
                  })}
                </span>
              )}
              {n.end && (
                <span className="tabular text-[12.5px] text-muted">
                  {t("projects.overview.forecast")}: {date(n.end)}
                </span>
              )}
            </Stat>
          ) : (
            n.end && (
              <Stat label={t("projects.cruscotto.head.end")}>
                <span className="tabular text-[18px] font-semibold">{date(n.end)}</span>
              </Stat>
            )
          )}
          {n.margin_days != null && (
            <Stat label={t("projects.overview.margin")}>
              <span className={`tabular font-semibold ${n.margin_days < 0 ? "text-danger" : ""}`}>
                {n.margin_days < 0
                  ? t("projects.overview.marginMinus", { count: Math.abs(n.margin_days) })
                  : t("projects.overview.marginPlus", { count: n.margin_days })}
              </span>
              {n.target && n.target_kind && (
                <span className="tabular text-[12.5px] text-muted">
                  {t(`projects.overview.target.${n.target_kind}`, { date: date(n.target) })}
                </span>
              )}
            </Stat>
          )}
        </dl>
      )}
    </section>
  );
}

/** Gruppo chiuso con il titolo; una volta aperto dall'utente resta aperto. */
function Details({ title, testId, children }: { title: string; testId: string; children: ReactNode }) {
  return (
    <details className="group flex flex-col" data-testid={testId}>
      <summary className="flex min-h-[44px] cursor-pointer list-none items-baseline justify-between border-b-2 border-rule pb-1.5 md:min-h-0 [&::-webkit-details-marker]:hidden">
        <span className="label m-0">
          <span aria-hidden="true" className="mr-1.5 inline-block w-2 text-muted group-open:rotate-90">
            ›
          </span>
          {title}
        </span>
      </summary>
      <div className="flex flex-col gap-7 pt-4">{children}</div>
    </details>
  );
}

/** I cancelli di fase in attesa di approvazione, con da quanto e chi decide: nel semaforo, e da soli col piano vuoto. */
function GatesWaiting({ data }: { data: Overview }) {
  const t = useT();
  const waitingGates = data.phases.filter((p) => p.gate_enabled && p.gate_status === "pending");
  if (waitingGates.length === 0) return null;
  return (
    <ul className="m-0 list-none p-0 text-[13px]" data-testid="semaforo-cancelli">
      {waitingGates.map((p) => (
        <li key={p.id}>
          {p.gate_since && daysSince(p.gate_since) > 0
            ? t("projects.overview.gateWaiting", { phase: p.name, count: daysSince(p.gate_since) })
            : t("projects.overview.gateWaitingToday", { phase: p.name })}
          {p.gate_deciders && p.gate_deciders.length > 0
            ? ` · ${t("projects.overview.gateDecides", { names: p.gate_deciders.join(", ") })}`
            : ""}
        </li>
      ))}
    </ul>
  );
}

/** Le change request da decidere con il loro motivo, scadenza e budget chiesti: chi decide li legge qui, senza aprire il piano. */
function OpenChangeRequests({ refKey }: { refKey: string }) {
  const t = useT();
  const q = useQuery({
    queryKey: projectKeys.changeRequests(refKey),
    queryFn: () => projectsApi.changeRequests(refKey),
  });
  const open = (q.data?.items ?? []).filter((c) => c.status === "draft" || c.status === "pending");
  if (open.length === 0) return null;
  return (
    <ul
      className="m-0 flex list-none flex-col gap-2 p-0"
      aria-label={t("projects.governance.cr.openTitle")}
      data-testid="panoramica-change-request"
    >
      {open.map((c) => (
        <li key={c.id} className="flex flex-col gap-1 border-b border-hair py-1.5">
          <span className="flex flex-wrap items-baseline gap-x-2">
            <ItemLink itemKey={c.key} />
            <span className="min-w-0 break-words font-semibold">{c.title}</span>
          </span>
          <span className="min-w-0 break-words text-[13px]" data-testid="panoramica-cr-motivo">
            <span className="label mr-1.5 text-muted">{t("projects.governance.cr.reason")}</span>
            {c.reason || <span className="text-muted">{t("projects.governance.cr.noReason")}</span>}
          </span>
          <ChangeScope cr={c} />
          <CRProposal cr={c} />
        </li>
      ))}
    </ul>
  );
}

function Stat({ label, term, children }: { label: string; term?: TermKey; children: ReactNode }) {
  return (
    <div className="flex min-w-0 flex-col gap-1">
      <dt className="label flex items-center gap-1 text-muted">
        {label}
        {term && <TermHint k={term} />}
      </dt>
      <dd className="m-0 flex flex-col gap-1">{children}</dd>
    </div>
  );
}

function Block({ title, term, children }: { title: string; term?: TermKey; children: ReactNode }) {
  return (
    <section className="flex min-w-0 flex-col gap-2" aria-label={title}>
      <SectionTitle aside={term ? <TermHint k={term} /> : undefined}>{title}</SectionTitle>
      {children}
    </section>
  );
}

function LateRow({ item }: { item: ItemRef }) {
  const t = useT();
  return (
    <li className="flex flex-wrap items-center justify-between gap-x-3 border-b border-hair py-1">
      <ItemLink itemKey={item.key} title={item.title} />
      <span className="tabular text-[12.5px] font-semibold text-danger">
        {t("projects.common.daysLate", { count: item.days_late })}
      </span>
    </li>
  );
}

/** Ultimi status report del progetto (passo 5): lo storico si apre dalla scheda «Stato». */
function ReportsBlock({ refKey, onTab }: { refKey: string; onTab: (t: TabKey) => void }) {
  const t = useT();
  const q = useQuery({
    queryKey: ["status-reports", refKey],
    enabled: moduleOn(useMe().data, "demand"),
    queryFn: () => projectReports.list(refKey),
    retry: false,
  });
  const items = q.data?.items ?? [];
  const sent = items.filter((r) => r.status === "submitted").slice(0, 3);
  const draft = items.some((r) => r.status === "draft");
  const sc = q.data?.schedule;
  // Senza niente da leggere il report si scrive dalla scheda «Stato».
  if (!q.error && sent.length === 0 && !draft && !sc?.overdue) return null;
  return (
    <Block title={t("projects.passo5.report.title")}>
      <div data-testid="panoramica-report" className="flex flex-col gap-2">
        {sent.length > 0 && (
          <ul className="m-0 list-none p-0">
            {sent.map((r) => (
              <li key={r.id} className="flex flex-wrap items-center gap-x-3 border-b border-hair py-1.5 text-[13px]">
                <RagMark value={r.overall as RAG} />
                <span className="tabular">{date(r.period_end)}</span>
                <span className="min-w-0 flex-1 truncate text-muted">{r.sections.summary}</span>
                <span className="text-[12px] text-muted">
                  {r.acknowledged_at ? t("projects.passo5.report.seen") : t("projects.passo5.report.unseen")}
                </span>
              </li>
            ))}
          </ul>
        )}
        {draft && <p className="m-0 text-[12.5px] font-semibold">{t("projects.passo5.report.draft")}</p>}
        {sc?.overdue && (
          <p className="m-0 text-[12.5px] font-semibold text-danger">{t("work.statusreports.reportLate")}</p>
        )}
        {sc?.next_due && !sc.overdue && (
          <p className="m-0 text-[12.5px] text-muted">
            {t("projects.passo5.report.next", { date: date(sc.next_due) })}
          </p>
        )}
        <ErrorNote error={q.error} />
        <button type="button" className="btn mt-1 self-start touch-44" onClick={() => onTab("status")}>
          {q.data?.can_edit ? t("projects.passo5.report.write") : t("projects.passo5.report.open")}
        </button>
      </div>
    </Block>
  );
}
