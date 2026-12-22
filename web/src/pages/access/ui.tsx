// Pezzi comuni della revisione degli accessi: navigazione, stati, esiti, una voce da decidere.
import { useState, type ReactNode } from "react";
import { Link } from "@tanstack/react-router";
import { useT } from "../../i18n/react";
import { fmtDate } from "../../i18n/format";
import { Tag } from "../../components/adminUi";
import { daysTo, type Campaign, type Item, type Outcome } from "../../api/accessApi";

export type ReviewsTab = "campaigns" | "applications" | "deadlines";

/** Sotto-navigazione di Revisione degli accessi. */
export function ReviewsNav({ active }: { active: ReviewsTab | "campaign" | "application" }) {
  const t = useT();
  const cls = (on: boolean) =>
    `shrink-0 pb-2.5 no-underline ${on ? "border-b-2 border-fg font-semibold text-fg" : "text-muted hover:text-fg"}`;
  const tabs: { k: ReviewsTab; label: string }[] = [
    { k: "campaigns", label: t("access.nav.campaigns") },
    { k: "applications", label: t("access.nav.applications") },
    { k: "deadlines", label: t("access.nav.expiring") },
  ];
  const on = (k: ReviewsTab) =>
    active === k || (k === "campaigns" && active === "campaign") || (k === "applications" && active === "application");
  return (
    <nav aria-label={t("access.nav.label")} className="flex gap-6 overflow-x-auto border-b border-hair px-4 md:px-7">
      {tabs.map((x) => (
        <Link
          key={x.k}
          to="/settings/access-reviews"
          search={{ tab: x.k }}
          className={cls(on(x.k))}
          aria-current={on(x.k) ? "page" : undefined}
        >
          {x.label}
        </Link>
      ))}
    </nav>
  );
}

export function StatusChip({ c }: { c: Pick<Campaign, "status" | "overdue"> }) {
  const t = useT();
  if (c.status === "open" && c.overdue) return <Tag tone="danger">{t("access.status.overdue")}</Tag>;
  return (
    <Tag tone={c.status === "open" ? "accent" : c.status === "closed" ? "ok" : "muted"}>
      {t(`access.status.${c.status}`)}
    </Tag>
  );
}

export function DueText({ due, status }: { due: string | null; status: string }) {
  const t = useT();
  if (!due) return <span className="text-muted">{t("access.due.none")}</span>;
  const d = daysTo(due);
  const late = status === "open" && d < 0;
  return (
    <span className={late ? "text-danger" : ""}>
      {fmtDate(due)}
      {status === "open" && (
        <span className="text-muted">
          {" "}
          ·{" "}
          {d < 0
            ? t("access.due.late", { count: -d })
            : d === 0
              ? t("access.due.today")
              : t("access.due.in", { count: d })}
        </span>
      )}
    </span>
  );
}

const OUTCOME_TONE: Record<Outcome, "muted" | "accent" | "ok" | "flag" | "danger" | "fg"> = {
  none: "muted",
  applied: "ok",
  gone: "muted",
  to_apply: "flag",
  idp_todo: "flag",
  idp_done: "ok",
  app_requested: "flag",
  app_verified: "ok",
  manual_done: "ok",
  failed: "danger",
};

export function OutcomeChip({ it }: { it: Pick<Item, "outcome" | "outcome_code"> }) {
  const t = useT();
  if (it.outcome === "none") return null;
  const reason =
    it.outcome_code &&
    it.outcome_code !== "manual" &&
    it.outcome_code !== "import" &&
    it.outcome_code !== "idp_verified"
      ? t(`access.code.${it.outcome_code}` as never)
      : "";
  return (
    <Tag tone={OUTCOME_TONE[it.outcome]} title={reason || undefined}>
      {t(`access.outcome.${it.outcome}`)}
    </Tag>
  );
}

export function DecisionChip({ it }: { it: Pick<Item, "decision" | "auto_decided"> }) {
  const t = useT();
  if (it.decision === "pending") return <Tag tone="muted">{t("access.decision.pending")}</Tag>;
  return (
    <Tag tone={it.decision === "keep" ? "ok" : "danger"}>
      {t(`access.decision.${it.decision}`)}
      {it.auto_decided ? ` · ${t("access.decision.auto")}` : ""}
    </Tag>
  );
}

