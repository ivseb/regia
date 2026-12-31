// «Da fare» completo: le sezioni con il resto del lavoro di chi guarda,
// ognuna con il pulsante dell'azione. Richieste da far avanzare, progetti, test, sicurezza, scadenze
// normative, richieste dell'auditor, controlli da rivedere e approvare, prese visione. Dalla verifica
// per compiti anche sedute, rischi da valutare o da trattare e richieste dell'auditor del perimetro (in
// sola lettura); la richiesta con il progetto appena nato propone «Imposta il progetto». I dati arrivano
// da /todo (internal/api/todo_sections.go e todo_tasks.go), letti dalle stesse funzioni delle
// pagine; ogni sezione compare solo se ha voci.
import { useState, type FormEvent, type ReactNode } from "react";
import { Link, useNavigate } from "@tanstack/react-router";
import { useMutation } from "@tanstack/react-query";
import { api, collab } from "../../api";
import { useStateName } from "../../lib/stateLabels";
import { ErrorNote, euro } from "../../components/ui";
import { useT } from "../../i18n/react";
import { lookup, type Key } from "../../i18n/core";
import { fmtDate, fmtDateTime, fmtNumber, loc } from "../../i18n/format";
import { todoApi, type Todo, type TodoItem, type TodoTransition } from "../../api/todoApi";
import { testingApi } from "../../api/testingApi";
import { Card, CardRow, Chip, Section, SECTION_ID, useRefreshTodo, type DoneMsg } from "./TodoParts";
import { SupplierDecide } from "../projects/WaitingAcceptance";
import { announceRemedy, RemedyButton } from "../../components/Remedy";
import { RemindApproval } from "../approvals/WithdrawApproval";
import { dutyName } from "../../lib/whoDoesWhat";
import { CloseAskedActions, MeetingProposalActions } from "./TodoClosing";
import { QUESTIONS_ID } from "../demand/openQuestions";
import { useMe } from "../../shell";

/**
 * Da quanto qualcosa aspetta: «2 minuti», «3 ore», «5 giorni» (per «In attesa da …», non «… fa»).
 * Sotto il minuto null; oltre un mese la data (waitingText).
 */
export function waitingFor(iso: string): string | null {
  const s = (Date.now() - new Date(iso).getTime()) / 1000;
  if (!(s >= 60)) return null;
  const [unit, n] = s < 3600 ? ["minute", s / 60] : s < 86400 ? ["hour", s / 3600] : ["day", s / 86400];
  return new Intl.NumberFormat(loc(), { style: "unit", unit, unitDisplay: "long", maximumFractionDigits: 0 }).format(
    Math.floor(n),
  );
}

/** «In attesa da 2 minuti», «In attesa da poco», «In attesa dal 3 ottobre». */
export function waitingText(t: ReturnType<typeof useT>, iso: string): string {
  if ((Date.now() - new Date(iso).getTime()) / 86400000 > 30) return t("todo.s.waitingSince", { date: fmtDate(iso) });
  const d = waitingFor(iso);
  return d ? t("todo.s.waiting", { ago: d }) : t("todo.s.waitingNow");
}

type SectionKey =
  | "requests"
  | "projects"
  | "tests"
  | "security"
  | "deadlines"
  | "audit"
  | "checks"
  | "readings"
  | "risks"
  | "meetings"
  | "audit_watch"
  | "waiting"
  | "setup";

/** Le sezioni nuove, nell'ordine della pagina. */
export const MORE_SECTIONS: { key: SectionKey; id: string; title: Key; hint: Key; closed?: boolean }[] = [
  { key: "requests", id: SECTION_ID.requests, title: "todo.s.sec.requests", hint: "todo.s.hint.requests" },
  // Verifica per compiti: sedute degli organi e rischi da valutare o da trattare.
  {
    key: "meetings",
    id: SECTION_ID.meetings,
    title: "todo.tasks.sec.meetings",
    hint: "todo.tasks.hint.meetings",
  },
  { key: "risks", id: SECTION_ID.risks, title: "todo.tasks.sec.risks", hint: "todo.tasks.hint.risks" },
  { key: "projects", id: SECTION_ID.projects, title: "todo.s.sec.projects", hint: "todo.s.hint.projects" },
  { key: "tests", id: SECTION_ID.tests, title: "todo.s.sec.tests", hint: "todo.s.hint.tests" },
  { key: "security", id: SECTION_ID.security, title: "todo.s.sec.security", hint: "todo.s.hint.security" },
  { key: "deadlines", id: SECTION_ID.deadlines, title: "todo.s.sec.deadlines", hint: "todo.s.hint.deadlines" },
  { key: "audit", id: SECTION_ID.audit, title: "todo.s.sec.audit", hint: "todo.s.hint.audit" },
  // In sola lettura: le richieste dell'auditor del perimetro rivolte ad altri, con le scadenze.
  {
    key: "audit_watch",
    id: SECTION_ID.auditWatch,
    title: "todo.tasks.sec.auditWatch",
    hint: "todo.tasks.hint.auditWatch",
  },
  // Le firme e le approvazioni che ho chiesto io e che aspettano altri, con «Sollecita».
  { key: "waiting", id: SECTION_ID.waiting, title: "signature.sec.titolo", hint: "signature.sec.aiuto", closed: true },
  { key: "checks", id: SECTION_ID.checks, title: "todo.s.sec.checks", hint: "todo.s.hint.checks" },
  // Le azioni che nessuno può fare: non sono cose da approvare, sono configurazione da sistemare.
  { key: "setup", id: SECTION_ID.setup, title: "todo.s.sec.setup", hint: "todo.s.hint.setup" },
  { key: "readings", id: SECTION_ID.readings, title: "todo.s.sec.readings", hint: "todo.s.hint.readings" },
];

