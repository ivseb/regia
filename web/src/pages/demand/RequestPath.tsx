// Percorso della richiesta (o dell'impatto), in cima alla scheda: dove siamo nel processo, chi è coinvolto,
// il lavoro che ne nasce, cosa succede dopo e «Cosa faccio adesso» per chi guarda. Una sola richiesta
// (requestPathApi.ts, internal/api/demand/request_path.go): tutto è calcolato dai dati configurati, niente è cablato qui.
// Telefono: la linea delle fasi va a capo dentro il pannello, nessuno scroll orizzontale.
import { useState } from "react";
import { Link } from "@tanstack/react-router";
import { useQuery } from "@tanstack/react-query";
import { api } from "../../api";
import { ErrorNote } from "../../components/ui";
import { Term } from "../../components/help";
import { lookup } from "../../i18n/core";
import { useT } from "../../i18n/react";
import { useStateName } from "../../lib/stateLabels";
import {
  pathApi,
  type PcNext,
  type PcTodo,
  type PcTrigger,
  type DependencyPath as PathData,
} from "../../api/requestPathApi";
import { useNarrow } from "../../components/timeline";
import type { TabKey } from "../elements/ElementPage";
import { PathGuides, ResumeOffer, VersionNotice } from "./RequestPathVersions";
import { FixRequestStage } from "./FixRequestStage";
import { openQuestions, useAnswering } from "./openQuestions";
import { todoText } from "./pathTodo";
import { InProduction } from "../work/InProduction";
import { describeCondition, type ValueNames } from "../processEditor/model";
import { announceRemedy } from "../../components/Remedy";
import { openRoleEditor } from "../../api/rolesApi";
import { Collapsible } from "../../components/Collapsible";

type Name = (name: string, labels?: Record<string, string> | null) => string;

/** compact: pannello chiuso in una riga anche su schermo largo (decisione in primo piano, «decisione prima»). */
export function PathPanel({
  refKey,
  onTab,
  compact = false,
}: {
  refKey: string;
  onTab: (t: TabKey) => void;
  compact?: boolean;
}) {
  const t = useT();
  const q = useQuery({ queryKey: ["element", refKey, "percorso"], queryFn: () => pathApi.get(refKey) });
  if (q.isPending) return null;
  if (!q.data) return <ErrorNote error={q.error} />;
  return (
    <PathBody
      p={q.data}
      onTab={onTab}
      compact={compact}
      label={t(q.data.type === "impact" ? "path.richiesta.titleImpact" : "path.richiesta.title")}
    />
  );
}

