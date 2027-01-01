import { RaceLine } from "./RaceLine";
import { CabInbox } from "../cab/CabFile";
import { moduleOn } from "../../modules";
// «Da fare»: una sola pagina con ciò che aspetta la persona. Sezioni: decisioni,
// valutazioni, verifiche e requisiti, impatti del mio team, timesheet e report, menzioni, e la parte
// «Oggi» con il lavoro assegnato, il timer per elemento e il totale del giorno. Si progetta prima per
// il telefono (375 px): ogni riga è una carta e i pulsanti sono da 44 px. I numeri delle righe vengono
// dalle stesse fonti delle altre pagine (graduatoria, valutazioni, requisiti): nessun calcolo qui.
import { SEV_NAME } from "../../api/vulnApi";
import { useStateName } from "../../lib/stateLabels";
import { useEffect, useMemo, useRef, useState, type FormEvent } from "react";
import { Link } from "@tanstack/react-router";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { api, collab } from "../../api";
import { PageHeader, useMe } from "../../shell";
import { opensGovernance } from "../../lib/orgReach";
import { StalledApprovalsNote, useStalledApprovals } from "../approvals/StalledApprovals";
import { useSetup } from "../setup/SetupStrip";
import { Gruppo, useLargo } from "../../components/tidy";
import { ElementTitle, ErrorNote, Loading, ago, euro } from "../../components/ui";
import { useT } from "../../i18n/react";
import { environmentName } from "../../components/environments";
import { fmtDate, fmtDateTime, fmtNumber } from "../../i18n/format";
import {
  todoApi,
  type Decision,
  type Todo,
  type TodoDecision,
  type TodoImpact,
  type TodoReport,
  type TodoReview,
  type TodoVerify,
  type TodoWeek,
} from "../../api/todoApi";
import { Describe } from "./Notifications";
import { Card, CardRow, Chip, DoneNote, Section, SECTION_ID, useRefreshTodo, type DoneMsg } from "./TodoParts";
import { BenefitDeadlines } from "../demand/Benefits";
import { Focus } from "./Priority";
import { openAssigned } from "./priorityTasks";
import { MORE_SECTIONS, MoreSections, sectionItems, waitingFor } from "./TodoSections";
import { ConditionsInput, emptyCondition } from "../committees/ConditionsInput";
import type { ConditionInput } from "../../api/committeesApi";
import { CONDITIONS_ID, TodoConditions } from "./TodoConditions";
import { AGENDA_ID, DaFareAgenda } from "../agenda/DaFareAgenda";
import { tempoApi, addDays, dayName, isoDay, mondayOf, parseDay, totalText, weekLabel } from "../../api/tempoApi";
import { fmtMinutes, workApi, type MyItem } from "../../api/workApi";
import { useTypeNames } from "../../api/typesApi";
import { AccessTodo } from "../access/AccessTodo";
import { accessApi } from "../../api/accessApi";
import { ProgramEntry } from "../programs/ProgramEntry";
import { WhoYouAreForRegia } from "./TodoRole";
import { StalledProjects, OnlyRows } from "./TodoStalled";
import { proposalTitle } from "../../api/fourEyesApi";
import { BudgetDecision } from "../budget/BudgetDecision";
import { CrToDecide } from "../change/CrToDecide";
import type { Proposal } from "../../lib/fourEyesModel";

export function DaFare() {
  const t = useT();
  const todo = useQuery({ queryKey: ["todo"], queryFn: todoApi.todo });
  const data = todo.data;
  const total = data?.counts.total ?? 0;
  const active = useMe().data;
  const withWork = moduleOn(active, "work");
  const mine = useQuery({ queryKey: ["work", "me"], queryFn: workApi.mine, enabled: withWork });
  const todayItems = useMemo(() => openAssigned(mine.data?.items ?? []), [mine.data]);
  const [msg, setMsg] = useState<DoneMsg>("");

  return (
    <>
      <PageHeader
        path={t("todo.path")}
        title={t("todo.title")}
        nota={
          <p className="m-0 text-muted" aria-live="polite">
            {todo.isPending ? (
              t("todo.loading")
            ) : total > 0 ? (
              <strong className="text-fg">{t("todo.summaryDetail", { n: total })}</strong>
            ) : (
              ""
            )}
            {!!data?.counts.waiting && (
              <span className="ml-2 inline-block">{t("todo.waitCount", { n: data.counts.waiting })}</span>
            )}
            {data && todayItems.length > 0 && <> {t("todo.stuckOnes.summaryWork", { count: todayItems.length })}</>}
            <DoneNote msg={msg} />
          </p>
        }
        actions={
          <>
            <ProgramEntry />
            <Link to="/notifications" className="btn no-underline">
              {t("todo.activity")}
            </Link>
          </>
        }
      />
      <div className="ux-todo flex flex-col gap-3 px-4 pb-12 md:gap-4 md:px-7">
        <WhoYouAreForRegia todo={data} />
        <CabInbox />
        <ErrorNote error={todo.error} />
        {todo.isPending && <Loading className="text-muted" />}
        {data && total > 0 && <JumpBar data={data} hasToday={withWork && todayItems.length > 0} />}
        <div className="grid min-w-0 grid-cols-1 gap-x-10 gap-y-3 xl:grid-cols-[minmax(0,64rem)_minmax(220px,280px)]">
          {data && <DaSapere data={data} />}
          <div className="flex min-w-0 flex-col gap-5 xl:col-start-1 xl:row-start-1">
            {data && (
              <>
                {total === 0 && <EmptyDone data={data} work={withWork ? todayItems.length : 0} />}
                {data.counts.more && <p className="m-0 text-[12.5px] text-muted">{t("todo.more")}</p>}
                {/* Il lavoro di oggi (storie, task, bug assegnati) è il lavoro vero: in cima, non in fondo. */}
                {withWork && todayItems.length > 0 && <Today items={todayItems} loading={false} />}
                <Focus data={data} work={todayItems} />
                {moduleOn(active, "demand") && <BenefitDeadlines />}
                <Decisions items={data.decisions} onDone={setMsg} />
                <MoreSections data={data} only={["requests", "meetings", "deadlines", "risks"]} onDone={setMsg} />
                <TodoConditions items={data.conditions ?? []} />
                <DaFareAgenda items={data.agenda ?? []} />
                <Reviews items={data.reviews} />
                <Verifications items={data.verifications} />
                <Impacts items={data.impacts} />
                <MoreSections data={data} only={["projects"]} onDone={setMsg} />
                <StalledProjects items={data.stalled ?? []} />
                <TimeAndReports weeks={data.time} reports={data.reports} />
                <MoreSections
                  data={data}
                  only={["tests", "security", "audit", "checks", "setup", "readings", "audit_watch", "waiting"]}
                  onDone={setMsg}
                />
                <Mentions data={data} />
                <ConfigChanges items={data.config_proposals} />
                <AccessTodo />
              </>
            )}
            {withWork && todayItems.length === 0 && <Today items={todayItems} loading={mine.isPending} />}
          </div>
        </div>
      </div>
    </>
  );
}

/**
 * «Da sapere»: ciò che non è lavoro della persona ma può servire (approvazioni ferme, vulnerabilità senza
 * assegnatario, DevSecOps, rilasci, finestre di seduta, la guida di avvio). Di lato quando c'è spazio; altrimenti in
 * una riga chiudibile sopra l'elenco, così la prima cosa da fare resta in vista.
 */
function DaSapere({ data }: { data: Todo }) {
  const t = useT();
  const largo = useLargo();
  const ferme = useStalledApprovals();
  const avvio = useSetup(useMe().data);
  const u = data.unowned_vulns;
  const righe = (data.quiet_windows ?? 0) > 0 || !!data.releases || !!data.to_decide;
  const n = [ferme > 0, !!u, (data.quiet_windows ?? 0) > 0, !!data.releases, !!data.to_decide, !!avvio].filter(
    Boolean,
  ).length;
  if (n === 0) return null;
  const corpo = (
    <div className="flex flex-col gap-3 text-[13px]">
      <StalledApprovalsNote />
      {u && (
        <p className="m-0" data-testid="vulnerabilita-senza-assegnatario">
          {t("todo.unowned.text", { count: u.open })}
          {u.critical > 0 && (
            <>
              {" "}
              <span className="font-semibold text-danger">{t("todo.unowned.critical", { count: u.critical })}</span>
            </>
          )}{" "}
          <Link to="/devsecops/vulnerabilities" className="text-accent underline">
            {t("todo.unowned.link")}
          </Link>
        </p>
      )}
      {righe && <OnlyRows data={data} />}
      {avvio && (
        <p className="m-0 flex flex-wrap items-baseline gap-x-3" data-testid="avvio-striscia">
          <span>{t("settings.avvio.striscia.testo", { done: avvio.done, total: avvio.total })}</span>
          <Link to="/settings/setup" className="text-accent underline max-md:py-2">
            {t("settings.avvio.striscia.open")}
          </Link>
          <button type="button" className="touch-44 text-muted underline" onClick={avvio.hide}>
            {t("setupGuide.homeStart.doNotShow")}
          </button>
        </p>
      )}
    </div>
  );
  if (largo)
    return (
      <aside aria-labelledby="da-sapere-t" className="flex min-w-0 flex-col gap-2 xl:col-start-2 xl:row-start-1">
        <h2 id="da-sapere-t" className="label m-0 border-b border-hair py-1">
          {t("todo.mustKnow")}
        </h2>
        {corpo}
      </aside>
    );
  return (
    <Gruppo
      id="da-sapere"
      title={t("todo.mustKnow")}
      count={n}
      recap={
        u && u.critical > 0 ? (
          <span className="font-semibold text-danger">{t("todo.mustKnow.critiche", { count: u.critical })}</span>
        ) : undefined
      }
    >
      {corpo}
    </Gruppo>
  );
}