/** Le sezioni che stanno in alto, subito dopo le decisioni: chiedono una mossa che sblocca altri. */
export const TOP_SECTIONS: SectionKey[] = ["requests", "deadlines"];

/** Le più urgenti prima: scadute, poi in attesa da più tempo, poi le altre (a parità resta l'ordine di arrivo). */
export function mostUrgentFirst(items: TodoItem[]): TodoItem[] {
  const rank = (i: TodoItem) => (i.late ? 0 : i.since ? 1 : 2);
  return [...items].sort((a, b) => {
    const r = rank(a) - rank(b);
    if (r !== 0) return r;
    return a.since && b.since ? new Date(a.since).getTime() - new Date(b.since).getTime() : 0;
  });
}

/** Le voci di una sezione: «Da rivedere e approvare» e «Configurazione da sistemare» arrivano dalla stessa lista del server. */
export function sectionItems(data: Todo, key: SectionKey): TodoItem[] {
  if (key === "setup") return (data.checks ?? []).filter((i) => i.kind === "coverage");
  if (key === "checks") return (data.checks ?? []).filter((i) => i.kind !== "coverage");
  return data[key] ?? [];
}

export function MoreSections({
  data,
  only,
  onDone,
}: {
  data: Todo;
  only: SectionKey[];
  onDone: (msg: DoneMsg) => void;
}) {
  const t = useT();
  return (
    <>
      {MORE_SECTIONS.filter((s) => only.includes(s.key)).map((s) => {
        const items = mostUrgentFirst(sectionItems(data, s.key));
        return (
          <Section key={s.key} id={s.id} title={t(s.title)} count={items.length} hint={t(s.hint)} closed={s.closed}>
            {byElement(items).map((g) =>
              g.length > 1 ? (
                <GroupCard key={`${g[0].kind}-${g[0].id}`} items={g} onDone={onDone} />
              ) : (
                <ItemCard key={`${g[0].kind}-${g[0].id}`} it={g[0]} onDone={onDone} />
              ),
            )}
          </Section>
        );
      })}
    </>
  );
}

// ---------------------------------------------------------------------
// La voce

/** Le notifiche dello stesso incidente stanno sotto un titolo solo: portano tutte alla stessa pagina. */
function byElement(items: TodoItem[]): TodoItem[][] {
  const out: TodoItem[][] = [];
  for (const it of items) {
    const g =
      it.kind === "notification" && it.key ? out.find((x) => x[0].kind === it.kind && x[0].key === it.key) : undefined;
    if (g) g.push(it);
    else out.push([it]);
  }
  return out;
}

function GroupCard({ items, onDone }: { items: TodoItem[]; onDone: (msg: DoneMsg) => void }) {
  const stateName = useStateName();
  const it = items[0];
  return (
    <Card label={it.key ?? it.title}>
      <CardRow
        main={
          <div className="flex flex-col gap-0.5">
            {/* Chiave e titolo nella stessa riga di testo: sul telefono il titolo è alto 44 px senza allargare la riga. */}
            <span className="block [&>*]:mr-2.5">
              <Target it={it} className="font-mono text-[12.5px] font-medium text-accent no-underline hover:underline">
                {it.key}
              </Target>
              <Target
                it={it}
                className="text-[15px] font-semibold text-fg no-underline hover:underline max-md:py-[13px]"
              >
                {it.title}
              </Target>
              <span className="text-[12px] font-semibold text-muted">{lookup(`todo.s.kind.${it.kind}`)}</span>
            </span>
            <ul className="m-0 flex list-none flex-col gap-1 p-0">
              {items.map((x) => (
                <li
                  key={x.id}
                  className="flex flex-wrap items-center gap-x-1.5 gap-y-0.5"
                  data-testid={`dafare-${x.kind}`}
                >
                  <Context it={x} primo />
                  <Chips it={x} stateName={stateName} />
                </li>
              ))}
            </ul>
          </div>
        }
        actions={<Actions it={it} onDone={onDone} />}
      />
    </Card>
  );
}

