// «Da fare» completo (verifica di usabilità, G1): le sezioni con il resto del lavoro di chi guarda,
// ognuna con il pulsante dell'azione. Richieste da far avanzare, progetti, test, sicurezza, scadenze
// normative, richieste dell'auditor, controlli da rivedere e approvare, prese visione. I dati arrivano
// da /todo (internal/api/dafare_sezioni.go), letti dalle stesse funzioni delle pagine; ogni sezione
// compare solo se ha voci.
import { useState, type FormEvent, type ReactNode } from "react";
import { Link, useNavigate } from "@tanstack/react-router";
import { useMutation } from "@tanstack/react-query";
import { api } from "../api";
import { useStateName } from "../stateLabels";
import { ErrorNote, ago, euro } from "../ui";
import { useT } from "../i18n/react";
import type { Key } from "../i18n/core";
import { fmtDate, fmtDateTime, fmtNumber } from "../i18n/format";
import type { Todo, TodoItem } from "../dafareApi";
import { testingApi } from "../testingApi";
import type { UiModule } from "../moduleIcon";
import { Card, Chip, Section, SECTION_ID, useRefreshTodo } from "./DaFareParti";
import { SupplierDecide } from "./progetti/InAttesa";

type SectionKey = "requests" | "projects" | "tests" | "security" | "deadlines" | "audit" | "checks" | "readings";

/** Le sezioni nuove, nell'ordine della pagina, con il colore del modulo. */
export const MORE_SECTIONS: { key: SectionKey; id: string; title: Key; hint: Key; module: UiModule }[] = [
  { key: "requests", id: SECTION_ID.requests, title: "dafare.s.sec.requests", hint: "dafare.s.hint.requests", module: "demand" },
  { key: "projects", id: SECTION_ID.projects, title: "dafare.s.sec.projects", hint: "dafare.s.hint.projects", module: "work" },
  { key: "tests", id: SECTION_ID.tests, title: "dafare.s.sec.tests", hint: "dafare.s.hint.tests", module: "work" },
  { key: "security", id: SECTION_ID.security, title: "dafare.s.sec.security", hint: "dafare.s.hint.security", module: "devsecops" },
  { key: "deadlines", id: SECTION_ID.deadlines, title: "dafare.s.sec.deadlines", hint: "dafare.s.hint.deadlines", module: "grc" },
  { key: "audit", id: SECTION_ID.audit, title: "dafare.s.sec.audit", hint: "dafare.s.hint.audit", module: "grc" },
  { key: "checks", id: SECTION_ID.checks, title: "dafare.s.sec.checks", hint: "dafare.s.hint.checks", module: "grc" },
  { key: "readings", id: SECTION_ID.readings, title: "dafare.s.sec.readings", hint: "dafare.s.hint.readings", module: "knowledge" },
];

/** Le sezioni che stanno in alto, subito dopo le decisioni: chiedono una mossa che sblocca altri. */
export const TOP_SECTIONS: SectionKey[] = ["requests", "deadlines"];

export function MoreSections({ data, only, onDone }: { data: Todo; only: SectionKey[]; onDone: (msg: string) => void }) {
  const t = useT();
  return (
    <>
      {MORE_SECTIONS.filter((s) => only.includes(s.key)).map((s) => {
        const items = data[s.key] ?? [];
        return (
          <Section key={s.key} module={s.module} id={s.id} title={t(s.title)} count={items.length} hint={t(s.hint)}>
            {items.map((it) => (
              <ItemCard key={`${it.kind}-${it.id}`} it={it} onDone={onDone} />
            ))}
          </Section>
        );
      })}
    </>
  );
}

// ---------------------------------------------------------------------
// La voce