function PathBody({
  p,
  onTab,
  label,
  compact,
}: {
  p: PathData;
  onTab: (t: TabKey) => void;
  label: string;
  compact: boolean;
}) {
  const t = useT();
  const stateName = useStateName();
  const narrow = useNarrow();
  const [openNarrow, setOpenNarrow] = useState(false);
  const labelsOf = (name: string) => p.phases.find((x) => x.name === name)?.labels;
  const nm: Name = (name, labels) => stateName(name, labels ?? labelsOf(name));
  const line = p.phases.filter((x) => !x.off_path || x.status === "current");
  const meta = (
    <div className="flex flex-wrap items-baseline gap-x-3 gap-y-1">
      {!narrow && !compact && <h2 className="label m-0">{label}</h2>}
      <span className="text-[12px] text-muted">
        <Term k="fase">{t("path.richiesta.phases")}</Term>
      </span>
      {p.process && (
        <span className="text-[12px] text-muted">
          <Term k="processo">{t("path.richiesta.process", { name: p.process })}</Term>
        </span>
      )}
      {p.type === "impact" && (
        <Link
          to="/e/$key"
          params={{ key: p.request_key }}
          className="text-[12px] text-accent no-underline hover:underline"
        >
          {t("path.richiesta.ofRequest", { key: p.request_key })}
        </Link>
      )}
    </div>
  );
  const body = (
    <>
      <ol className="m-0 flex list-none flex-wrap gap-x-4 gap-y-1.5 p-0" aria-label={t("path.richiesta.phases")}>
        {line.map((ph, i) => (
          <li
            key={ph.name}
            aria-current={ph.status === "current" ? "step" : undefined}
            className="flex min-w-0 items-center gap-1.5 text-[13px]"
          >
            <span
              aria-hidden="true"
              className={`inline-block h-2.5 w-2.5 shrink-0 ${ph.status === "done" ? "bg-fg" : ph.status === "current" ? "bg-accent" : "border border-muted"}`}
            />
            <span className="font-mono text-[11px] text-muted tabular" aria-hidden="true">
              {String(i + 1).padStart(2, "0")}
            </span>
            <span
              className={`min-w-0 break-words ${ph.status === "current" ? "border-b-2 border-accent font-semibold" : ph.status === "done" ? "" : "text-muted"}`}
            >
              {nm(ph.name, ph.labels)}
            </span>
            <span className="sr-only">{t(`path.richiesta.phase.${ph.status}`)}</span>
          </li>
        ))}
      </ol>

      <VersionNotice p={p} />
      <ResumeOffer p={p} />
      <FixRequestStage p={p} />
      <Now p={p} onTab={onTab} />
      <PathGuides p={p} phaseName={nm(p.current)} />

      <div className="flex min-w-0 flex-col gap-2">
        <Involved p={p} onTab={onTab} />
        <Work p={p} />
        <Next p={p} nm={nm} />
      </div>
    </>
  );
  // Sul telefono, o quando la scheda aperta è la decisione, il pannello è chiuso: una riga con la fase e cosa
  // tocca a te, così la scheda sotto resta in vista.
  if (narrow || compact) {
    return (
      <section aria-label={label} className="min-w-0 border-b border-hair">
        <details open={openNarrow} onToggle={(e) => setOpenNarrow(e.currentTarget.open)}>
          <summary className="flex min-h-11 cursor-pointer flex-col justify-center gap-0.5 py-1.5">
            <span className="label text-muted">
              <span aria-hidden="true" className={`mr-1.5 inline-block w-2 ${openNarrow ? "rotate-90" : ""}`}>
                ›
              </span>
              {label} · {nm(p.current)}
            </span>
            <span className="text-[13.5px] font-semibold">{nowHeading(t, p)}</span>
          </summary>
          <div className="flex min-w-0 flex-col gap-4 pt-1 pb-3.5">
            {meta}
            {body}
          </div>
        </details>
      </section>
    );
  }
  return (
    <section aria-label={label} className="flex min-w-0 flex-col gap-3">
      {meta}
      {body}
    </section>
  );
}

/** Il budget si scrive sulla stima: finché la guarda qualcun altro, questa riga viene prima di «manca il budget». */
const waitsEstimate = (d: PcTodo) => d.kind === "wait_estimate" || d.kind === "wait_estimate_decision";

/** Prima ciò che si può fare subito; poi la stima attesa e i passaggi che dipendono da lei; in fondo ciò che fanno gli altri. */
function inOrder(todo: PcTodo[]): PcTodo[] {
  const place = (d: PcTodo) => (waitsEstimate(d) ? 1 : !d.mine ? 3 : d.kind === "unblock" ? 2 : 0);
  return todo.filter((d) => d.mine || d.kind !== "nothing").sort((a, b) => place(a) - place(b));
}

function nowHeading(t: ReturnType<typeof useT>, p: PathData): string {
  // Sollecitare o ritirare un'approvazione non è un obbligo: la testata lo dice a parole sue, non «Tocca a te».
  // Se prima si aspetta la stima e manca solo il budget, non c'è ancora niente da fare.
  const estimate = p.todo.some(waitsEstimate);
  const later = (d: PcTodo) => estimate && d.kind === "unblock" && d.missing?.length === 1;
  const mine = p.todo.some((d) => d.mine && d.kind !== "nudge_approval" && !later(d));
  const nudge = p.todo.some((d) => d.kind === "nudge_approval");
  const rest = p.todo.some((d) => !d.mine && d.kind !== "nothing");
  if (mine) return t("path.richiesta.now.mine");
  if (nudge) return t("path.richiesta.now.nudge");
  return rest ? t("path.richiesta.now.wait") : t("path.richiesta.now.nothing");
}

// ---------------------------------------------------------------------
// Cosa faccio adesso