// Modifiche alla configurazione che aspettano la mia approvazione (quattro occhi): «Cosa cambia» sta nella
// pagina della proposta; qui basta riconoscerle e aprirle.
function ConfigChanges({ items }: { items: Proposal[] }) {
  const t = useT();
  return (
    <Section
      id={SECTION_ID.config}
      title={t("settings.quattroOcchi.todo.title")}
      count={items.length}
      hint={t("settings.quattroOcchi.todo.hint")}
    >
      {items.map((p) => (
        <Card key={p.id}>
          <CardRow
            main={
              <div className="flex flex-col gap-0.5" data-testid="dafare-modifica">
                <span className="text-[15px] font-semibold">{proposalTitle(p)}</span>
                <span className="text-[12.5px] text-muted">
                  {t("settings.quattroOcchi.row.by", { name: p.proposed_by ?? "—" })} · {fmtDateTime(p.proposed_at)}
                </span>
              </div>
            }
            actions={
              <Link to="/settings/proposals/$id" params={{ id: p.id }} className="btn touch-44 self-start no-underline">
                {t("settings.quattroOcchi.todo.open")}
              </Link>
            }
          />
        </Card>
      ))}
    </Section>
  );
}

const WORK_TYPES = ["epic", "story", "task", "bug"];

// ---------------------------------------------------------------------
// Struttura

/** L'ordine delle sezioni nella pagina, per la barra dei salti. */
const ORDER: string[] = [
  SECTION_ID.decisions,
  SECTION_ID.requests,
  SECTION_ID.meetings,
  SECTION_ID.deadlines,
  SECTION_ID.risks,
  CONDITIONS_ID,
  AGENDA_ID,
  SECTION_ID.reviews,
  SECTION_ID.verify,
  SECTION_ID.impacts,
  SECTION_ID.projects,
  SECTION_ID.time,
  SECTION_ID.tests,
  SECTION_ID.security,
  SECTION_ID.audit,
  SECTION_ID.checks,
  SECTION_ID.setup,
  SECTION_ID.readings,
  SECTION_ID.auditWatch,
  SECTION_ID.waiting,
  SECTION_ID.mentions,
  SECTION_ID.config,
];

function JumpBar({ data, hasToday }: { data: Todo; hasToday: boolean }) {
  const t = useT();
  const c = data.counts;
  const hoursOn = moduleOn(useMe().data, "timesheet");
  // La revisione degli accessi sta a parte: il conteggio «N cose aspettano te» (/todo/count) non la comprende.
  const access = useQuery({ queryKey: ["access", "mine"], queryFn: accessApi.mine, staleTime: 30_000 });
  const accessN = (access.data?.items ?? []).filter((i) => i.decision === "pending").length;
  const items = [
    { id: SECTION_ID.decisions, label: t("todo.jumpTo.decisions"), n: c.decisions },
    { id: SECTION_ID.reviews, label: t("todo.jumpTo.reviews"), n: c.reviews },
    { id: SECTION_ID.verify, label: t("todo.jumpTo.verify"), n: c.verifications },
    { id: SECTION_ID.impacts, label: t("todo.jumpTo.impacts"), n: c.impacts },
    { id: SECTION_ID.time, label: t(hoursOn ? "todo.jumpTo.time" : "todo.jumpTo.reports"), n: c.time + c.reports },
    { id: SECTION_ID.mentions, label: t("todo.jumpTo.mentions"), n: c.mentions },
    { id: SECTION_ID.config, label: t("todo.jumpTo.config"), n: c.config_changes },
    // Le sezioni aggiunte, nell'ordine della pagina.
    ...MORE_SECTIONS.map((x) => ({
      id: x.id,
      label: t(`todo.jumpTo.${x.key}` as const),
      n:
        x.key === "checks" || x.key === "setup"
          ? sectionItems(data, x.key).length
          : ((c[x.key as keyof typeof c] as number | undefined) ?? 0),
    })),
    { id: CONDITIONS_ID, label: t("todo.jumpTo.conditions"), n: c.conditions ?? 0 },
    { id: AGENDA_ID, label: t("todo.jumpTo.agenda"), n: c.agenda ?? 0 },
  ]
    .filter((x) => x.n > 0)
    .sort((a, b) => ORDER.indexOf(a.id) - ORDER.indexOf(b.id));
  if (accessN > 0) items.push({ id: "revisioni-accessi", label: t("todo.jumpTo.access"), n: accessN });
  if (hasToday) items.unshift({ id: SECTION_ID.today, label: t("todo.sec.today"), n: 0 });
  // Con una sezione sola la barra ripeterebbe il titolo che sta subito sotto: serve per saltare tra più sezioni.
  const [expanded, setExpanded] = useState(false);
  if (items.length < 2) return null;
  const compact = items.length > 6;
  return (
    <nav aria-label={t("todo.jump")} className="ux-jumps" data-testid="dafare-salti">
      {(compact && !expanded ? items.slice(0, 5) : items).map((x) => (
        <a
          key={x.id}
          href={`#${x.id}`}
          className="inline-flex min-h-11 shrink-0 items-center gap-1.5 whitespace-nowrap text-[13.5px] text-fg no-underline hover:text-accent hover:underline md:min-h-7"
        >
          {x.label}
          {x.n > 0 && <span className="font-mono text-[12px] font-semibold text-accent tabular">{x.n}</span>}
        </a>
      ))}
      {compact && (
        <button
          type="button"
          className="touch-44 text-[13px] font-semibold text-accent hover:underline"
          aria-expanded={expanded}
          onClick={() => setExpanded(!expanded)}
        >
          {expanded ? t("ux.jumpLess") : t("ux.jumpMore", { n: items.length - 5 })}
        </button>
      )}
    </nav>
  );
}

function EmptyDone({ data, work }: { data: Todo; work: number }) {
  const t = useT();
  const governance = opensGovernance(useMe().data);
  const m = data.next_meeting;
  const u = data.unowned_vulns;
  // Con vulnerabilità senza assegnatario «Hai finito» sarebbe falso: niente è tuo, ma c'è da fare.
  // Con lavoro aperto o rilasci in corso nemmeno «Niente è assegnato a te» sarebbe vero.
  const open = work > 0 || (data.releases?.planned ?? 0) > 0 || (data.to_decide?.count ?? 0) > 0;
  const title =
    work > 0
      ? t("todo.empty.titleWork")
      : u
        ? t("todo.empty.titleUnowned")
        : open
          ? t("todo.empty.titleUnowned")
          : t("todo.empty.title");
  return (
    <section
      aria-label={title}
      className={`flex max-w-2xl flex-col gap-2 border-l-2 pl-4 ${u || open ? "border-flag" : "border-ok"}`}
    >
      <h2 className="m-0 text-[19px] font-bold">{title}</h2>
      {m && (
        <p className="m-0">
          {t("todo.empty.next", {
            body: m.body,
            when: fmtDateTime(m.at, { day: "numeric", month: "short", hour: "2-digit", minute: "2-digit" }),
          })}
        </p>
      )}
      <p className="m-0 flex flex-wrap gap-x-4 gap-y-1 text-[12.5px]">
        <Link to="/notifications" className="text-accent underline">
          {t("todo.empty.activity")}
        </Link>
        {governance && (
          <Link to="/governance" className="text-accent underline">
            {t("todo.empty.governance")}
          </Link>
        )}
      </p>
    </section>
  );
}

// ---------------------------------------------------------------------
// Decisioni

const DECISIONS: {
  key: Decision;
  label: "todo.decision.approved" | "todo.decision.conditions" | "todo.decision.deferred" | "todo.decision.rejected";
  quiet?: boolean;
}[] = [
  { key: "approved", label: "todo.decision.approved" },
  { key: "approved_with_conditions", label: "todo.decision.conditions" },
  { key: "deferred", label: "todo.decision.deferred", quiet: true },
  { key: "rejected", label: "todo.decision.rejected", quiet: true },
];