function ItemCard({ it, onDone }: { it: TodoItem; onDone: (msg: DoneMsg) => void }) {
  const t = useT();
  const stateName = useStateName();
  const name = it.kind === "coverage" ? t("whoDoesWhat.tab") : (it.key ?? it.title);
  return (
    <Card label={name}>
      <CardRow
        main={
          <div className="flex flex-col gap-0.5" data-testid={`dafare-${it.kind}`}>
            {/* Chiave e titolo nella stessa riga di testo: sul telefono il titolo è alto 44 px senza allargare la riga. */}
            <span className="block [&>*]:mr-2.5">
              {it.key && it.kind !== "test" && it.kind !== "test_cycle" && (
                <Target
                  it={it}
                  className="font-mono text-[12.5px] font-medium text-accent no-underline hover:underline"
                >
                  {it.key}
                </Target>
              )}
              <Target
                it={it}
                className="text-[15px] font-semibold text-fg no-underline hover:underline max-md:py-[13px]"
              >
                {it.kind === "coverage"
                  ? t("whoDoesWhat.todo.title", { count: Number(it.note ?? 0) })
                  : it.kind === "area_budget"
                    ? t("budgetAreas.todo.title", { area: it.title })
                    : it.kind === "installment_due"
                      ? t("projectMoney.todo.title", { project: it.title })
                      : it.title || it.key}
              </Target>
            </span>
            {/* Seconda riga, in piccolo: che cosa chiede · da quanto aspetta · fase. */}
            <span className="flex flex-wrap items-center gap-x-1.5 gap-y-1">
              <span>
                <span className="text-[12px] font-semibold text-muted">
                  {/* Ferma per un controllo: lo dice subito, il motivo e il rimedio sono sotto. */}
                  {it.step && it.step.blocked.length > 0
                    ? t("todo.s.blockedTitle", { label: it.step.label || it.step.to })
                    : it.kind === "close_asked"
                      ? t("requesterWithdrawal.todo.kind")
                      : it.kind === "meeting_proposal"
                        ? t("committee.todo.kind")
                        : it.kind === "area_budget"
                          ? t("budgetAreas.todo.from", { period: it.context ?? "" })
                          : it.kind === "installment_due"
                            ? t("projectMoney.todo.from", { year: it.context ?? "" })
                            : (lookup(`todo.s.kind.${it.kind}`) ?? t(`todo.tasks.kind.${it.kind}` as Key))}
                </span>
                <Context it={it} />
              </span>
              <Chips it={it} stateName={stateName} />
            </span>
            {it.kind === "resubmit" && it.by && (
              <p className="m-0 text-[12.5px] break-words">
                {it.note
                  ? t("todo.s.sentBack", { by: it.by, note: it.note })
                  : t("todo.s.sentBackNoNote", { by: it.by })}
              </p>
            )}
            {it.kind === "breach" && <p className="m-0 text-[12.5px] text-muted">{t("todo.s.breach72")}</p>}
            {it.kind === "coverage" && <p className="m-0 text-[12.5px] text-muted">{t("whoDoesWhat.todo.hint")}</p>}
            {/* Nessuno ha il ruolo: la voce arriva all'amministratore, che lo assegna o decide d'ufficio. */}
            {it.fallback && (
              <p className="m-0 text-[12.5px]" data-testid="dafare-ripiego">
                {t("whoDoesWhat.todo.fallback", { duty: dutyName(it.fallback) })}{" "}
                <Link to="/settings/people" search={{ tab: "duties" }}>
                  {t("whoDoesWhat.todo.assign")}
                </Link>
              </p>
            )}
            {(it.kind === "claim" ||
              it.kind === "deliverable" ||
              it.kind === "update_asked" ||
              it.kind === "close_asked" ||
              it.kind === "estimate_decide" ||
              it.kind === "meeting_proposal") &&
              it.note && <p className="m-0 text-[12.5px] break-words text-muted">«{it.note}»</p>}
            {it.questions && (
              <ul className="m-0 flex list-none flex-col gap-1 p-0 text-[13px]" data-testid="dafare-domande">
                {it.questions.map((x) => (
                  <li key={x.question} className="break-words">
                    «{x.question}»{x.by && <span className="text-muted"> · {t("todo.s.askedBy", { name: x.by })}</span>}
                  </li>
                ))}
              </ul>
            )}
          </div>
        }
        actions={<Actions it={it} onDone={onDone} />}
      />
    </Card>
  );
}