function Now({ p, onTab }: { p: PathData; onTab: (t: TabKey) => void }) {
  const t = useT();
  const answering = useAnswering();
  const heading = nowHeading(t, p);
  const items = inOrder(p.todo);
  return (
    <div
      role="region"
      aria-label={t("path.richiesta.now.title")}
      className="flex flex-col gap-2 border-l-[3px] border-accent bg-sel/60 px-3 py-2.5"
    >
      <span className="text-[15px]">
        <span className="font-bold">{t("path.richiesta.now.title")}</span>{" "}
        <span className="text-muted">· {heading}</span>
      </span>
      {items.length > 0 && (
        <ul className="m-0 flex list-none flex-col gap-2 p-0">
          {items.map((d, i) => (
            <li key={`${d.kind}-${d.key}-${i}`} className="flex flex-wrap items-center gap-x-4 gap-y-1.5">
              <span className={`min-w-0 flex-1 basis-60 text-[13.5px] ${d.mine ? "" : "text-muted"}`}>
                {todoText(t, d)}
              </span>
              {!(answering && d.kind === "answer_questions") && (
                <TodoAction d={d} onTab={onTab} primary={i === 0 && !!d.mine} />
              )}
            </li>
          ))}
        </ul>
      )}
    </div>
  );
}

function TodoAction({
  d,
  onTab,
  primary,
}: {
  d: PcTodo;
  onTab: (t: TabKey) => void;
  /** Un solo pulsante pieno: il primo. */ primary: boolean;
}) {
  const text = lookup(`path.richiesta.act.${d.kind}`);
  if (!text) return null;
  const cls = `btn touch-44 ${primary ? "btn-primary" : d.mine ? "" : "btn-quiet"}`;
  if (d.link?.startsWith("/assessments/") && d.key) {
    return (
      <Link to="/assessments/$key" params={{ key: d.key }} className={`${cls} no-underline`}>
        {text}
      </Link>
    );
  }
  if (d.kind === "wait_project" && d.key) {
    return (
      <Link to="/e/$key" params={{ key: d.key }} className={`${cls} no-underline`}>
        {text}
      </Link>
    );
  }
  if (d.kind === "advance" || d.kind === "unblock") {
    return (
      <button
        type="button"
        className={cls}
        onClick={() => {
          window.scrollTo({ top: 0, behavior: "smooth" });
          document.querySelector<HTMLElement>("header button, header a")?.focus({ preventScroll: true });
        }}
      >
        {text}
      </button>
    );
  }
  if (d.kind === "name_estimator" && d.role) {
    return (
      <button type="button" className={cls} onClick={() => openRoleEditor(d.role!)}>
        {text}
      </button>
    );
  }
  if (d.kind === "answer_questions") {
    return (
      <button type="button" className={cls} onClick={() => openQuestions(onTab)}>
        {text}
      </button>
    );
  }
  if (d.kind === "verify_estimate" || d.kind === "decide_estimate") {
    return (
      <button
        type="button"
        className={cls}
        onClick={() => document.querySelector('[data-fact="estimate"]')?.scrollIntoView({ block: "center" })}
      >
        {text}
      </button>
    );
  }
  if (!d.tab) return null;
  return (
    <button type="button" className={cls} onClick={() => onTab(d.tab as TabKey)}>
      {text}
    </button>
  );
}

// ---------------------------------------------------------------------
// Chi è coinvolto

function Chip({ children, tone }: { children: string; tone?: "flag" | "muted" }) {
  return <span className={`pillola ${tone === "flag" ? "pillola-flag" : ""}`}>{children}</span>;
}