/**
 * Che cosa si decide: la stessa richiesta può aspettare due decisioni, il budget e
 * il passaggio di fase, e prima le distingueva solo la riga «Fase: Budget 2026 · v2».
 */
export function decisionWhat(
  t: ReturnType<typeof useT>,
  d: Pick<TodoDecision, "approval_subject" | "stage" | "is_request">,
): string | null {
  switch (d.approval_subject) {
    case "budget": {
      const m = /(\d{4})\D.*?\bv(\d+)/.exec(d.stage);
      return m ? t("todo.tasks.decision.budget", { year: m[1], version: m[2] }) : t("todo.tasks.decision.budgetPlain");
    }
    case "budget_transfer":
      return t("todo.tasks.decision.transfer");
    case "change_request":
      return t("todo.tasks.decision.change");
    case "stage_gate":
      return d.is_request ? t("todo.tasks.decision.request") : null;
    default:
      return null;
  }
}

/** Override, deroghe e cancelli: chi chiede, su quale applicazione e versione, perché e per quanto. */
function DecisionContext({ c }: { c: NonNullable<TodoDecision["context"]> }) {
  const t = useT();
  const rows: [string, string][] = [];
  if (c.application)
    rows.push([
      t("todo.ctx.application"),
      [c.application, c.environment && environmentName(c.environment), c.version].filter(Boolean).join(" · "),
    ]);
  if (c.requirement) rows.push([t("todo.ctx.requirement"), c.requirement]);
  if (c.reason) rows.push([t("todo.ctx.reason"), c.reason]);
  if (c.compensating) rows.push([t("todo.ctx.compensating"), c.compensating]);
  if (c.hours) rows.push([t("todo.ctx.duration"), t("todo.ctx.hours", { count: c.hours })]);
  if (c.until) rows.push([t("todo.ctx.until"), fmtDate(c.until)]);
  if (c.documents?.length)
    rows.push([
      t("todo.ctx.documents"),
      c.documents
        .map((x) => `${x.title}: ${x.approved ? t("todo.ctx.docApproved") : t("todo.ctx.docMissing")}`)
        .join(" · "),
    ]);
  if (c.phase)
    rows.push([
      t("todo.ctx.ifApproved"),
      c.next_phase ? t("todo.ctx.nextPhase", { phase: c.next_phase }) : t("todo.ctx.lastPhase"),
    ]);
  if (c.requested_by) rows.push([t("todo.ctx.requestedBy"), c.requested_by]);
  if (rows.length === 0) return null;
  return (
    <dl
      className="m-0 flex max-w-2xl flex-col gap-0.5 border-l-2 border-hair pl-3 text-[13px]"
      data-testid="decisione-contesto"
    >
      {rows.map(([k, v]) => (
        <div key={k} className="flex flex-wrap gap-x-2">
          <dt className="text-muted">{k}</dt>
          <dd className="m-0 [overflow-wrap:anywhere]">{v}</dd>
        </div>
      ))}
    </dl>
  );
}

function Decisions({ items, onDone }: { items: TodoDecision[]; onDone: (m: DoneMsg) => void }) {
  const t = useT();
  const cases = new Set(items.map((d) => d.element_id || d.step_id)).size;
  return (
    <Section
      id={SECTION_ID.decisions}
      title={t("todo.sec.decisions")}
      count={items.length}
      hint={cases < items.length ? t("todo.unique", { steps: items.length, cases }) : t("todo.hint.decisions")}
    >
      {items.map((d) => (
        <DecisionCard key={d.step_id} d={d} onDone={onDone} />
      ))}
    </Section>
  );
}

/** Dove si legge (e si decide) ciò che si approva: la scheda dell'elemento o, per un trasferimento tra due aree, il budget. */
const doveSiDecide = (d: Pick<TodoDecision, "element_key">) =>
  d.element_key
    ? ({ to: "/e/$key", params: { key: d.element_key }, search: { tab: "approvals" } } as const)
    : ({ to: "/budget" } as const);