/** Il collegamento alla pagina giusta per la voce. */
export function Target({ it, className, children }: { it: TodoItem; className: string; children: ReactNode }) {
  switch (it.kind) {
    case "area_budget":
      return (
        <Link to="/budget" search={{ period: it.context_id }} className={className}>
          {children}
        </Link>
      );
    case "claim":
    case "deliverable":
      return it.parent_key ? (
        <Link to="/e/$key" params={{ key: it.parent_key }} className={className}>
          {children}
        </Link>
      ) : (
        <span className={className}>{children}</span>
      );
    case "test":
    case "test_cycle":
      return (
        <Link to="/test/cycles/$id" params={{ id: it.context_id ?? "" }} className={className}>
          {children}
        </Link>
      );
    case "vuln":
    case "vuln_team":
      return (
        <Link to="/devsecops/vulnerabilities" search={{ view: "list", q: it.key }} className={className}>
          {children}
        </Link>
      );
    case "breach":
      return (
        <Link to="/privacy" search={{ tab: "breaches" }} className={className}>
          {children}
        </Link>
      );
    case "waiting_approval":
      // Un trasferimento tra due aree non ha una scheda: si decide nel budget per area.
      if (!it.key && it.note === "budget_transfer")
        return (
          <Link to="/budget" className={className}>
            {children}
          </Link>
        );
      if (!it.key) return <span className={className}>{children}</span>;
      if (it.note === "kb_document")
        return (
          <Link to="/documents/$key" params={{ key: it.key }} className={className}>
            {children}
          </Link>
        );
      return (
        <Link to="/e/$key" params={{ key: it.key }} search={{ tab: "approvals" }} className={className}>
          {children}
        </Link>
      );
    case "audit":
    case "audit_watch":
      return it.context_key ? (
        <Link to="/e/$key" params={{ key: it.context_key }} className={className}>
          {children}
        </Link>
      ) : (
        <span className={className}>{children}</span>
      );
    case "meeting_agenda":
    case "meeting_convene":
    case "meeting_record":
    case "meeting_minutes":
    case "meeting_approve":
      return (
        <Link to="/governance/meetings/$id" params={{ id: it.id }} className={className}>
          {children}
        </Link>
      );
    case "update_asked":
      return it.key ? (
        <Link to="/e/$key" params={{ key: it.key }} search={{ tab: "status" }} className={className}>
          {children}
        </Link>
      ) : (
        <span className={className}>{children}</span>
      );
    case "question_answer":
      return (
        <Link
          to="/e/$key"
          params={{ key: it.key ?? it.id }}
          search={{ tab: "summary" }}
          hash={QUESTIONS_ID}
          className={className}
        >
          {children}
        </Link>
      );
    case "document":
    case "reading":
      return (
        <Link to="/documents/$key" params={{ key: it.key ?? it.id }} className={className}>
          {children}
        </Link>
      );
    case "coverage":
      return (
        <Link to="/settings/people" search={{ tab: "duties" }} className={className}>
          {children}
        </Link>
      );
    case "waiver":
      return (
        <Link to="/deadlines" className={className}>
          {children}
        </Link>
      );
    default:
      return it.key ? (
        <Link to="/e/$key" params={{ key: it.key }} className={className}>
          {children}
        </Link>
      ) : (
        <span className={className}>{children}</span>
      );
  }
}

function Context({
  it,
  primo = false,
}: {
  it: TodoItem;
  /** Non segue altro testo: niente punto davanti. */ primo?: boolean;
}) {
  const t = useT();
  const parts: string[] = [];
  switch (it.kind) {
    case "claim":
    case "deliverable":
    case "wp":
      if (it.context) parts.push(t("todo.s.project", { key: it.context_key ?? "", title: it.context }));
      if (it.parent) parts.push(t("todo.s.wp", { key: it.parent_key ?? "", title: it.parent }));
      if (it.by) parts.push(t("todo.s.by", { name: it.by }));
      break;
    case "test":
      if (it.key) parts.push(it.key);
      if (it.context) parts.push(t("todo.s.cycle", { name: it.context }));
      break;
    case "test_cycle":
      parts.push(
        it.assignee
          ? t("todo.s.cycleGroup", { count: Number(it.note ?? 0), who: it.assignee })
          : t("todo.s.cycleNobody", { count: Number(it.note ?? 0) }),
      );
      break;
    case "vuln":
    case "vuln_team":
      if (it.context) parts.push(t("todo.s.app", { name: it.context }));
      if (it.note) parts.push(t("todo.s.team", { name: it.note }));
      break;
    case "notification":
      if (it.context) parts.push(it.state ? `${it.context} · ${it.state}` : it.context);
      break;
    case "audit":
      if (it.context) parts.push(t("todo.s.control", { key: it.context_key ?? "", title: it.context }));
      if (it.by) parts.push(t("todo.s.by", { name: it.by }));
      break;
    case "evidence":
      if (it.by) parts.push(t("todo.s.uploadedBy", { name: it.by }));
      break;
    case "document":
      if (it.context) parts.push(t("todo.s.space", { name: it.context }));
      break;
    case "bia":
      if (it.context) parts.push(t("todo.s.capability", { name: it.context }));
      break;
    case "reading":
      if (it.context) parts.push(it.context);
      break;
    case "budget":
    case "update_asked":
    case "close_asked":
    case "estimate_decide":
      if (it.by) parts.push(t("todo.s.askedBy", { name: it.by }));
      break;
    case "meeting_proposal":
      if (it.context) parts.push(t("committee.todo.for", { body: it.context }));
      if (it.by) parts.push(t("committee.todo.by", { name: it.by }));
      break;
    case "project_setup":
    case "project_follow":
    case "project_cancelled":
      if (it.context) parts.push(t("todo.tasks.setup.context", { key: it.context_key ?? "", title: it.context }));
      break;
    case "risk_assess":
      if (it.by) parts.push(t("todo.tasks.risk.reportedBy", { name: it.by }));
      break;
    case "meeting_agenda":
    case "meeting_convene":
    case "meeting_record":
    case "meeting_minutes":
    case "meeting_approve":
      if (it.context && it.context !== it.title) parts.push(it.context);
      break;
    case "waiting_approval":
      if (it.context) parts.push(t("signature.voce.fase", { stage: it.context }));
      parts.push(it.assignee ? t("signature.voce.chi", { who: it.assignee }) : t("signature.voce.nessuno"));
      break;
    case "audit_watch":
      if (it.context) parts.push(t("todo.s.control", { key: it.context_key ?? "", title: it.context }));
      if (it.assignee) parts.push(t("todo.tasks.audit.to", { name: it.assignee }));
      if (it.by) parts.push(t("todo.s.by", { name: it.by }));
      break;
  }
  if (it.since && it.kind !== "resubmit") parts.push(waitingText(t, it.since));
  if (parts.length === 0) return null;
  return (
    <span className="text-[12.5px] text-muted">
      {primo ? "" : " · "}
      {parts.join(" · ")}
    </span>
  );
}

