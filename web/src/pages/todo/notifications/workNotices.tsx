import { tr, type Key } from "../../../i18n/core";
import { fmtDate } from "../../../i18n/format";
import { weekLabel } from "../../../api/tempoApi";
import { Rich, type NotificationText } from "./NotificationText";
import { str } from "./groups";

export function reportNotice({ p, event, t, actor, key, quote, message }: NotificationText) {
  switch (event) {
    case "due":
    case "overdue":
      return message(`report.${event}`, { due: str(p.due) });
    case "submitted": {
      const rag = str(p.overall);
      const overall =
        rag === "green" || rag === "amber" || rag === "red" ? t(`work.notifications.rag.${rag}` as Key) : "";
      return message("report.submitted", { overall });
    }
    case "update_requested":
      return <Rich k="projects.statusReports.notify" slots={{ actor, key, quote }} />;
  }
  return message("report.plain");
}

export function timesheetNotice({ p, event, message }: NotificationText) {
  const week = str(p.week) ? weekLabel(str(p.week)) : "";
  switch (event) {
    case "submitted":
      return message("timesheet.submitted", { member: str(p.member), week, count: Number(p.count) || 1 });
    case "approved":
    case "reopened":
      return message(`timesheet.${event}`, { week });
    case "rejected":
      return message("timesheet.rejected", { week, comment: str(p.comment) });
    case "correction":
      return message("timesheet.correction", { member: str(p.member), week, comment: str(p.comment) });
    case "correction_declined":
      return message("timesheet.correction_declined", { week, comment: str(p.comment) });
  }
  return message("timesheet.plain", { week });
}

export function projectNotice({ n, p, event, message }: NotificationText) {
  switch (event) {
    case "conflict":
      return message("project.conflict", {
        project: str(p.project),
        other: str(p.other),
        application: str(p.application),
        until: p.until ? fmtDate(str(p.until)) : "",
      });
    case "claim_submitted":
      return message("project.claim_submitted", { number: String(p.number ?? ""), work_package: str(p.work_package) });
    case "deliverable_delivered":
      return message("project.deliverable_delivered");
    case "dependency_late":
      return message("project.dependency_late", {
        milestone: str(p.milestone),
        other: str(p.other),
        project: str(p.project),
        need: p.need ? fmtDate(str(p.need)) : "",
        date: p.date ? fmtDate(str(p.date)) : "",
      });
    // Il perimetro del progetto che cambia, a chi segue la richiesta.
    case "scope_asked":
    case "scope_approved":
    case "scope_rejected": {
      const parts = (["removed", "added"] as const)
        .filter((k) => p[k])
        .map((k) => tr(`projects.scope.notif.${k}`, { items: str(p[k]) }));
      return (
        <>
          {tr(`projects.scope.notif.${event.slice(6)}` as Key, { project: str(p.project), cr: str(p.change_request) })}:{" "}
          {parts.join(", ")}
        </>
      );
    }
    // Campagna di demand: apertura, invito e sollecito di una scadenza.
    case "campaign_open":
      return <Rich k="campaign.notif.open" params={{ campaign: str(p.campaign) }} />;
    case "campaign_invite":
      return <Rich k="campaign.notif.invite" params={{ campaign: str(p.campaign) }} />;
    case "campaign_decided":
      return p.outcome === "approved" ? (
        <>
          <Rich
            k="campaign.approval.notif.approved"
            params={{ campaign: str(p.campaign), count: Number(p.started) || 0 }}
          />
          {Number(p.left) > 0 && `, ${tr("campaign.approval.notif.left", { count: Number(p.left) })}`}
        </>
      ) : (
        <Rich k="campaign.approval.notif.refused" params={{ campaign: str(p.campaign), reason: str(p.reason) }} />
      );
    case "campaign_reminder":
      return (
        <Rich
          k="campaign.notif.reminder"
          params={{
            campaign: str(p.campaign),
            phase: str(p.phase),
            due: p.due ? fmtDate(str(p.due)) : "",
            incomplete: Number(p.incomplete) || 0,
          }}
        />
      );
  }
  return n.text ? <>{n.text}</> : message("project.plain");
}

export function programNotice({ p }: NotificationText) {
  if (p.condition === "late") return tr("programs.late");
  if (p.condition === "today") return tr("programs.today");
  if (p.condition === "soon") return tr("programs.soon");
  return tr("programs.notice");
}