function Involved({ p, onTab }: { p: PathData; onTab: (t: TabKey) => void }) {
  const t = useT();
  const open = p.reviews.filter((r) => r.open).length;
  const count = p.reviews.length + p.approvals.length + p.impacts.length;
  const canAsk = p.type === "business_request" && !p.closed && p.impacts.length === 0;
  const an = useQuery({
    queryKey: ["analysis", p.key],
    queryFn: () => api.analysis(p.key),
    enabled: canAsk,
    retry: false,
  });
  const canAdd = canAsk && !!an.data?.can_edit;
  // Nessuno ancora coinvolto e nessuno da coinvolgere: non c'è niente da leggere.
  if (count === 0 && !canAdd) return null;
  return (
    // Aperto da sé quando serve coinvolgere i team (lavoro di ogni giorno di chi analizza): richiesta aperta senza
    // team ancora coinvolti. Negli altri casi è chiuso con il conteggio: le valutazioni aperte sono nella Sintesi.
    <Collapsible title={t("path.richiesta.involved.title")} count={count} open={canAsk} testId="percorso-coinvolti">
      {p.reviews.length > 0 && (
        <div className="flex flex-col gap-1">
          <span className="flex flex-wrap items-baseline gap-x-2 text-[12.5px] font-semibold">
            <Term k="valutazione">{t("path.richiesta.involved.reviews")}</Term>
            <span className="font-normal text-muted tabular">
              {t("path.richiesta.involved.reviewsCount", { open, closed: p.reviews.length - open })}
            </span>
          </span>
          <ul className="m-0 flex list-none flex-col gap-1 p-0">
            {p.reviews.map((r) => (
              <li key={r.key} className="flex flex-wrap items-center gap-x-2 gap-y-0.5 text-[13px]">
                <Link
                  to="/assessments/$key"
                  params={{ key: r.key }}
                  className="font-mono text-[12px] text-accent no-underline hover:underline"
                >
                  {r.key}
                </Link>
                <span className="min-w-0 break-words">
                  {r.type}
                  {r.team && <span className="text-muted"> · {r.team}</span>}
                  {r.impact && <span className="text-muted"> · {r.impact}</span>}
                </span>
                <Chip tone={r.open && r.mandatory ? "flag" : "muted"}>
                  {r.open
                    ? r.mandatory
                      ? t("path.richiesta.involved.mandatory")
                      : t("path.richiesta.involved.open")
                    : t("path.richiesta.involved.closed")}
                </Chip>
              </li>
            ))}
          </ul>
        </div>
      )}
      {p.approvals.length > 0 && (
        <div className="flex flex-col gap-1">
          <span className="text-[12.5px] font-semibold">
            <Term k="approvazione">{t("path.richiesta.involved.approvals")}</Term>
          </span>
          <ul className="m-0 flex list-none flex-col gap-1 p-0 text-[13px]">
            {p.approvals.map((a, i) => (
              <li key={i}>
                {t("path.richiesta.involved.approval", {
                  stage: a.stage,
                  done: a.steps_done,
                  all: a.steps_all,
                  who: a.waiting.join(", "),
                })}
              </li>
            ))}
          </ul>
        </div>
      )}
      {p.impacts.length > 0 && (
        <div className="flex flex-col gap-1">
          <span className="text-[12.5px] font-semibold">
            <Term k="impatto">{t("path.richiesta.involved.impacts")}</Term>
          </span>
          <ul className="m-0 flex list-none flex-col gap-1 p-0">
            {p.impacts.map((im) => (
              <li key={im.key} className="flex flex-wrap items-center gap-x-2 gap-y-0.5 text-[13px]">
                <Link
                  to="/e/$key"
                  params={{ key: im.key }}
                  className="font-mono text-[12px] text-accent no-underline hover:underline"
                >
                  {im.key}
                </Link>
                <span className="min-w-0 break-words">
                  {im.application}
                  <span className="text-muted"> · {im.team || t("path.richiesta.involved.noTeam")}</span>
                </span>
                <Chip>{im.state}</Chip>
              </li>
            ))}
          </ul>
        </div>
      )}
      {canAdd && <AddImpact onTab={onTab} />}
    </Collapsible>
  );
}

/**
 * «Coinvolgi un team» dalla sintesi: apre la scheda Analisi con il modulo del nuovo impatto già aperto
 * (Analysis.tsx raccoglie il rimedio «add_impact»).
 */
function AddImpact({ onTab }: { onTab: (t: TabKey) => void }) {
  const t = useT();
  return (
    <span className="flex flex-col items-start gap-1">
      <button
        type="button"
        className="btn touch-44"
        onClick={() => {
          onTab("analysis");
          announceRemedy({ kind: "add_impact" });
        }}
      >
        {t("path.requestImpacts.add")}
      </button>
      <span className="text-[12px] text-muted">{t("path.requestImpacts.addHint")}</span>
    </span>
  );
}

// ---------------------------------------------------------------------
// Il lavoro: richiesta → impatti → epic → story