const SEVERITY: Record<string, Key> = {
  critical: "todo.s.sev.critical",
  high: "todo.s.sev.high",
  medium: "todo.s.sev.medium",
  low: "todo.s.sev.low",
};

function Chips({ it, stateName }: { it: TodoItem; stateName: (s: string) => string }) {
  const t = useT();
  const chips: ReactNode[] = [];
  const when = (d: string) =>
    d.includes("T")
      ? fmtDateTime(d, { day: "numeric", month: "short", hour: "2-digit", minute: "2-digit" })
      : fmtDate(d);
  // Le sedute: la data della seduta, non una scadenza (lo stato lo dice già il tipo della voce).
  if (it.kind.startsWith("meeting_")) {
    if (it.due)
      chips.push(
        <Chip key="when" tone={it.late ? "flag" : ""}>
          {t("todo.tasks.meeting.when", { date: when(it.due) })}
        </Chip>,
      );
    return chips.length > 0 ? <span className="inline-flex flex-wrap gap-1.5">{chips}</span> : null;
  }
  if (
    it.state &&
    it.kind !== "notification" &&
    it.kind !== "vuln" &&
    it.kind !== "vuln_team" &&
    it.kind !== "test" &&
    it.kind !== "test_cycle"
  )
    chips.push(<Chip key="state">{t("todo.s.state", { state: stateName(it.state) })}</Chip>);
  if (it.unattended)
    chips.push(
      <Chip key="unattended" tone="flag">
        {t("todo.s.unattended")}
      </Chip>,
    );
  if (it.kind === "test" && it.state === "blocked")
    chips.push(
      <Chip key="blocked" tone="flag">
        {t("todo.s.blocked")}
      </Chip>,
    );
  if (it.kind === "budget" && it.note) {
    const st = lookup(`todo.s.budgetState.${it.note}`);
    if (st)
      chips.push(
        <Chip key="budget" tone="flag">
          {st}
        </Chip>,
      );
  }
  if (it.severity && SEVERITY[it.severity])
    chips.push(
      <Chip key="sev" tone={it.severity === "critical" || it.severity === "high" ? "danger" : ""}>
        {t(SEVERITY[it.severity])}
      </Chip>,
    );
  if (it.percent != null)
    chips.push(
      <Chip key="pct">{t("todo.s.percent", { percent: fmtNumber(it.percent, { maximumFractionDigits: 1 }) })}</Chip>,
    );
  if (it.amount_cents != null) chips.push(<Chip key="amt">{euro(it.amount_cents)}</Chip>);
  if (it.due)
    chips.push(
      <Chip key="due" tone={it.late ? "danger" : "flag"}>
        {t(it.late ? "todo.s.late" : "todo.s.due", { date: when(it.due) })}
      </Chip>,
    );
  else if (it.kind === "notification") chips.push(<Chip key="due">{t("todo.s.noDue")}</Chip>);
  if (chips.length === 0) return null;
  return <span className="inline-flex flex-wrap gap-1.5">{chips}</span>;
}

// ---------------------------------------------------------------------
// Le azioni

/**
 * L'azione secondaria di una voce: dai 768 px in su sta accanto a quella principale; sul telefono sta dietro
 * «Altro», perché la voce occupi due righe e non quattro (la «Da fare» del project manager era di 5,5 schermate).
 */