/** Dettagli che aiutano a decidere: email, ultimo accesso, privilegi, IdP, persona sospesa. */
export function ItemHints({ it }: { it: Item }) {
  const t = useT();
  const s = it.snapshot;
  const str = (k: string) => (typeof s[k] === "string" ? (s[k] as string) : "");
  const hints: ReactNode[] = [];
  if (str("email"))
    hints.push(
      <span key="e" className="break-all">
        {str("email")}
      </span>,
    );
  if (str("account_key") && str("account_key") !== str("email"))
    hints.push(
      <span key="k" className="font-mono">
        {str("account_key")}
      </span>,
    );
  const last = str("last_login_at");
  hints.push(
    <span key="l">{last ? t("access.hint.lastLogin", { date: fmtDate(last) }) : t("access.hint.neverLogged")}</span>,
  );
  if (s.dormant === true && last)
    hints.push(
      <span key="d" className="text-flag">
        {t("access.hint.dormant")}
      </span>,
    );
  if (s.admin === true || s.privileged === true)
    hints.push(
      <span key="a" className="font-semibold text-flag">
        {t("access.hint.privileged")}
      </span>,
    );
  if (s.idp_managed === true) hints.push(<span key="i">{t("access.hint.idp")}</span>);
  if (s.member_status === "suspended")
    hints.push(
      <span key="s" className="font-semibold text-danger">
        {t("access.hint.memberSuspended")}
      </span>,
    );
  if (s.member_status === "none")
    hints.push(
      <span key="n" className="text-flag">
        {t("access.hint.unmatched")}
      </span>,
    );
  if (str("member_type") === "requester") hints.push(<span key="r">{t("access.hint.requester")}</span>);
  if (typeof s.stakeholder_roles === "number" && it.kind === "membership")
    hints.push(<span key="sr">{t("access.hint.stakeholder", { count: s.stakeholder_roles })}</span>);
  if (str("expires_at") || str("access_until"))
    hints.push(
      <span key="x">{t("access.hint.expires", { date: fmtDate(str("expires_at") || str("access_until")) })}</span>,
    );
  if (typeof s.members === "number" && it.kind === "group_role")
    hints.push(<span key="m">{t("access.hint.groupMembers", { count: s.members })}</span>);
  return <span className="flex flex-wrap gap-x-2 gap-y-0.5 text-[12px] text-muted">{hints}</span>;
}

export function itemTitle(t: ReturnType<typeof useT>, it: Item): string {
  switch (it.kind) {
    case "role":
      return t("access.item.role", { role: it.target });
    case "group":
      return t("access.item.group", { group: it.target });
    case "group_role":
      return t("access.item.groupRole", { role: it.target });
    case "membership":
      return t("access.item.membership");
    case "app_role":
    case "unit_assignment":
      return it.target;
  }
}

/** Decisione su una voce: conferma subito, revoca con la nota. */
export function DecideButtons({
  pending,
  onDecide,
}: {
  pending: boolean;
  onDecide: (decision: "keep" | "revoke", note: string) => void;
}) {
  const t = useT();
  const [note, setNote] = useState<string | null>(null);
  if (note !== null) {
    return (
      <form
        className="flex w-full flex-col gap-1.5"
        onSubmit={(e) => {
          e.preventDefault();
          if (note.trim()) onDecide("revoke", note.trim());
        }}
      >
        <label className="flex flex-col gap-1">
          <span className="label">{t("access.decide.why")}</span>
          <textarea className="field min-h-[56px]" value={note} onChange={(e) => setNote(e.target.value)} autoFocus />
        </label>
        <span className="flex gap-2">
          <button className="btn btn-danger py-1" disabled={pending || !note.trim()}>
            {t("access.decide.revokeNow")}
          </button>
          <button type="button" className="btn py-1" onClick={() => setNote(null)}>
            {t("settings.common.annulla")}
          </button>
        </span>
      </form>
    );
  }
  return (
    <span className="flex gap-2">
      <button type="button" className="btn py-1" disabled={pending} onClick={() => onDecide("keep", "")}>
        {t("access.decide.keep")}
      </button>
      <button type="button" className="btn py-1 text-danger" disabled={pending} onClick={() => setNote("")}>
        {t("access.decide.revoke")}
      </button>
    </span>
  );
}