function ItemCard({ it, onDone }: { it: TodoItem; onDone: (msg: string) => void }) {
  const t = useT();
  const stateName = useStateName();
  const name = it.key ?? it.title;
  return (
    <Card label={name}>
      <div className="flex flex-col gap-0.5" data-testid={`dafare-${it.kind}`}>
        <span className="text-[12px] font-semibold text-muted">{t(`dafare.s.kind.${it.kind}` as Key)}</span>
        <span className="flex flex-wrap items-baseline gap-x-2.5 gap-y-0.5">
          {it.key && it.kind !== "test" && <Target it={it} className="font-mono text-[12.5px] font-medium text-accent no-underline hover:underline">{it.key}</Target>}
          <Target it={it} className="touch-44 inline-flex items-center text-[16px] font-semibold text-fg no-underline hover:underline">
            {it.title || it.key}
          </Target>
        </span>
        <Context it={it} />
      </div>
      <Chips it={it} stateName={stateName} />
      {it.kind === "resubmit" && it.by && (
        <p className="m-0 text-[12.5px] break-words">{it.note ? t("dafare.s.sentBack", { by: it.by, note: it.note }) : t("dafare.s.sentBackNoNote", { by: it.by })}</p>
      )}
      {it.kind === "breach" && <p className="m-0 text-[12.5px] text-muted">{t("dafare.s.breach72")}</p>}
      {(it.kind === "claim" || it.kind === "deliverable") && it.note && <p className="m-0 text-[12.5px] break-words text-muted">«{it.note}»</p>}
      <Actions it={it} onDone={onDone} />
    </Card>
  );
}

/** Il collegamento alla pagina giusta per la voce. */
function Target({ it, className, children }: { it: TodoItem; className: string; children: ReactNode }) {
  switch (it.kind) {
    case "claim":
    case "deliverable":
      return it.parent_key ? <Link to="/e/$key" params={{ key: it.parent_key }} className={className}>{children}</Link> : <span className={className}>{children}</span>;
    case "test":
      return <Link to="/test/cicli/$id" params={{ id: it.context_id ?? "" }} className={className}>{children}</Link>;
    case "vuln":
    case "vuln_team":
      return <Link to="/devsecops/vulnerabilita" search={{ q: it.key }} className={className}>{children}</Link>;
    case "breach":
      return <Link to="/privacy" search={{ scheda: "violazioni" }} className={className}>{children}</Link>;
    case "audit":
      return it.context_key ? <Link to="/e/$key" params={{ key: it.context_key }} className={className}>{children}</Link> : <span className={className}>{children}</span>;
    case "document":
    case "reading":
      return <Link to="/documenti/$key" params={{ key: it.key ?? it.id }} className={className}>{children}</Link>;
    default:
      return it.key ? <Link to="/e/$key" params={{ key: it.key }} className={className}>{children}</Link> : <span className={className}>{children}</span>;
  }
}

function Context({ it }: { it: TodoItem }) {
  const t = useT();
  const parts: string[] = [];
  switch (it.kind) {
    case "claim":
    case "deliverable":
    case "wp":
      if (it.context) parts.push(t("dafare.s.project", { key: it.context_key ?? "", title: it.context }));
      if (it.parent) parts.push(t("dafare.s.wp", { key: it.parent_key ?? "", title: it.parent }));
      if (it.by) parts.push(t("dafare.s.by", { name: it.by }));
      break;
    case "test":
      if (it.key) parts.push(it.key);
      if (it.context) parts.push(t("dafare.s.cycle", { name: it.context }));
      break;
    case "vuln":
    case "vuln_team":
      if (it.context) parts.push(t("dafare.s.app", { name: it.context }));
      if (it.note) parts.push(t("dafare.s.team", { name: it.note }));
      break;
    case "notification":
      if (it.context) parts.push(it.state ? `${it.context} · ${it.state}` : it.context);
      break;
    case "audit":
      if (it.context) parts.push(t("dafare.s.control", { key: it.context_key ?? "", title: it.context }));
      if (it.by) parts.push(t("dafare.s.by", { name: it.by }));
      break;
    case "evidence":
      if (it.by) parts.push(t("dafare.s.uploadedBy", { name: it.by }));
      break;
    case "document":
      if (it.context) parts.push(t("dafare.s.space", { name: it.context }));
      break;
    case "bia":
      if (it.context) parts.push(t("dafare.s.capability", { name: it.context }));
      break;
    case "reading":
      if (it.context) parts.push(it.context);
      break;
  }
  if (it.since && it.kind !== "resubmit") parts.push(t("dafare.s.waiting", { ago: ago(it.since) }));
  if (parts.length === 0) return null;
  return <span className="text-[12.5px] text-muted">{parts.join(" · ")}</span>;
}