function Secondaria({ children }: { children: ReactNode }) {
  const t = useT();
  return (
    <>
      <span className="max-md:hidden">{children}</span>
      <details className="md:hidden">
        <summary className="btn btn-quiet touch-44 cursor-pointer list-none">{t("todo.s.altro")}</summary>
        <div className="mt-1.5 flex flex-col items-start gap-1.5">{children}</div>
      </details>
    </>
  );
}

/** Il budget ricevuto: si divide tra i reparti oppure si lascia intero, e la voce se ne va. */
function AreaBudgetActions({ it }: { it: TodoItem }) {
  const t = useT();
  const refresh = useRefreshTodo();
  const leave = useMutation({ mutationFn: () => collab.markRead(it.id), onSuccess: refresh });
  return (
    <div className="flex flex-wrap gap-2">
      <Link to="/budget" search={{ period: it.context_id }} className="btn btn-primary touch-44 no-underline">
        {t("budgetAreas.todo.divide")}
        <span className="sr-only"> «{it.title}»</span>
      </Link>
      <button type="button" className="btn touch-44" disabled={leave.isPending} onClick={() => leave.mutate()}>
        {t("budgetAreas.todo.leave")}
      </button>
      <ErrorNote error={leave.error} />
    </div>
  );
}

function Actions({ it, onDone }: { it: TodoItem; onDone: (msg: DoneMsg) => void }) {
  const t = useT();
  // Accanto a un'azione principale «Apri» è discreto; da solo è un pulsante.
  const open = (label: Key, quiet = false) => (
    <Target it={it} className={`btn touch-44 self-start no-underline ${quiet ? "btn-quiet" : ""}`}>
      {t(label)}
      {/* il pulsante dice su cosa agisce anche a chi legge con lo screen reader. */}
      {it.title && <span className="sr-only"> «{it.title}»</span>}
    </Target>
  );
  switch (it.kind) {
    case "take":
    case "approval":
    case "start":
    case "wp":
      return <StepAction it={it} onDone={onDone} secondary={open("todo.s.open", true)} />;
    case "resubmit":
      // Prima si corregge: «Apri e correggi» è il pulsante principale, il rinvio è accanto.
      return <StepAction it={it} onDone={onDone} primaryLink={open("todo.s.openFix")} />;
    case "claim":
    case "deliverable":
      return (
        <div className="flex flex-col gap-2">
          <SupplierDecide kind={it.kind} id={it.id} itemKey={it.key ?? it.title} onDone={onDone} />
          {it.parent_key && (
            <Link to="/e/$key" params={{ key: it.parent_key }} className="self-start text-[12.5px] text-accent">
              {t("todo.s.openWp")}
            </Link>
          )}
        </div>
      );
    case "test":
      return <RunTest it={it} />;
    case "test_cycle":
      return open("todo.s.openCycle");
    case "vuln":
    case "vuln_team":
      return open("todo.s.openVuln");
    case "notification":
      return open("todo.s.openIncident");
    case "breach":
      return open("todo.s.openBreaches");
    case "audit":
      return open("todo.s.answer");
    case "evidence":
      return open("todo.s.validate");
    case "document":
      return open("todo.s.review");
    case "bia":
      return open("todo.s.approveBia");
    case "coverage":
      return open("whoDoesWhat.todo.open");
    case "waiver":
      return open("waivers.todo.open");
    case "reading":
      return open("todo.s.read");
    case "area_budget":
      return <AreaBudgetActions it={it} />;
    case "installment_due":
      return open("projectMoney.todo.open");
    case "budget":
      // La richiesta aspetta il budget: si scrive nella sua pagina.
      return (
        <Link
          to="/e/$key"
          params={{ key: it.key ?? "" }}
          search={{ tab: "details" }}
          className="btn btn-primary touch-44 no-underline"
          onClick={() => announceRemedy({ kind: "budget" })}
        >
          {t("todo.s.prepareBudget")}
        </Link>
      );
    case "project_setup":
      // Il progetto nato dalla richiesta non ha ancora PM o piano: si imposta prima di avviare il lavoro.
      return (
        <div className="flex flex-wrap gap-2">
          {it.context_key && (
            <Link to="/e/$key" params={{ key: it.context_key }} className="btn btn-primary touch-44 no-underline">
              {t("todo.tasks.setup.go", { key: it.context_key })}
            </Link>
          )}
          <Secondaria>{open("todo.tasks.setup.openRequest", true)}</Secondaria>
        </div>
      );
    case "project_follow":
      // L'esecuzione si avvia sul progetto: la richiesta avanza con lui, senza un secondo «Avvia l'esecuzione».
      return (
        <div className="flex flex-wrap gap-2">
          {it.context_key && (
            <Link to="/e/$key" params={{ key: it.context_key }} className="btn btn-primary touch-44 no-underline">
              {t("todo.tasks.follow.go", { key: it.context_key })}
            </Link>
          )}
          <Secondaria>{open("todo.tasks.setup.openRequest", true)}</Secondaria>
        </div>
      );
    case "question_answer":
      return open("todo.tasks.questions.answer");
    case "estimate_verify":
      return open("todo.tasks.estimate.verify");
    case "estimate_decide":
      return open("todo.tasks.estimate.decide");
    case "project_cancelled":
      // Il progetto è annullato: la richiesta si chiude o si rimette in portafoglio dalla sua scheda.
      return open("todo.tasks.cancelled.decide");
    case "update_asked":
      return open("todo.tasks.update.write");
    case "close_asked":
      return <CloseAskedActions it={it} onDone={onDone} open={open("todo.s.open", true)} />;
    case "meeting_proposal":
      return <MeetingProposalActions it={it} onDone={onDone} />;
    case "risk_assess":
      return open("todo.tasks.risk.assess");
    case "risk_treat":
      return open("todo.tasks.risk.treat");
    case "risk_treatment_late":
      return open("todo.tasks.risk.treatmentLate");
    case "risk_review":
      return open("todo.tasks.risk.review");
    case "meeting_agenda":
      return open("todo.tasks.meeting.agenda");
    case "meeting_convene":
      return open("todo.tasks.meeting.convene");
    case "meeting_record":
      return open("todo.tasks.meeting.record");
    case "meeting_minutes":
      return open("todo.tasks.meeting.minutes");
    case "meeting_approve":
      return open("todo.tasks.meeting.approve");
    case "audit_watch":
      return open("todo.tasks.audit.open");
    case "waiting_approval":
      return <WaitingActions it={it} onDone={onDone} />;
  }
}