function Work({ p }: { p: PathData }) {
  const t = useT();
  const d = p.delivery;
  // Il lavoro nasce dopo l'approvazione: prima non c'è niente da seguire.
  if (!d || d.epics.length === 0) return null;
  const total = d.progress?.total ?? 0;
  return (
    <Collapsible title={t("path.richiesta.work.title")} count={d.epics.length} testId="percorso-lavoro">
      <ol
        className="m-0 flex list-none flex-wrap items-center gap-x-2 gap-y-1 p-0 text-[12.5px]"
        aria-label={t("path.richiesta.work.title")}
      >
        {p.type === "business_request" && (
          <li className="flex items-center gap-2">
            <Term k="richiesta">{t("path.richiesta.work.request")}</Term>
            <span aria-hidden="true" className="text-muted">
              →
            </span>
          </li>
        )}
        <li className="flex items-center gap-2">
          <Term k="impatto">{t("path.richiesta.work.impacts")}</Term>
          <span className="font-mono tabular text-muted">{p.impacts.length}</span>
          <span aria-hidden="true" className="text-muted">
            →
          </span>
        </li>
        <li className="flex items-center gap-2">
          <Term k="epic">{t("path.richiesta.work.epics")}</Term>
          <span className="font-mono tabular text-muted">{d.epics.length}</span>
          <span aria-hidden="true" className="text-muted">
            →
          </span>
        </li>
        <li>
          <Term k="story">{t("path.richiesta.work.stories")}</Term>{" "}
          <span className="font-mono tabular text-muted">{d.progress ? `${d.progress.done}/${total}` : "0/0"}</span>
        </li>
      </ol>
      {d.progress && (
        <div className="flex flex-col gap-1">
          <span className="text-[13px] tabular">
            {total > 0
              ? t("path.richiesta.work.progress", { done: d.progress.done, total, percent: d.progress.percent })
              : t("path.richiesta.work.noStories")}
          </span>
          <span
            className="block h-1.5 w-full bg-hair"
            role="img"
            aria-label={t("path.richiesta.work.progress", {
              done: d.progress.done,
              total,
              percent: d.progress.percent,
            })}
          >
            <span className="block h-full bg-accent" style={{ width: `${Math.min(100, d.progress.percent)}%` }} />
          </span>
        </div>
      )}
      {/* Il passo dopo la chiusura delle story: da quando il lavoro è in produzione. */}
      <InProduction refKey={p.key} />
      <ul className="m-0 flex list-none flex-col gap-1 p-0">
        {d.epics.map((e) => (
          <li key={e.key} className="flex flex-wrap items-baseline gap-x-2 text-[13px]">
            <Link
              to="/e/$key"
              params={{ key: e.key }}
              className="font-mono text-[12px] text-accent no-underline hover:underline"
            >
              {e.key}
            </Link>
            <span className="min-w-0 break-words text-muted">{e.team ?? ""}</span>
            <span className="font-mono text-[12px] tabular text-muted">
              {e.progress.done}/{e.progress.total}
            </span>
          </li>
        ))}
      </ul>
    </Collapsible>
  );
}

// ---------------------------------------------------------------------
// Cosa succede dopo

function ruleText(t: ReturnType<typeof useT>, r: PcTrigger): string {
  const kind = r.kind === "open_review" || r.kind === "assign_role" || r.kind === "create_epic" ? r.kind : "other";
  return t(`path.richiesta.rule.${kind}`, { name: r.name || r.ref, role: r.role, rule: r.rule });
}

function Next({ p, nm }: { p: PathData; nm: Name }) {
  const t = useT();
  const fwd = p.next.filter((n) => n.forward);
  const others = p.next.filter((n) => !n.forward);
  if (p.closed) return null;
  return (
    <Collapsible title={t("path.richiesta.next.title")} count={fwd.length} testId="percorso-dopo">
      {fwd.length === 0 ? (
        <span className="text-[12.5px] text-muted">{t("path.richiesta.next.none")}</span>
      ) : (
        <ul className="m-0 flex list-none flex-col gap-4 p-0">
          {fwd.map((n) => (
            <NextStep
              key={n.to}
              n={n}
              nm={nm}
              names={p.fact_names ?? {}}
              values={p.value_names}
              rules={p.triggers.filter((r) => r.phase.toLowerCase() === n.to.toLowerCase())}
            />
          ))}
        </ul>
      )}
      {others.length > 0 && (
        <span className="text-[12.5px] text-muted">
          {t("path.richiesta.next.others", { names: others.map((o) => nm(o.to)).join(", ") })}
        </span>
      )}
    </Collapsible>
  );
}

