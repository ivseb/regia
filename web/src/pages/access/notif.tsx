// Notifiche della revisione degli accessi (tipo «access», internal/engine/notify/access.go): testo e
// destinazione. Le email usano lo stesso percorso (notify.AccessLink).
import type { ReactNode } from "react";
import { Link } from "@tanstack/react-router";
import { useT } from "../../i18n/react";
import { errorText } from "../../i18n/core";
import { fmtDate } from "../../i18n/format";

const str = (v: unknown) => (typeof v === "string" ? v : "");

export function AccessDescribe({ p }: { p: Record<string, unknown> }) {
  const t = useT();
  const ev = str(p.event);
  const count = Number(p.count) || 1;
  const due = str(p.due) ? t("access.notif.due", { date: fmtDate(str(p.due)) }) : "";
  const title = str(p.title);
  switch (ev) {
    case "review_assigned":
      return (
        <>
          {t("access.notif.assigned", { title, count })}
          {due}
        </>
      );
    case "review_reminder":
      return (
        <>
          {t("access.notif.reminder", { title, count })}
          {due}
        </>
      );
    case "emergency_access":
      return (
        <>
          {t("access.notif.emergency", { member: str(p.member), target: str(p.target), hours: Number(p.hours) || 0 })}
        </>
      );
    case "emergency_review_due":
      return <>{t("access.notif.emergencyEnded", { member: str(p.member), target: str(p.target) })}</>;
    case "review_overdue":
      return <>{t("access.notif.overdue", { title, count })}</>;
    case "revoke_to_apply":
      return <>{t("access.notif.toApply", { title, count })}</>;
    case "assignment_confirm":
      return (
        <>
          {t("identity.notif.confirm", {
            member: str(p.member),
            from: str(p.from_unit),
            to: str(p.to_unit),
            count,
            date: fmtDate(str(p.at)),
          })}
        </>
      );
    case "reorg_failed":
      return (
        <>
          {t("reorg.notif", {
            title,
            date: fmtDate(str(p.date)),
            reason: errorText(str(p.code), str(p.detail)).replace(/\.$/, ""),
          })}
        </>
      );
    case "groups_unreadable":
      return <>{t("identity.trial.notif")}</>;
    case "assignment_lapsed":
      return <>{t("identity.notif.lapsed", { member: str(p.member), role: str(p.role), unit: str(p.unit) })}</>;
    case "expiry_soon":
    case "expired": {
      const what = str(p.what);
      const w =
        what === "role"
          ? t("access.notif.what.role", { member: str(p.member), role: str(p.role) })
          : what === "group"
            ? t("access.notif.what.group", { member: str(p.member), group: str(p.group) })
            : t("access.notif.what.member", { member: str(p.member) });
      return (
        <>
          {ev === "expired"
            ? t("access.notif.expired", { what: w })
            : t("access.notif.expirySoon", { what: w, date: fmtDate(str(p.at)) })}
        </>
      );
    }
  }
  return <>{t("access.notif.plain", { title })}</>;
}

export function AccessNotifLink({
  payload,
  className,
  onClick,
  children,
}: {
  payload: Record<string, unknown>;
  className: string;
  onClick: () => void;
  children: ReactNode;
}) {
  const ev = str(payload.event);
  if (ev === "expiry_soon" || ev === "expired") {
    return (
      <Link
        to="/settings/people"
        search={{ tab: "members", sel: str(payload.member_id) || undefined }}
        className={className}
        onClick={onClick}
      >
        {children}
      </Link>
    );
  }
  if (ev === "reorg_failed") {
    return (
      <Link to="/settings/organization/reorgs" className={className} onClick={onClick}>
        {children}
      </Link>
    );
  }
  if (ev === "groups_unreadable") {
    return (
      <Link to="/settings/access" search={{ tab: "identity" }} className={className} onClick={onClick}>
        {children}
      </Link>
    );
  }
  if (ev === "assignment_confirm" || ev === "assignment_lapsed") {
    return (
      <Link to="/settings/organization" className={className} onClick={onClick}>
        {children}
      </Link>
    );
  }
  if (
    ev === "review_assigned" ||
    ev === "review_reminder" ||
    ev === "emergency_access" ||
    ev === "emergency_review_due"
  ) {
    return (
      <Link to="/access-reviews" className={className} onClick={onClick}>
        {children}
      </Link>
    );
  }
  const n = Number(payload.number);
  return n > 0 ? (
    <Link to="/settings/access-reviews/$number" params={{ number: String(n) }} className={className} onClick={onClick}>
      {children}
    </Link>
  ) : (
    <Link to="/settings/access-reviews" className={className} onClick={onClick}>
      {children}
    </Link>
  );
}