function DecisionCard({ d, onDone }: { d: TodoDecision; onDone: (m: DoneMsg) => void }) {
  const t = useT();
  const refresh = useRefreshTodo();
  const qc = useQueryClient();
  const [choice, setChoice] = useState<Decision | null>(null);
  const [text, setText] = useState("");
  // Le condizioni una per una, con chi le soddisfa e la scadenza (come in seduta).
  const [conds, setConds] = useState<ConditionInput[]>([emptyCondition()]);
  const input = useRef<HTMLInputElement>(null);
  const form = useRef<HTMLFormElement>(null);
  const withConds = choice === "approved_with_conditions";
  const decide = useMutation({
    mutationFn: ({ decision, note }: { decision: Decision; note: string }) =>
      todoApi.decide(d.step_id, decision, note, decision === "approved_with_conditions" ? conds : undefined),
    onSuccess: (_r, v) => {
      onDone({
        text: t("todo.decision.done", {
          key: d.element_key || d.title,
          decision: t(`todo.decision.result.${v.decision}` as const),
        }),
        link: d.element_key
          ? {
              label: t("todo.tasks.done.open", { key: d.element_key }),
              to: "/e/$key",
              params: { key: d.element_key },
            }
          : undefined,
      });
      setChoice(null);
      setText("");
      setConds([emptyCondition()]);
      // La carta decisa esce subito: l'elenco intero si ricalcola dopo, e sotto carico ci mette secondi.
      qc.setQueryData<Todo>(["todo"], (old) =>
        old ? { ...old, decisions: old.decisions.filter((x) => x.step_id !== d.step_id) } : old,
      );
      refresh();
    },
  });
  useEffect(() => {
    if (choice === "approved_with_conditions")
      form.current?.querySelector<HTMLInputElement>("[data-testid=condizioni-input] input")?.focus();
    else if (choice) input.current?.focus();
  }, [choice]);
  // D'ufficio la motivazione serve sempre: si scrive qui, senza un secondo riquadro dopo «Invia».
  const needsText = choice !== null && (!!d.by_admin || (choice !== "approved" && !withConds));
  const condsOk = conds.some((c) => c.text.trim());
  const submit = (e: FormEvent) => {
    e.preventDefault();
    if (!choice || decide.isPending) return;
    if (needsText && !text.trim()) return;
    if (withConds && !condsOk) return;
    decide.mutate({ decision: choice, note: text.trim() });
  };
  const noteLabel = d.by_admin
    ? t("separation.byAdmin.why")
    : choice === "approved" || withConds
      ? t("todo.note.optional")
      : t("todo.note.reason");
  const cum = d.cumulative_cents;
  const what = decisionWhat(t, d);
  const changeBox = d.change ? (
    <div className="flex flex-col gap-1 border-l-2 border-hair pl-3 text-[13px]" data-testid="decisione-change">
      {d.change.reason && (
        <p className="m-0 whitespace-pre-wrap">
          <span className="label mr-1.5 text-muted">{t("todo.change.reason")}</span>
          {d.change.reason}
        </p>
      )}
      {d.change.proposed_end && (
        <p className="m-0">
          <span className="label mr-1.5 text-muted">{t("todo.change.end")}</span>
          {d.change.current_target
            ? t("todo.change.fromTo", { from: fmtDate(d.change.current_target), to: fmtDate(d.change.proposed_end) })
            : fmtDate(d.change.proposed_end)}
        </p>
      )}
      {d.change.proposed_budget_cents != null && (
        <p className="m-0">
          <span className="label mr-1.5 text-muted">{t("todo.change.budget")}</span>
          {d.change.current_budget_cents != null
            ? t("todo.change.fromTo", {
                from: euro(d.change.current_budget_cents),
                to: euro(d.change.proposed_budget_cents),
              })
            : euro(d.change.proposed_budget_cents)}
        </p>
      )}
      {!d.change.reason && !d.change.proposed_end && d.change.proposed_budget_cents == null && (
        <p className="m-0 text-muted">{t("todo.change.none")}</p>
      )}
    </div>
  ) : null;
  return (
    <Card label={d.element_key || d.title}>
      <div className="flex flex-col gap-0.5">
        {what && (
          <span className="text-[12px] font-semibold text-muted" data-testid="decisione-cosa">
            {what}
          </span>
        )}
        <span className="flex flex-wrap items-baseline gap-x-2.5 gap-y-0.5">
          {d.element_key && (
            <Link
              to="/e/$key"
              params={{ key: d.element_key }}
              search={{ tab: "approvals" }}
              className="font-mono text-[12.5px] font-medium text-accent no-underline hover:underline max-md:py-2"
            >
              {d.element_key}
            </Link>
          )}
          {/* Un trasferimento tra due aree non riguarda nessuna richiesta: si apre nel budget per area. */}
          <Link
            {...doveSiDecide(d)}
            className="touch-44 inline-flex items-center text-[15px] font-semibold text-fg no-underline hover:underline"
          >
            {d.title}
          </Link>
        </span>
        {/* In cima la risposta che serve allo sponsor: entra nel budget dell'anno, sì o no (decisione del 10/12). */}
        {d.race && d.approval_subject !== "budget" && <RaceLine race={d.race} />}
        {!d.race && d.funded != null && cum != null && d.budget_cents != null && (
          <span
            className={`text-[14px] font-semibold ${d.funded ? "text-ok" : "text-danger"}`}
            data-testid="decisione-budget-anno"
          >
            {d.funded
              ? d.budget_cents === 0
                ? t("todo.decision.fundedZero")
                : t("todo.decision.inBudgetYes", { cum: euro(cum), budget: euro(d.budget_cents) })
              : d.budget_cents === 0
                ? t("todo.decision.inBudgetNoZero")
                : t("todo.decision.inBudgetNo", { cum: euro(cum), budget: euro(d.budget_cents) })}
          </span>
        )}
        {d.summary && (
          <span className="max-w-2xl text-[13px] [overflow-wrap:anywhere]" data-testid="decisione-sommario">
            {d.summary}
            {d.summary.length >= 240 ? "…" : ""}
          </span>
        )}
        <span className="text-[12.5px] text-muted">
          {t("todo.decision.stage", { stage: d.stage })}
          {d.body ? ` · ${t("todo.decision.body", { body: d.body })}` : ""} ·{" "}
          {waitingFor(d.requested_at)
            ? t("todo.decision.waiting", { ago: waitingFor(d.requested_at)! })
            : ago(d.requested_at)}
        </span>
      </div>
      <div className="flex flex-wrap gap-1.5">
        {d.on_behalf_of && <Chip tone="flag">{t("substitutes.decide.onBehalf", { name: d.on_behalf_of })}</Chip>}
        {d.by_admin && <Chip tone="flag">{t("separation.dafare")}</Chip>}
        {/* Un cancello di fase non ha importo: niente «Importo 0 €». */}
        {/* L'importo detto per nome: il budget da approvare non è la stima della richiesta. */}
        {d.amount_cents != null && d.amount_cents > 0 && (
          <Chip>
            {t(
              d.approval_subject === "budget"
                ? "todo.decision.amountBudget"
                : d.approval_subject === "budget_transfer"
                  ? "separation.transfer.importo"
                  : "todo.decision.amountEstimate",
              { amount: euro(d.amount_cents) },
            )}
          </Chip>
        )}
        {d.mandatory && <Chip tone="flag">{t("todo.decision.mandatory")}</Chip>}
        {d.reviews_mandatory_open > 0 && (
          <Chip tone="flag">{t("todo.decision.reviewsOpen", { count: d.reviews_mandatory_open })}</Chip>
        )}
        {d.requirements_to_accept > 0 && (
          <Chip tone="flag">{t("todo.decision.requirementsOpen", { count: d.requirements_to_accept })}</Chip>
        )}
      </div>
      {/* Punteggio e posizione a richiesta, spiegati (decisione del 10/12: in cima il sì o no sul budget). */}
      {(d.score != null || d.position != null) && (
        <details className="text-[13px]" data-testid="decisione-graduatoria">
          <summary className="cursor-pointer text-accent max-md:py-2.5">{t("todo.decision.whyRank")}</summary>
          <ul className="m-0 mt-1 flex list-none flex-col gap-0.5 p-0">
            {d.score != null && (
              <li>{t("todo.decision.scoreExplained", { score: fmtNumber(d.score, { maximumFractionDigits: 1 }) })}</li>
            )}
            {d.position != null && (
              <li>{t("todo.decision.positionExplained", { pos: d.position, total: d.rank_total })}</li>
            )}
            {d.race || d.funded == null ? null : (
              <>
                {cum != null && d.budget_cents != null && d.budget_cents > 0 && (
                  <li>{t("todo.decision.cumExplained", { cum: euro(cum), budget: euro(d.budget_cents) })}</li>
                )}
                <li className="text-muted">{t("todo.decision.cutExplained")}</li>
              </>
            )}
          </ul>
        </details>
      )}
      {d.context && <DecisionContext c={d.context} />}
      {/* Chi decide un'eccezione vede che cosa non si correggerebbe, perché e fino a quando. */}
      {d.vuln_exception && (
        <div className="flex flex-col gap-1 border-l-2 border-hair pl-3 text-[13px]" data-testid="decisione-eccezione">
          <p className="m-0">
            <span className="font-mono font-semibold">{d.vuln_exception.code}</span>
            {" · "}
            {t("todo.exc.until", { date: fmtDate(d.vuln_exception.until) })}
            {d.vuln_exception.requested_by ? ` · ${t("todo.exc.by", { name: d.vuln_exception.requested_by })}` : ""}
          </p>
          <p className="m-0 whitespace-pre-wrap">
            <span className="label mr-1.5 text-muted">{t("todo.change.reason")}</span>
            {d.vuln_exception.reason}
          </p>
          <p className="m-0 whitespace-pre-wrap">
            <span className="label mr-1.5 text-muted">{t("todo.exc.compensating")}</span>
            {d.vuln_exception.compensating || <span className="text-muted">{t("todo.exc.noCompensating")}</span>}
          </p>
          <div className="flex flex-col gap-0.5">
            <span className="label text-muted">{t("todo.exc.findings", { count: d.vuln_exception.total })}</span>
            <ul className="m-0 flex list-none flex-col gap-0.5 p-0">
              {d.vuln_exception.findings.map((f) => (
                <li key={f.id} className="min-w-0 break-words">
                  <span className="font-mono">{f.cve}</span>
                  {f.package ? ` · ${f.package}` : ""}
                  {" · "}
                  <span className={f.severity === "critical" ? "font-semibold text-danger" : ""}>
                    {SEV_NAME[f.severity] ?? f.severity}
                  </span>
                </li>
              ))}
            </ul>
            {d.vuln_exception.total > d.vuln_exception.findings.length && (
              <span className="text-[12.5px] text-muted">
                {t("todo.exc.more", { count: d.vuln_exception.total - d.vuln_exception.findings.length })}
              </span>
            )}
          </div>
        </div>
      )}
      {/* Chi decide una change request legge il motivo e che cosa cambia senza aprire il progetto. */}
      {d.approval_subject === "change_request" ? (
        <CrToDecide projectKey={d.element_key} stage={d.stage} fallback={changeBox} />
      ) : (
        changeBox
      )}
      {/* Chi decide un budget ne vede le righe e il confronto con la versione precedente. */}
      <BudgetDecision stepId={d.approval_subject === "budget" ? d.step_id : undefined}>
        {d.inline_decision ? (
          <>
            <div
              role="group"
              aria-label={t("todo.decision.group", { key: d.element_key || d.title })}
              className="flex flex-wrap gap-2"
            >
              {DECISIONS.filter((x) => d.element_key || x.key !== "approved_with_conditions").map((x) => (
                <button
                  key={x.key}
                  type="button"
                  aria-pressed={choice === x.key}
                  className={`btn ${x.quiet ? "btn-quiet" : ""} ${choice === x.key ? "btn-primary" : ""}`}
                  onClick={() => setChoice(choice === x.key ? null : x.key)}
                >
                  {t(d.by_admin && x.key === "approved" ? "separation.byAdmin.approve" : x.label)}
                </button>
              ))}
            </div>
            {choice && (
              <form ref={form} onSubmit={submit} className="flex flex-wrap items-center gap-2">
                {withConds && (
                  <div className="min-w-0 basis-full">
                    <ConditionsInput value={conds} onChange={setConds} />
                  </div>
                )}
                <label className="flex min-w-0 flex-[1_1_260px] flex-col gap-1">
                  <span className="label text-muted">{noteLabel}</span>
                  <input
                    ref={input}
                    className="field"
                    value={text}
                    maxLength={2000}
                    required={needsText}
                    onChange={(e) => setText(e.target.value)}
                    onKeyDown={(e) => {
                      if (e.key === "Escape") setChoice(null);
                    }}
                  />
                </label>
                <span className="flex items-end gap-2 self-end">
                  <button
                    className="btn btn-primary"
                    disabled={decide.isPending || (needsText && !text.trim()) || (withConds && !condsOk)}
                  >
                    {decide.isPending ? t("todo.decision.sending") : t("todo.decision.send")}
                  </button>
                  <button type="button" className="btn btn-quiet" onClick={() => setChoice(null)}>
                    {t("todo.cancel")}
                  </button>
                </span>
                <OutcomeNote d={d} choice={choice} />
              </form>
            )}
            <ErrorNote error={decide.error} />
          </>
        ) : (
          <div className="flex flex-col items-start gap-1.5">
            <p className="m-0 text-[12.5px] text-muted">{t("todo.decision.packageFirst")}</p>
            <Link {...doveSiDecide(d)} className="btn btn-primary no-underline">
              {t("todo.decision.openPackage")}
            </Link>
          </div>
        )}
      </BudgetDecision>
    </Card>
  );
}