function NextStep({
  n,
  nm,
  rules,
  names,
  values,
}: {
  n: PcNext;
  nm: Name;
  rules: PcTrigger[];
  names: Record<string, string>;
  values?: ValueNames;
}) {
  const t = useT();
  const waits = n.waiting.map((w) =>
    w.kind === "reviews"
      ? t(w.who ? "path.richiesta.next.waitReviews" : "path.richiesta.next.waitReviewsAnon", {
          count: w.count ?? 0,
          who: w.who ?? "",
        })
      : t("path.richiesta.next.waitApproval", { who: w.who ?? "" }),
  );
  // I controlli che bloccano il passaggio si leggono una volta sola, in cima sotto i pulsanti e con il
  // rimedio («Cosa faccio adesso» ci rimanda): qui resta cosa si aspetta da altri.
  const needs = waits;
  const blocked = n.blocked.length > 0;
  return (
    <li className="flex min-w-0 flex-col gap-1.5">
      <span className="flex flex-wrap items-baseline gap-x-3">
        <span className="font-semibold">{t("path.richiesta.next.to", { name: nm(n.to) })}</span>
        <span className="text-[12px] text-muted">
          {n.mine ? t("path.richiesta.next.mine") : t("path.richiesta.next.notMine")}
        </span>
      </span>
      {needs.length === 0 ? (
        !blocked && <span className="text-[13px] text-muted">{t("path.richiesta.next.ready")}</span>
      ) : (
        <div className="flex flex-col gap-0.5 text-[13px]">
          <span className="text-muted">{t("path.richiesta.next.blockedBy")}</span>
          <ul className="m-0 list-disc pl-5">
            {needs.map((x, i) => (
              <li key={i}>{x}</li>
            ))}
          </ul>
        </div>
      )}
      {/* Le regole che scattano sono per chi configura: chiuse di default, con il numero nel titolo. */}
      <details className="flex flex-col gap-0.5 text-[13px]" data-testid="regole-che-scattano">
        <summary className="cursor-pointer text-muted">
          {t("path.richiesta.next.rulesLabel", { phase: nm(n.to) })}
          {rules.length > 0 && <span className="tabular"> ({rules.length})</span>}
        </summary>
        <span className="mt-1 text-[12px] text-muted">
          <Term k="regola">{t("summary.vista.rulesTerm")}</Term>
        </span>
        {rules.length === 0 ? (
          <span>{t("path.richiesta.next.noRules")}</span>
        ) : (
          <ul className="m-0 list-disc pl-5">
            {rules.map((r, i) => (
              <li key={i}>
                {ruleText(t, r)}
                {r.when && (
                  <span className="text-muted">
                    {" "}
                    ({t("path.richiesta.rule.when", { when: describeCondition(r.when, names, values) })}
                    {r.when_met != null && (
                      <>, {t(r.when_met ? "path.richiesta.rule.whenYes" : "path.richiesta.rule.whenNo")}</>
                    )}
                    )
                  </span>
                )}
                {r.action_when && (
                  <span className="text-muted">
                    {" "}
                    ({t("path.richiesta.rule.perImpact", { when: describeCondition(r.action_when, names, values) })})
                  </span>
                )}
              </li>
            ))}
          </ul>
        )}
        {/* I codici dei dati, per chi configura i processi: chiusi, sotto le frasi. */}
        {rules.some((r) => r.when || r.action_when) && (
          <details className="text-[12px] text-muted" data-testid="regole-per-esperti">
            <summary className="cursor-pointer">{t("path.requestRules.expert")}</summary>
            <span className="mt-1 block">{t("path.requestRules.expertHint")}</span>
            <ul className="m-0 mt-1 list-none p-0 font-mono text-[11.5px]">
              {rules
                .filter((r) => r.when || r.action_when)
                .map((r, i) => (
                  <li key={i}>
                    {t("path.requestRules.expertLine", {
                      rule: r.rule || r.kind,
                      when: [r.when, r.action_when].filter(Boolean).join(" · "),
                    })}
                  </li>
                ))}
            </ul>
          </details>
        )}
      </details>
    </li>
  );
}