const SEVERITY: Record<string, Key> = { critical: "dafare.s.sev.critical", high: "dafare.s.sev.high", medium: "dafare.s.sev.medium", low: "dafare.s.sev.low" };

function Chips({ it, stateName }: { it: TodoItem; stateName: (s: string) => string }) {
  const t = useT();
  const chips: ReactNode[] = [];
  const when = (d: string) => (d.includes("T") ? fmtDateTime(d, { day: "numeric", month: "short", hour: "2-digit", minute: "2-digit" }) : fmtDate(d));
  if (it.state && it.kind !== "notification" && it.kind !== "vuln" && it.kind !== "vuln_team" && it.kind !== "test")
    chips.push(<Chip key="state">{t("dafare.s.state", { state: stateName(it.state) })}</Chip>);
  if (it.kind === "test" && it.state === "blocked") chips.push(<Chip key="blocked" tone="flag">{t("dafare.s.blocked")}</Chip>);
  if (it.severity && SEVERITY[it.severity]) chips.push(<Chip key="sev" tone={it.severity === "critical" || it.severity === "high" ? "danger" : ""}>{t(SEVERITY[it.severity])}</Chip>);
  if (it.percent != null) chips.push(<Chip key="pct">{t("dafare.s.percent", { percent: fmtNumber(it.percent, { maximumFractionDigits: 1 }) })}</Chip>);
  if (it.amount_cents != null) chips.push(<Chip key="amt">{euro(it.amount_cents)}</Chip>);
  if (it.due) chips.push(<Chip key="due" tone={it.late ? "danger" : "flag"}>{t(it.late ? "dafare.s.late" : "dafare.s.due", { date: when(it.due) })}</Chip>);
  else if (it.kind === "notification") chips.push(<Chip key="due">{t("dafare.s.noDue")}</Chip>);
  if (chips.length === 0) return null;
  return <div className="flex flex-wrap gap-1.5">{chips}</div>;
}

// ---------------------------------------------------------------------
// Le azioni

function Actions({ it, onDone }: { it: TodoItem; onDone: (msg: string) => void }) {
  const t = useT();
  const open = (label: Key) => (
    <Target it={it} className="btn touch-44 self-start no-underline">
      {t(label)}
    </Target>
  );
  switch (it.kind) {
    case "take":
    case "approval":
    case "start":
    case "wp":
      return <StepAction it={it} onDone={onDone} secondary={open("dafare.s.open")} />;
    case "resubmit":
      // Prima si corregge: «Apri e correggi» è il pulsante principale, il rinvio è accanto.
      return <StepAction it={it} onDone={onDone} primaryLink={open("dafare.s.openFix")} />;
    case "claim":
    case "deliverable":
      return (
        <div className="flex flex-col gap-2">
          <SupplierDecide kind={it.kind} id={it.id} itemKey={it.key ?? it.title} onDone={onDone} />
          {it.parent_key && (
            <Link to="/e/$key" params={{ key: it.parent_key }} className="self-start text-[12.5px] text-accent">
              {t("dafare.s.openWp")}
            </Link>
          )}
        </div>
      );
    case "test":
      return <RunTest it={it} />;
    case "vuln":
    case "vuln_team":
      return open("dafare.s.openVuln");
    case "notification":
      return open("dafare.s.openIncident");
    case "breach":
      return open("dafare.s.openBreaches");
    case "audit":
      return open("dafare.s.answer");
    case "evidence":
      return open("dafare.s.validate");
    case "document":
      return open("dafare.s.review");
    case "bia":
      return open("dafare.s.approveBia");
    case "reading":
      return open("dafare.s.read");
  }
}