/** Cosa succede con l'esito scelto, come la configurazione dell'iter l'ha stabilito (la fase d'arrivo e chi la segue). */
function OutcomeNote({ d, choice }: { d: TodoDecision; choice: Decision }) {
  const t = useT();
  const to = choice === "rejected" ? d.to_reject : choice === "deferred" ? d.to_defer : d.to_approve;
  if (d.approval_subject !== "stage_gate") {
    // Fuori dallo stage-gate «Rinvia» non dice da solo cosa succede: lo si scrive.
    // Un'eccezione respinta non «chiude» nulla: le vulnerabilità tornano da correggere.
    if (d.approval_subject === "vuln_exception") {
      return choice === "rejected" || choice === "deferred" ? (
        <p className="m-0 basis-full text-[12.5px] text-muted" data-testid="decisione-esito">
          {t(choice === "rejected" ? "todo.exc.rejectExplain" : "todo.exc.deferExplain")}
        </p>
      ) : null;
    }
    return choice === "deferred" ? (
      <p className="m-0 basis-full text-[12.5px] text-muted" data-testid="decisione-esito">
        {t(d.approval_subject === "exception" ? "todo.postpone.deroga" : "todo.postpone.altro")}
      </p>
    ) : null;
  }
  const text = to
    ? choice === "rejected"
      ? t("todo.hints.esito.reject", { phase: to })
      : choice === "deferred"
        ? t("todo.hints.esito.defer", { phase: to })
        : choice === "approved_with_conditions"
          ? t("todo.hints.esito.conditions", { phase: to })
          : t("todo.hints.esito.approve", { phase: to })
    : choice === "rejected"
      ? t("todo.hints.esito.rejectStay")
      : choice === "deferred"
        ? t("todo.hints.esito.deferStay")
        : t("todo.hints.esito.approveStay");
  return (
    <p className="m-0 basis-full text-[12.5px] text-muted" data-testid="decisione-esito">
      {text}
    </p>
  );
}

// ---------------------------------------------------------------------
// Valutazioni e verifiche

function Reviews({ items: all }: { items: TodoReview[] }) {
  const t = useT();
  // Le più in ritardo prima (a parità resta l'ordine di arrivo).
  const items = useMemo(() => [...all].sort((a, b) => Math.max(b.late_days, 0) - Math.max(a.late_days, 0)), [all]);
  return (
    <Section id={SECTION_ID.reviews} title={t("todo.sec.reviews")} count={items.length} hint={t("todo.hint.reviews")}>
      {items.map((r) => (
        <Card key={`${r.role}-${r.id}`} label={r.key}>
          <CardRow
            main={
              <>
                <span className="flex flex-wrap items-baseline gap-x-2.5">
                  <Link
                    to="/assessments/$key"
                    params={{ key: r.key }}
                    className="font-mono text-[12.5px] font-medium text-accent no-underline hover:underline max-md:py-2"
                  >
                    {r.key}
                  </Link>
                  <Link
                    to="/assessments/$key"
                    params={{ key: r.key }}
                    className="touch-44 inline-flex items-center text-[15px] font-semibold text-fg no-underline hover:underline md:min-h-0"
                  >
                    {r.type_name}
                    {r.application ? ` · ${r.application}` : ""}
                  </Link>
                </span>
                <span className="flex flex-wrap items-center gap-x-2 gap-y-1">
                  <span className="text-[12.5px] text-muted">
                    {r.request_key} {r.request_title} · {t("todo.review.team", { team: r.team })}
                  </span>
                  <span className="flex flex-wrap gap-1.5">
                    <Chip tone={r.role === "dispute" ? "flag" : ""}>
                      {r.role === "dispute"
                        ? t("todo.review.dispute")
                        : r.role === "compile"
                          ? t("todo.review.compile")
                          : t("todo.review.exam")}
                    </Chip>
                    {r.mandatory && <Chip tone="flag">{t("todo.review.mandatory")}</Chip>}
                    {r.required_missing > 0 && (
                      <Chip tone="flag">{t("todo.review.missing", { count: r.required_missing })}</Chip>
                    )}
                    {r.due_on && (
                      <Chip tone={r.late_days > 0 ? "danger" : ""}>
                        {t("todo.review.due", { date: fmtDate(r.due_on) })}
                      </Chip>
                    )}
                    {r.late_days > 0 && <Chip tone="danger">{t("todo.review.late", { count: r.late_days })}</Chip>}
                  </span>
                </span>
              </>
            }
            actions={
              <Link to="/assessments/$key" params={{ key: r.key }} className="btn touch-44 no-underline">
                {r.role === "dispute"
                  ? t("todo.review.openDispute")
                  : r.role === "compile"
                    ? t("todo.review.openCompile")
                    : t("todo.review.openExam")}
              </Link>
            }
          />
        </Card>
      ))}
    </Section>
  );
}

function Verifications({ items }: { items: TodoVerify[] }) {
  const t = useT();
  return (
    <Section id={SECTION_ID.verify} title={t("todo.sec.verify")} count={items.length} hint={t("todo.hint.verify")}>
      {items.map((v) => (
        <Card key={v.requirement_id + v.impact_key} label={v.requirement_key}>
          <CardRow
            main={
              <>
                <span className="flex flex-wrap items-baseline gap-x-2.5">
                  <Link
                    to="/e/$key"
                    params={{ key: v.requirement_key }}
                    search={{ tab: "details" }}
                    className="font-mono text-[12.5px] font-medium text-accent no-underline hover:underline max-md:py-2"
                  >
                    {v.requirement_key}
                  </Link>
                  <Link
                    to="/e/$key"
                    params={{ key: v.requirement_key }}
                    search={{ tab: "details" }}
                    className="touch-44 inline-flex items-center text-[15px] font-semibold text-fg no-underline hover:underline md:min-h-0"
                  >
                    {v.title}
                  </Link>
                </span>
                <span className="flex flex-wrap items-center gap-x-2 gap-y-1">
                  <span className="text-[12.5px] text-muted">
                    {v.application} <span className="font-mono">{v.impact_key}</span> · {v.request_key}{" "}
                    {v.request_title}
                  </span>
                  <span className="flex flex-wrap gap-1.5">
                    {v.category && <Chip>{v.category}</Chip>}
                    {v.team && <Chip>{t("todo.review.team", { team: v.team })}</Chip>}
                    {v.implemented_by && <Chip>{t("todo.verify.by", { name: v.implemented_by })}</Chip>}
                    <Chip>{t("todo.verify.since", { ago: ago(v.since) })}</Chip>
                  </span>
                </span>
              </>
            }
            actions={
              <Link
                to="/e/$key"
                params={{ key: v.requirement_key }}
                search={{ tab: "details" }}
                className="btn touch-44 no-underline"
              >
                {t("todo.verify.open")}
              </Link>
            }
          />
        </Card>
      ))}
    </Section>
  );
}

// ---------------------------------------------------------------------
// Impatti del mio team

function Impacts({ items }: { items: TodoImpact[] }) {
  const t = useT();
  return (
    <Section id={SECTION_ID.impacts} title={t("todo.sec.impacts")} count={items.length} hint={t("todo.hint.impacts")}>
      {items.map((i) => (
        <ImpactCard key={i.id} i={i} />
      ))}
    </Section>
  );
}

