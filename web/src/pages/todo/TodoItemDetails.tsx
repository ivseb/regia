import type { ReactNode } from "react";
import { euro } from "../../components/ui";
import { useT } from "../../i18n/react";
import { lookup, type Key } from "../../i18n/core";
import { fmtDate, fmtDateTime, fmtNumber } from "../../i18n/format";
import type { TodoItem } from "../../api/todoApi";
import { Chip } from "./TodoParts";
import { waitingText } from "./waitingTime";

export function Context({
  it,
  first = false,
}: {
  it: TodoItem;
  /** Non segue altro testo: niente punto davanti. */ first?: boolean;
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
    case "money_ask":
    case "plan_days":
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
    case "return_decide":
    case "close_decide":
    case "money_held":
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
      {first ? "" : " · "}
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

export function Chips({ it, stateName }: { it: TodoItem; stateName: (s: string) => string }) {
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