/** Il passaggio di fase con un clic; con il commento obbligatorio si apre il campo; bloccato dice perché. */
function StepAction({ it, onDone, secondary, primaryLink }: { it: TodoItem; onDone: (msg: string) => void; secondary?: ReactNode; primaryLink?: ReactNode }) {
  const t = useT();
  const refresh = useRefreshTodo();
  const [asking, setAsking] = useState(false);
  const [text, setText] = useState("");
  const step = it.step;
  const run = useMutation({
    mutationFn: () => api.transition(it.id, step!.to, text.trim() || undefined),
    onSuccess: () => {
      setAsking(false);
      setText("");
      onDone(t("dafare.s.done", { key: it.key ?? it.title }));
      refresh();
    },
  });
  if (!step) return <>{primaryLink ?? secondary}</>;
  const blocked = step.blocked?.[0];
  const submit = (e: FormEvent) => {
    e.preventDefault();
    if (text.trim() && !run.isPending) run.mutate();
  };
  return (
    <div className="flex flex-col gap-2">
      <div role="group" aria-label={t("dafare.s.group", { key: it.key ?? it.title })} className="flex flex-wrap items-center gap-2">
        {primaryLink}
        <button
          type="button"
          className={`btn touch-44 ${primaryLink ? "" : "btn-primary"}`}
          disabled={!!blocked || run.isPending}
          title={blocked}
          aria-describedby={blocked ? `blocco-${it.id}` : undefined}
          onClick={() => (step.comment_required ? setAsking(!asking) : run.mutate())}
        >
          {step.label || step.to}
        </button>
        {secondary}
      </div>
      {blocked && (
        <p id={`blocco-${it.id}`} className="m-0 text-[12.5px] text-muted">
          {blocked}
        </p>
      )}
      {asking && (
        <form onSubmit={submit} className="flex flex-wrap items-end gap-2">
          <label className="flex min-w-0 flex-[1_1_260px] flex-col gap-1">
            <span className="label text-muted">{t("dafare.s.comment")}</span>
            <input autoFocus className="field" value={text} maxLength={2000} required onChange={(e) => setText(e.target.value)} onKeyDown={(e) => e.key === "Escape" && setAsking(false)} />
          </label>
          <button className="btn btn-primary" disabled={!text.trim() || run.isPending}>
            {t("dafare.s.send")}
          </button>
          <button type="button" className="btn btn-quiet" onClick={() => setAsking(false)}>
            {t("dafare.s.cancel")}
          </button>
        </form>
      )}
      <ErrorNote error={run.error} />
    </div>
  );
}

/** «Esegui» o «Riprendi»: apre l'esecuzione del caso assegnato (come nella pagina dei cicli). */
function RunTest({ it }: { it: TodoItem }) {
  const t = useT();
  const nav = useNavigate();
  const start = useMutation({ mutationFn: () => testingApi.startRun(it.id), onSuccess: (r) => void nav({ to: "/test/esecuzioni/$id", params: { id: r.id } }) });
  return (
    <div className="flex flex-col gap-1.5">
      <div className="flex flex-wrap gap-2">
        <button type="button" className="btn btn-primary touch-44" disabled={start.isPending} onClick={() => start.mutate()}>
          {t(it.resume ? "dafare.s.resume" : "dafare.s.run")}
        </button>
        {it.context_id && (
          <Link to="/test/cicli/$id" params={{ id: it.context_id }} className="btn touch-44 no-underline">
            {t("dafare.s.open")}
          </Link>
        )}
      </div>
      <ErrorNote error={start.error} />
    </div>
  );
}