function ImpactCard({ i }: { i: TodoImpact }) {
  const t = useT();
  const stateName = useStateName();
  const refresh = useRefreshTodo();
  const [mode, setMode] = useState<null | "estimate" | "reject">(null);
  const [text, setText] = useState(i.effort_days != null ? String(i.effort_days).replace(".", ",") : "");
  const accept = i.transitions.find((x) => x.forward);
  const reject = i.transitions.find((x) => !x.forward && x.comment_required);
  const blocked = accept?.blocked?.[0];
  const run = useMutation({
    mutationFn: async () => {
      if (mode === "estimate") {
        const days = parseFloat(text.replace(",", "."));
        await api.updateImpact(i.id, { estimate_effort_days: days });
      } else if (mode === "reject" && reject) {
        await api.transition(i.id, reject.to, text.trim());
      }
    },
    onSuccess: () => {
      setMode(null);
      refresh();
    },
  });
  const acceptNow = useMutation({ mutationFn: () => api.transition(i.id, accept!.to), onSuccess: refresh });
  const days = parseFloat(text.replace(",", "."));
  const valid = mode === "estimate" ? Number.isFinite(days) && days >= 0 : text.trim() !== "";
  const free = i.free_days;
  const over = free != null && i.effort_days != null && i.effort_days > free;
  return (
    <Card label={i.key}>
      <div className="flex flex-col gap-0.5">
        <span className="flex flex-wrap items-baseline gap-x-2.5">
          <Link
            to="/e/$key"
            params={{ key: i.key }}
            className="font-mono text-[12.5px] font-medium text-accent no-underline hover:underline max-md:py-2"
          >
            {i.key}
          </Link>
          <Link
            to="/e/$key"
            params={{ key: i.key }}
            className="touch-44 inline-flex items-center text-[15px] font-semibold text-fg no-underline hover:underline"
          >
            {i.application}
          </Link>
        </span>
        <span className="text-[12.5px] text-muted">
          {i.request_key} {i.request_title}
          {i.team ? ` · ${t("todo.review.team", { team: i.team })}` : ""}
        </span>
      </div>
      <div className="flex flex-wrap gap-1.5">
        <Chip>{t("todo.impact.state", { state: stateName(i.state) })}</Chip>
        <Chip tone={i.effort_days == null ? "flag" : ""}>
          {i.effort_days == null
            ? t("todo.impact.noEstimate")
            : t("todo.impact.days", {
                count: i.effort_days,
                days: fmtNumber(i.effort_days, { maximumFractionDigits: 2 }),
              })}
        </Chip>
        {i.from && i.to && <Chip>{t("todo.impact.period", { from: fmtDate(i.from), to: fmtDate(i.to) })}</Chip>}
        {free != null && i.capacity_days != null ? (
          <Chip tone={over ? "danger" : "ok"}>
            {t("todo.impact.capacity", {
              free: fmtNumber(free, { maximumFractionDigits: 1 }),
              capacity: fmtNumber(i.capacity_days, { maximumFractionDigits: 1 }),
              weeks: t("todo.impact.weeks", { count: i.weeks }),
            })}
          </Chip>
        ) : (
          <Chip>{t("todo.impact.noCapacity")}</Chip>
        )}
      </div>
      {over && (
        <p className="m-0 text-[12.5px] text-danger">
          {t("todo.impact.over", {
            days: fmtNumber((i.effort_days ?? 0) - (free ?? 0), { maximumFractionDigits: 1 }),
          })}
        </p>
      )}
      <div className="flex flex-wrap gap-2">
        {accept && (
          <button
            className="btn btn-primary"
            disabled={!!blocked || acceptNow.isPending}
            title={blocked}
            aria-describedby={blocked ? `blocco-${i.id}` : undefined}
            onClick={() => acceptNow.mutate()}
          >
            {t("todo.impact.accept")}
          </button>
        )}
        {i.can_estimate && (
          <button
            className="btn"
            aria-pressed={mode === "estimate"}
            onClick={() => {
              setMode(mode === "estimate" ? null : "estimate");
              setText(i.effort_days != null ? String(i.effort_days).replace(".", ",") : "");
            }}
          >
            {t("todo.impact.estimate")}
          </button>
        )}
        {reject && (
          <button
            className="btn btn-quiet"
            aria-pressed={mode === "reject"}
            onClick={() => {
              setMode(mode === "reject" ? null : "reject");
              setText("");
            }}
          >
            {t("todo.impact.reject")}
          </button>
        )}
        {!accept && !reject && !i.can_estimate && (
          <Link to="/e/$key" params={{ key: i.key }} className="btn no-underline">
            {t("todo.impact.open")}
          </Link>
        )}
      </div>
      {blocked && (
        <p id={`blocco-${i.id}`} className="m-0 text-[12.5px] text-muted">
          {blocked}
        </p>
      )}
      {mode && (
        <form
          className="flex flex-wrap items-end gap-2"
          onSubmit={(e) => {
            e.preventDefault();
            if (valid && !run.isPending) run.mutate();
          }}
        >
          <label className="flex min-w-0 flex-[1_1_200px] flex-col gap-1">
            <span className="label text-muted">
              {mode === "estimate" ? t("todo.impact.estimateLabel") : t("todo.impact.reasonLabel")}
            </span>
            <input
              autoFocus
              className="field"
              inputMode={mode === "estimate" ? "decimal" : "text"}
              value={text}
              onChange={(e) => setText(e.target.value)}
              onKeyDown={(e) => e.key === "Escape" && setMode(null)}
            />
          </label>
          <button className="btn btn-primary" disabled={!valid || run.isPending}>
            {mode === "estimate" ? t("todo.impact.saveEstimate") : t("todo.decision.send")}
          </button>
          <button type="button" className="btn btn-quiet" onClick={() => setMode(null)}>
            {t("todo.cancel")}
          </button>
        </form>
      )}
      <ErrorNote error={run.error ?? acceptNow.error} />
    </Card>
  );
}

// ---------------------------------------------------------------------
// Tempo e status report

function TimeAndReports({ weeks, reports }: { weeks: TodoWeek[]; reports: TodoReport[] }) {
  const t = useT();
  const refresh = useRefreshTodo();
  const hoursOn = moduleOn(useMe().data, "timesheet");
  const [note, setNote] = useState("");
  // Dopo «Invia» la riga sparisce: resta scritto a chi è andata la settimana, con «Annulla» (ritira l'invio).
  const [sent, setSent] = useState<{ week: string; who: string } | null>(null);
  const submit = useMutation({
    mutationFn: (w: TodoWeek) => tempoApi.submit(w.week),
    onSuccess: (ts, w) => {
      setNote("");
      setSent({ week: w.week, who: ts.submit_to?.join(", ") || t("work.timesheet.approverFallback") });
      refresh();
    },
  });
  const undo = useMutation({
    mutationFn: (week: string) => tempoApi.withdraw(week),
    onSuccess: () => {
      setSent(null);
      setNote(t("todo.time.sendUndone"));
      refresh();
    },
  });
  return (
    <Section
      id={SECTION_ID.time}
      title={t(hoursOn ? "todo.sec.time" : "todo.sec.reports")}
      count={weeks.length + reports.length}
      keep={!!note || !!sent}
      hint={t(hoursOn ? "todo.hint.time" : "todo.hint.reports")}
    >
      <li className="list-none" role="status">
        {note && <span className="text-ok">{note}</span>}
        {sent && (
          <span className="flex flex-wrap items-center gap-2" data-testid="settimana-inviata">
            <span className="text-ok">{t("todo.time.sentTo", { week: weekLabel(sent.week), who: sent.who })}</span>
            <button type="button" className="btn py-1" disabled={undo.isPending} onClick={() => undo.mutate(sent.week)}>
              {t("todo.time.undoSend")}
            </button>
          </span>
        )}
      </li>
      {weeks.map((w) => (
        <Card key={`${w.kind}-${w.member_id ?? "me"}-${w.week}`} label={weekLabel(w.week)}>
          <CardRow
            main={
              <>
                <span className="text-[15px] font-semibold">
                  {w.kind === "submit"
                    ? t("todo.time.submit", { week: weekLabel(w.week), time: totalText(w.minutes) })
                    : w.kind === "correction"
                      ? t("todo.time.correction", {
                          member: w.member ?? "",
                          week: weekLabel(w.week),
                          reason: w.reason ?? "",
                        })
                      : t("todo.time.approve", {
                          member: w.member ?? "",
                          week: weekLabel(w.week),
                          time: totalText(w.minutes),
                        })}
                </span>
              </>
            }
            actions={
              w.kind === "submit" && (
                <div className="flex flex-wrap gap-2">
                  <button className="btn btn-primary" disabled={submit.isPending} onClick={() => submit.mutate(w)}>
                    {t("todo.time.sendButton")}
                  </button>
                  <Link to="/time" search={{ week: w.week }} className="btn btn-quiet no-underline">
                    {t("todo.time.open")}
                  </Link>
                </div>
              )
            }
          />
          {w.kind === "approve" && <DecideWeek week={w} onDone={setNote} />}
          {w.kind === "correction" && <CorrectWeek week={w} onDone={setNote} />}
        </Card>
      ))}
      {reports.map((r) => (
        <Card key={r.id} label={r.key}>
          <CardRow
            main={
              <>
                <div className="flex flex-col gap-0.5">
                  <span className="flex flex-wrap items-baseline gap-x-2.5">
                    <Link
                      to="/e/$key"
                      params={{ key: r.key }}
                      search={{ tab: "status" }}
                      className="font-mono text-[12.5px] font-medium text-accent no-underline hover:underline max-md:py-2"
                    >
                      {r.key}
                    </Link>
                    <Link
                      to="/e/$key"
                      params={{ key: r.key }}
                      search={{ tab: "status" }}
                      className="touch-44 inline-flex items-center text-[15px] font-semibold text-fg no-underline hover:underline"
                    >
                      {t("todo.report.title", { title: r.title })}
                    </Link>
                  </span>
                </div>
                <div className="flex flex-wrap gap-1.5">
                  <Chip tone={r.late ? "danger" : ""}>
                    {r.late
                      ? t("todo.report.late", { date: fmtDate(r.due) })
                      : t("todo.report.due", { date: fmtDate(r.due) })}
                  </Chip>
                  {r.draft && <Chip>{t("todo.report.draft")}</Chip>}
                </div>
              </>
            }
            actions={
              <Link
                to="/e/$key"
                params={{ key: r.key }}
                search={{ tab: "status" }}
                className="btn self-start no-underline"
              >
                {r.draft ? t("todo.report.continue") : t("todo.report.write")}
              </Link>
            }
          />
        </Card>
      ))}
      <li className="list-none">
        <ErrorNote error={submit.error ?? undo.error} />
      </li>
    </Section>
  );
}

