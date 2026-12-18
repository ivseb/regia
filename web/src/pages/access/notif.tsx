// Notifiche della revisione degli accessi (tipo «access», internal/engine/notify/access.go): testo e
// destinazione. Le email usano lo stesso percorso (notify.AccessLink).
import type { ReactNode } from "react";
import { Link } from "@tanstack/react-router";
import { useT } from "../../i18n/react";
import { fmtDate } from "../../i18n/format";

const str = (v: unknown) => (typeof v === "string" ? v : "");

export function AccessDescribe({ p }: { p: Record<string, unknown> }) {
  const t = useT();
  const ev = str(p.event);
  const count = Number(p.count) || 1;
  const due = str(p.due) ? t("accessi.notif.due", { date: fmtDate(str(p.due)) }) : "";
  const title = str(p.title);
  switch (ev) {
    case "review_assigned":
      return (
        <>
          {t("accessi.notif.assigned", { title, count })}
          {due}
        </>
      );
    case "review_reminder":
      return (
        <>
          {t("accessi.notif.reminder", { title, count })}
          {due}
        </>
      );
    case "review_overdue":
      return <>{t("accessi.notif.overdue", { title, count })}</>;
    case "revoke_to_apply":
      return <>{t("accessi.notif.toApply", { title, count })}</>;
    case "expiry_soon":
    case "expired": {
      const what = str(p.what);
      const w =
        what === "role"
          ? t("accessi.notif.what.role", { member: str(p.member), role: str(p.role) })
          : what === "group"
            ? t("accessi.notif.what.group", { member: str(p.member), group: str(p.group) })
            : t("accessi.notif.what.member", { member: str(p.member) });
      return (
        <>
          {ev === "expired"
            ? t("accessi.notif.expired", { what: w })
            : t("accessi.notif.expirySoon", { what: w, date: fmtDate(str(p.at)) })}
        </>
      );
    }
  }
  return <>{t("accessi.notif.plain", { title })}</>;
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
        to="/configurazione/persone"
        search={{ tab: "membri", sel: str(payload.member_id) || undefined }}
        className={className}
        onClick={onClick}
      >
        {children}
      </Link>
    );
  }
  if (ev === "review_assigned" || ev === "review_reminder") {
    return (
      <Link to="/revisioni-accessi" className={className} onClick={onClick}>
        {children}
      </Link>
    );
  }
  const n = Number(payload.number);
  return n > 0 ? (
    <Link
      to="/configurazione/revisioni-accessi/$number"
      params={{ number: String(n) }}
      className={className}
      onClick={onClick}
    >
      {children}
    </Link>
  ) : (
    <Link to="/configurazione/revisioni-accessi" className={className} onClick={onClick}>
      {children}
    </Link>
  );
}