/** «In attesa di altri»: il «Sollecita» di sempre (RemindApproval) e il collegamento alla pagina. La scadenza è già nei chip. */
function WaitingActions({ it, onDone }: { it: TodoItem; onDone: (msg: DoneMsg) => void }) {
  const t = useT();
  const admin = !!useMe().data?.active_tenant?.permissions.some((p) => p === "tenant.admin" || p === "*");
  const refresh = useRefreshTodo();
  return (
    <div className="flex flex-wrap items-center gap-2">
      <RemindApproval
        request={{
          id: it.id,
          stage: it.context ?? "",
          status: "pending",
          amount_cents: null,
          requested_at: it.since ?? "",
          steps: [],
          can_remind: true,
          due_at: null,
          reminded_at: it.reminded_at ?? null,
        }}
        onDone={() => {
          refresh();
          onDone("");
        }}
      />
      <Target it={it} className="btn btn-quiet touch-44 no-underline">
        {/* Chi amministra non aspetta per forza: nella pagina trova i pulsanti per decidere d'ufficio. */}
        {admin ? t("separation.decide") : t("signature.voce.open")}
      </Target>
    </div>
  );
}

const warningsOf = (s: TodoTransition) => (s.gates ?? []).filter((g) => g.warning);
/** Come nella scheda (Transitions.tsx): i passaggi importanti e quelli con un avviso chiedono conferma. */
const needsConfirm = (s: TodoTransition) => !!s.confirm || warningsOf(s).length > 0;

/**
 * Il passaggio di fase dalla voce. Come nella scheda (Transitions.tsx): i passaggi importanti («Avvia
 * l'esecuzione», chiusure, annullamenti) e quelli con un controllo che avvisa (budget non approvato,
 * condizioni aperte) chiedono conferma con gli stessi avvisi; con il commento obbligatorio si apre il
 * campo. Bloccato, dice perché e porta dove si rimedia.
 */