/**
 * Correzione chiesta su una settimana approvata (come in /time): «Riapri la settimana», con un motivo
 * facoltativo, oppure «Lascia chiusa» con il motivo. Non è una settimana da approvare.
 */
function CorrectWeek({ week: w, onDone }: { week: TodoWeek; onDone: (msg: string) => void }) {
  const t = useT();
  const refresh = useRefreshTodo();
  const qc = useQueryClient();
  const [mode, setMode] = useState<"reopen" | "keep" | null>(null);
  const [reason, setReason] = useState("");
  const member = w.member ?? "";
  const act = useMutation({
    mutationFn: async (m: "reopen" | "keep") => {
      if (m === "reopen") await tempoApi.reopen(w.member_id!, w.week, reason.trim());
      else await tempoApi.declineCorrection(w.member_id!, w.week, reason.trim());
    },
    onSuccess: (_r, m) => {
      onDone(t(m === "reopen" ? "todo.time.reopened" : "todo.time.keptClosed", { member }));
      setMode(null);
      setReason("");
      qc.invalidateQueries({ queryKey: ["tempo"] });
      refresh();
    },
  });
  const id = `corr-${w.member_id}-${w.week}`;
  const ok = mode === "reopen" || reason.trim().length > 0;
  return (
    <>
      {mode ? (
        <form
          className="flex max-w-xl flex-col gap-2"
          onSubmit={(e) => {
            e.preventDefault();
            if (ok && !act.isPending) act.mutate(mode);
          }}
        >
          <label htmlFor={`${id}-motivo`} className="text-[14px] font-semibold">
            {t(mode === "reopen" ? "todo.time.reopenReason" : "todo.time.keepReason")}
          </label>
          <textarea
            id={`${id}-motivo`}
            autoFocus
            rows={2}
            className="field"
            required={mode === "keep"}
            value={reason}
            onChange={(e) => setReason(e.target.value)}
            onKeyDown={(e) => e.key === "Escape" && setMode(null)}
          />
          <div className="flex flex-wrap gap-2">
            <button type="submit" className="btn btn-primary" disabled={!ok || act.isPending}>
              {t(mode === "reopen" ? "todo.time.reopen" : "todo.time.keepClosed")}
            </button>
            <button type="button" className="btn" onClick={() => setMode(null)}>
              {t("todo.ts.cancel")}
            </button>
          </div>
        </form>
      ) : (
        <div className="flex flex-wrap gap-2">
          <button className="btn btn-primary" onClick={() => setMode("reopen")}>
            {t("todo.time.reopen")}
          </button>
          <button className="btn" onClick={() => setMode("keep")}>
            {t("todo.time.keepClosed")}
          </button>
          <Link to="/time" search={{ week: w.week, person: w.member_id }} className="btn btn-quiet no-underline">
            {t("todo.ts.open")}
          </Link>
        </div>
      )}
      <ErrorNote error={act.error} />
    </>
  );
}

/** Decisione sul timesheet di un'altra persona, in linea: approva, oppure respingi con il motivo. */
function DecideWeek({ week: w, onDone }: { week: TodoWeek; onDone: (msg: string) => void }) {
  const t = useT();
  const refresh = useRefreshTodo();
  const [rejecting, setRejecting] = useState(false);
  const [reason, setReason] = useState("");
  const [missing, setMissing] = useState(false);
  const member = w.member ?? "";
  const decide = useMutation({
    mutationFn: (approve: boolean) =>
      tempoApi.decide(w.member_id!, w.week, approve, approve ? undefined : reason.trim()),
    onSuccess: (_, approve) => {
      onDone(t(approve ? "todo.ts.approved" : "todo.ts.rejected", { member }));
      refresh();
    },
  });
  const submitReject = (e: FormEvent) => {
    e.preventDefault();
    if (!reason.trim()) return setMissing(true);
    decide.mutate(false);
  };
  const days = w.days ?? [];
  const id = `ts-${w.member_id}-${w.week}`;
  return (
    <>
      {days.some((m) => m > 0) && (
        <details className="text-[14px]">
          <summary className="touch-44 inline-flex cursor-pointer items-center text-accent">
            {t("todo.ts.detail")}
          </summary>
          <ul className="m-0 flex list-none flex-wrap gap-x-4 gap-y-1 p-0 tabular">
            {days.map((m, i) =>
              m > 0 ? (
                <li key={i}>
                  <span className="text-muted">{dayName(parseDay(addDays(w.week, i)))}</span> {totalText(m)}
                </li>
              ) : null,
            )}
          </ul>
        </details>
      )}
      {rejecting ? (
        <form onSubmit={submitReject} noValidate className="flex max-w-xl flex-col gap-2">
          <label htmlFor={`${id}-motivo`} className="text-[14px] font-semibold">
            {t("todo.ts.reason")}
          </label>
          <textarea
            id={`${id}-motivo`}
            autoFocus
            rows={3}
            className="field"
            aria-required="true"
            aria-invalid={missing || undefined}
            aria-describedby={`${id}-aiuto`}
            value={reason}
            onChange={(e) => {
              setReason(e.target.value);
              setMissing(false);
            }}
            onKeyDown={(e) => {
              if (e.key === "Escape") {
                setRejecting(false);
                setMissing(false);
              }
            }}
          />
          <p id={`${id}-aiuto`} className={`m-0 text-[12.5px] ${missing ? "text-danger" : "text-muted"}`}>
            {missing ? t("todo.ts.reasonRequired") : t("todo.ts.reasonHint")}
          </p>
          <div className="flex flex-wrap gap-2">
            <button type="submit" className="btn btn-primary" disabled={decide.isPending}>
              {t("todo.ts.confirm")}
            </button>
            <button
              type="button"
              className="btn"
              onClick={() => {
                setRejecting(false);
                setMissing(false);
              }}
            >
              {t("todo.ts.cancel")}
            </button>
            {/* Mentre si scrive il motivo il timesheet resta a portata di mano. */}
            <Link to="/time" search={{ week: w.week, person: w.member_id }} className="btn btn-quiet no-underline">
              {t("todo.ts.open")}
            </Link>
          </div>
        </form>
      ) : (
        <div className="flex flex-wrap gap-2">
          <button className="btn btn-primary" disabled={decide.isPending} onClick={() => decide.mutate(true)}>
            {t("todo.ts.approve")}
          </button>
          <button className="btn" onClick={() => setRejecting(true)}>
            {t("todo.ts.reject")}
          </button>
          <Link to="/time" search={{ week: w.week, person: w.member_id }} className="btn btn-quiet no-underline">
            {t("todo.ts.open")}
          </Link>
        </div>
      )}
      <ErrorNote error={decide.error} />
    </>
  );
}

// ---------------------------------------------------------------------
// Menzioni

function Mentions({ data }: { data: Todo }) {
  const t = useT();
  const refresh = useRefreshTodo();
  const read = useMutation({ mutationFn: (id: string) => collab.markRead(id), onSuccess: refresh });
  return (
    <Section
      id={SECTION_ID.mentions}
      title={t("todo.sec.mentions")}
      count={data.mentions.length}
      hint={t("todo.hint.mentions")}
    >
      {data.mentions.map((n) => {
        const excerpt = typeof n.payload.excerpt === "string" ? n.payload.excerpt : "";
        return (
          <Card key={n.id} label={n.element_key}>
            <div className="flex flex-col gap-0.5">
              <span>
                <Describe n={n} />
              </span>
              {n.title && (
                <span className="text-[12.5px] text-muted">
                  <ElementTitle type={n.type} title={n.title} />
                </span>
              )}
              {excerpt && <span className="min-w-0 text-[12.5px] break-words text-muted">«{excerpt}»</span>}
              <time dateTime={n.created_at} className="text-[12px] text-muted">
                {ago(n.created_at)}
              </time>
            </div>
            <div className="flex flex-wrap gap-2">
              {n.element_key && (
                <Link
                  to="/e/$key"
                  params={{ key: n.element_key }}
                  hash="commenti"
                  onClick={() => read.mutate(n.id)}
                  className="btn btn-primary no-underline"
                >
                  {t("todo.mention.reply")}
                </Link>
              )}
              <button className="btn" disabled={read.isPending} onClick={() => read.mutate(n.id)}>
                {t("todo.mention.done")}
              </button>
            </div>
          </Card>
        );
      })}
    </Section>
  );
}

// ---------------------------------------------------------------------
// Oggi: lavoro assegnato, timer per elemento, totale del giorno

type Timer = { key: string; title: string; startedAt: number };
const timerKey = (member: string) => `regia.timer.${member}`;

function readTimer(member: string): Timer | null {
  try {
    const v = JSON.parse(localStorage.getItem(timerKey(member)) ?? "null");
    return v && typeof v.key === "string" && typeof v.startedAt === "number" ? v : null;
  } catch {
    return null;
  }
}
function writeTimer(member: string, v: Timer | null) {
  try {
    if (v) localStorage.setItem(timerKey(member), JSON.stringify(v));
    else localStorage.removeItem(timerKey(member));
  } catch {
    // Archiviazione non disponibile: il timer vale finché la pagina resta aperta.
  }
}

/** Quante voci del lavoro di oggi stanno in vista in cima a «Da fare». */
const OGGI_IN_VISTA = 3;

function Today({ items, loading }: { items: MyItem[]; loading: boolean }) {
  const t = useT();
  const stateName = useStateName();
  const tn = useTypeNames();
  const qc = useQueryClient();
  const me = useMe();
  const member = me.data?.active_tenant?.member_id ?? "";
  // A timesheet spento si vede il lavoro di oggi, senza cronometro né totale delle ore.
  const hoursOn = moduleOn(me.data, "timesheet");
  const week = mondayOf();
  const today = isoDay(new Date());
  const ts = useQuery({
    queryKey: ["tempo", "timesheet", "oggi", week],
    queryFn: () => tempoApi.timesheet(week),
    staleTime: 15_000,
    enabled: hoursOn,
  });
  const [timer, setTimer] = useState<Timer | null>(() => (member && hoursOn ? readTimer(member) : null));
  const [, tick] = useState(0);
  useEffect(() => {
    if (member) setTimer(hoursOn ? readTimer(member) : null);
  }, [member, hoursOn]);
  useEffect(() => {
    if (!timer) return;
    const id = window.setInterval(() => tick((n) => n + 1), 15_000);
    return () => window.clearInterval(id);
  }, [timer]);
  const [note, setNote] = useState("");
  const log = useMutation({
    mutationFn: async (tm: Timer) => {
      const minutes = Math.max(1, Math.round((Date.now() - tm.startedAt) / 60_000));
      await workApi.logTime(tm.key, { duration: `${minutes}m`, date: today });
      return { key: tm.key, minutes };
    },
    onSuccess: (r) => {
      setNote(t("todo.today.logged", { time: fmtMinutes(r.minutes), key: r.key }));
      qc.invalidateQueries({ queryKey: ["tempo"] });
      qc.invalidateQueries({ queryKey: ["todo"] });
      qc.invalidateQueries({ queryKey: ["work"] });
    },
  });
  const stop = () => {
    if (!timer) return;
    const tm = timer;
    writeTimer(member, null);
    setTimer(null);
    log.mutate(tm);
  };
  const start = (it: MyItem) => {
    if (timer) stop();
    const tm = { key: it.key, title: it.title, startedAt: Date.now() };
    writeTimer(member, tm);
    setTimer(tm);
    setNote("");
  };
  const submit = useMutation({
    mutationFn: () => tempoApi.submit(week),
    onSuccess: () => {
      qc.invalidateQueries({ queryKey: ["tempo"] });
      qc.invalidateQueries({ queryKey: ["todo"] });
    },
  });
  const sheet = ts.data;
  const day = sheet?.days.find((d) => d.date === today);
  const elapsed = timer ? Math.max(0, Math.round((Date.now() - timer.startedAt) / 60_000)) : 0;
  const canSubmit =
    !!sheet &&
    sheet.settings.require_approval &&
    (sheet.status === "draft" || sheet.status === "rejected") &&
    sheet.total > 0 &&
    sheet.editable;
  // In cima a «Da fare» il lavoro di oggi mostra le prime voci; tutte le altre stanno in «Il mio lavoro»
  // (collegamento «Tutti i …» sotto l'elenco).
  const shown = items.slice(0, OGGI_IN_VISTA);
  if (!loading && items.length === 0 && !timer && !sheet?.total) return null;
  return (
    <section
      id={SECTION_ID.today}
      aria-labelledby={`${SECTION_ID.today}-t`}
      className="flex scroll-mt-16 flex-col gap-3"
    >
      <h2 id={`${SECTION_ID.today}-t`} className="label m-0 border-b border-hair py-1">
        {t("todo.stuckOnes.workTitle")}
      </h2>
      {hoursOn && (
        <div className="flex flex-wrap items-center gap-x-5 gap-y-2" aria-live="polite">
          {day && (day.capacity > 0 || day.total > 0) && (
            <p className="m-0 text-[15px] font-semibold tabular" data-testid="today-total">
              {day.capacity > 0
                ? t("todo.today.total", { time: totalText(day.total), capacity: totalText(day.capacity) })
                : t("todo.recorded", { time: totalText(day.total) })}
            </p>
          )}
          {canSubmit && (
            <button className="btn" disabled={submit.isPending} onClick={() => submit.mutate()}>
              {t("todo.today.submit")}
            </button>
          )}
          {sheet && sheet.status === "submitted" && (
            <span className="text-[12.5px] text-muted">{t("todo.today.submitted")}</span>
          )}
          {note && <span className="text-[12.5px] text-ok">{note}</span>}
        </div>
      )}
      <ErrorNote error={log.error ?? submit.error} />
      {timer && (
        <div className="flex flex-wrap items-center gap-3 border border-accent px-3 py-2" role="status">
          <span className="min-w-0 flex-1 break-words">
            <span className="font-mono text-[12.5px] text-accent">{timer.key}</span> {timer.title}
          </span>
          <span className="font-mono tabular">{t("todo.today.running", { time: fmtMinutes(elapsed) })}</span>
          <button className="btn btn-primary" onClick={stop}>
            {t("todo.today.stop")}
          </button>
        </div>
      )}
      {loading && <Loading className="text-muted" rows={2} />}
      {!loading && items.length === 0 && <p className="m-0 text-muted">{t("todo.today.none")}</p>}
      <ul className="m-0 flex list-none flex-col p-0">
        {shown.map((it) => {
          const running = timer?.key === it.key;
          const loggable = hoursOn && WORK_TYPES.includes(it.type);
          const overdue = it.due != null && it.due < today;
          return (
            <li key={it.id} className="flex min-h-11 flex-wrap items-center gap-x-3 gap-y-1 border-b border-hair py-2">
              <Link
                to="/e/$key"
                params={{ key: it.key }}
                className="shrink-0 font-mono text-[12px] text-accent no-underline hover:underline"
              >
                {it.key}
              </Link>
              {/* Il titolo porta all'elemento, come la chiave. */}
              <Link
                to="/e/$key"
                params={{ key: it.key }}
                className="min-w-0 flex-[1_1_220px] break-words text-fg no-underline hover:underline"
              >
                <ElementTitle type={it.type} title={it.title} />
              </Link>
              <span className="flex shrink-0 flex-wrap items-center gap-2.5 text-[12px] text-muted">
                <span>{tn.name(it.type, it.type_name)}</span>
                <span>{stateName(it.state)}</span>
                {/* un documento in bozza è da scrivere e mandare in revisione: lo stato nudo non dice che cosa fare. */}
                {it.type === "page" && it.category === "todo" && (
                  <span className="font-medium text-fg" data-testid="today-doc-bozza">
                    {t("todo.today.docDraft")}
                  </span>
                )}
                {it.due && (
                  <span className={`tabular ${overdue ? "font-semibold text-danger" : ""}`}>
                    {overdue
                      ? t("todo.today.overdue", { date: fmtDate(it.due) })
                      : t("todo.today.due", { date: fmtDate(it.due) })}
                  </span>
                )}
                {loggable && (
                  <button
                    className={`btn py-1 ${running ? "btn-primary" : ""}`}
                    aria-label={
                      running ? t("todo.today.stopAria", { key: it.key }) : t("todo.today.startAria", { key: it.key })
                    }
                    onClick={() => (running ? stop() : start(it))}
                  >
                    {running ? t("todo.today.stop") : t("todo.today.start")}
                  </button>
                )}
              </span>
            </li>
          );
        })}
      </ul>
      {items.length > shown.length && (
        <Link to="/delivery/my-work" className="self-start text-[12.5px] text-accent underline">
          {t("todo.today.all", { count: items.length })}
        </Link>
      )}
    </section>
  );
}