function StepAction({
  it,
  onDone,
  secondary,
  primaryLink,
}: {
  it: TodoItem;
  onDone: (msg: DoneMsg) => void;
  secondary?: ReactNode;
  primaryLink?: ReactNode;
}) {
  const t = useT();
  const stateName = useStateName();
  const refresh = useRefreshTodo();
  const [asking, setAsking] = useState(false);
  const [text, setText] = useState("");
  const step = it.step;
  const run = useMutation({
    mutationFn: async () => {
      await api.transition(it.id, step!.to, text.trim() || undefined);
      // Accettato il work package agile nasce l'epic sulla board del team: la conferma porta lì.
      if (it.kind !== "wp") return null;
      return (await todoApi.bornEpics(it.id).catch(() => null))?.items[0] ?? null;
    },
    onSuccess: (epic) => {
      setAsking(false);
      setText("");
      // Ogni conferma porta dove si continua: l'epic appena nato, altrimenti la voce stessa.
      if (epic)
        onDone({
          text: t("todo.tasks.done.epic", { key: epic.key, board: epic.board }),
          link: { label: t("todo.tasks.done.addStories"), to: "/e/$key", params: { key: epic.key } },
        });
      else if (it.key)
        onDone({
          text: t("todo.s.done", { key: it.key }),
          link: { label: t("todo.tasks.done.open", { key: it.key }), to: "/e/$key", params: { key: it.key } },
        });
      else onDone(t("todo.s.done", { key: it.title }));
      refresh();
    },
  });
  if (!step) return <>{primaryLink ?? secondary}</>;
  const key = it.key ?? it.title;
  const blocked = step.blocked?.[0];
  const failed = (step.gates ?? []).filter((g) => !g.passed && g.message);
  const confirm = needsConfirm(step);
  const ready = !step.comment_required || text.trim().length > 0;
  const submit = (e: FormEvent) => {
    e.preventDefault();
    if (ready && !run.isPending) run.mutate();
  };
  const formId = `conferma-${it.id}`;
  return (
    <div className="flex flex-col gap-2">
      <div role="group" aria-label={t("todo.s.group", { key })} className="flex flex-wrap items-center gap-2">
        {primaryLink}
        <button
          type="button"
          className={`btn touch-44 ${primaryLink ? "" : "btn-primary"}`}
          disabled={!!blocked || run.isPending}
          title={blocked}
          aria-describedby={blocked ? `blocco-${it.id}` : undefined}
          aria-haspopup={confirm ? "dialog" : undefined}
          aria-expanded={confirm || step.comment_required ? asking : undefined}
          onClick={() => (confirm || step.comment_required ? setAsking(!asking) : run.mutate())}
        >
          {step.label || step.to}
        </button>
        {secondary}
      </div>
      {/* Ferma: ogni controllo non superato con il suo rimedio (chi non può scrivere il budget lo chiede). */}
      {blocked && (
        <ul
          id={`blocco-${it.id}`}
          className="m-0 flex list-none flex-col gap-1 p-0 text-[12.5px] text-muted"
          data-testid="dafare-blocco"
        >
          {it.estimate_waits && (
            <li className="text-fg">{t("todo.tasks.estimate.first", { who: it.estimate_waits })}</li>
          )}
          {failed.length === 0 ? (
            <li>{step.blocked.join("; ")}</li>
          ) : (
            failed.map((g, i) => (
              <li key={g.key + i} className="flex flex-wrap items-baseline gap-x-2 gap-y-1">
                <span>{g.message}</span>
                {it.key && <RemedyButton remedy={g.remedy} gateKey={g.key} elementKey={it.key} />}
              </li>
            ))
          )}
        </ul>
      )}
      {asking && (
        <form
          onSubmit={submit}
          role={confirm ? "alertdialog" : undefined}
          aria-labelledby={confirm ? formId : undefined}
          className={`flex flex-col gap-2 ${confirm ? "border-l-[3px] border-flag pl-3" : ""}`}
          data-testid={confirm ? "conferma-passaggio" : "motivazione-passaggio"}
        >
          {confirm && (
            <>
              <p id={formId} className="m-0 font-semibold">
                {t("budgetCheck.confirmTitle", { step: step.label })}
              </p>
              <ul className="m-0 flex list-disc flex-col gap-1 pl-5 text-[13px]">
                {step.confirm && (
                  <li>
                    {t(`transitions.confirm.${step.confirm}`, { label: step.label, key, to: stateName(step.to) })}
                  </li>
                )}
                {warningsOf(step).map((g) => (
                  <li key={g.key}>
                    {g.message} {it.key && <RemedyButton remedy={g.remedy} gateKey={g.key} elementKey={it.key} />}
                  </li>
                ))}
                {step.confirm && <li className="text-muted">{t("transitions.undo")}</li>}
              </ul>
            </>
          )}
          {step.comment_required && (
            <label className="flex min-w-0 flex-col gap-1">
              <span className="label text-muted">{t("todo.s.comment")}</span>
              <input
                autoFocus
                className="field"
                value={text}
                maxLength={2000}
                required
                onChange={(e) => setText(e.target.value)}
                onKeyDown={(e) => e.key === "Escape" && setAsking(false)}
              />
            </label>
          )}
          <div className="flex flex-wrap gap-2">
            <button
              className="btn btn-primary touch-44"
              autoFocus={!step.comment_required}
              disabled={!ready || run.isPending}
            >
              {step.confirm
                ? t("transitions.go", { label: step.label })
                : confirm
                  ? t("budgetCheck.confirmGo")
                  : t("todo.s.send")}
            </button>
            <button type="button" className="btn btn-quiet touch-44" onClick={() => setAsking(false)}>
              {t("todo.s.cancel")}
            </button>
          </div>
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
  const start = useMutation({
    mutationFn: () => testingApi.startRun(it.id),
    onSuccess: (r) => void nav({ to: "/test/runs/$id", params: { id: r.id } }),
  });
  return (
    <div className="flex flex-col gap-1.5">
      <div className="flex flex-wrap gap-2">
        <button
          type="button"
          className="btn btn-primary touch-44"
          disabled={start.isPending}
          onClick={() => start.mutate()}
        >
          {t(it.resume ? "todo.s.resume" : "todo.s.run")}
        </button>
        {it.context_id && (
          <Link to="/test/cycles/$id" params={{ id: it.context_id }} className="btn btn-quiet touch-44 no-underline">
            {t("todo.s.open")}
          </Link>
        )}
      </div>
      <ErrorNote error={start.error} />
    </div>
  );
}
