import { Rich, type NotificationText } from "./NotificationText";
import { str } from "./groups";

export function reviewNotice({ p, event, message }: NotificationText) {
  switch (event) {
    case "opened":
    case "submitted":
    case "clarification":
      return message(`review.${event}`, { team: str(p.team) });
    case "section":
      return message("review.section", { section: str(p.section) });
    case "unassigned":
      return message("review.unassigned", { team: str(p.team) });
    case "decided":
      return message("review.decided", { outcome: str(p.outcome) });
    case "dispute":
      return message("review.dispute", { outcome: str(p.outcome) });
    case "dispute_confirmed":
      return message("review.dispute_confirmed", { outcome: str(p.outcome) });
    case "dispute_changed":
      return message("review.dispute_changed", { outcome: str(p.outcome) });
  }
  return message("review.plain");
}

export function slaNotice({ p, event, message }: NotificationText) {
  switch (event) {
    case "reminder":
      return message("sla.reminder", { due: str(p.due), team: str(p.team) });
    case "overdue":
      return message("sla.overdue", { due: str(p.due) });
    case "escalation":
      return message("sla.escalation", { count: Number(p.late_days) || 0, team: str(p.team) });
    case "compile_reminder":
    case "compile_overdue":
      return message(`sla.${event}`, { due: str(p.due), team: str(p.team) });
    case "watch":
      return message("sla.watch", { count: Number(p.late_days) || 0, team: str(p.team) });
    case "phase_limit":
      return message("sla.phase_limit", { count: Number(p.days) || 0, phase: str(p.phase), limit: str(p.limit) });
    case "chased":
      return message("sla.chased", { count: Number(p.days) || 0, what: str(p.what), project: str(p.project) });
  }
  return message("sla.plain");
}

export function requirementNotice({ p, event, message }: NotificationText) {
  switch (event) {
    case "assigned":
    case "exception_revoked":
      return message(`requirement.${event}`, { requirement: str(p.requirement) });
    case "to_verify":
      return message("requirement.to_verify", { application: str(p.application) });
    case "bulk_ready":
      return message("requirement.bulk_ready", { count: Number(p.count) || 0 });
    case "bulk_verified":
      return message("requirement.bulk_verified", { count: Number(p.count) || 0 });
    case "verified":
    case "rejected":
      return message(`requirement.${event}`, { impact: str(p.impact) });
    case "exception_approved":
    case "exception_rejected":
    case "exception_expired":
      return message(`requirement.${event}`, { requirement: str(p.requirement) });
    case "exception_expiring":
      return message("requirement.exception_expiring", { date: str(p.expires_on) });
  }
  return message("requirement.plain");
}

export function documentNotice({ p, event, t, message }: NotificationText) {
  const when = p.due ? t("work.notifications.byDate", { due: str(p.due) }) : "";
  switch (event) {
    case "review_due":
    case "review_overdue":
    case "reading_overdue":
      return message(`document.${event}`, { due: str(p.due), version: String(p.version) });
    case "reading_requested":
    case "reading_reminder":
    case "reading_reopened":
      return message(`document.${event}`, { version: String(p.version), when });
    case "reading_overdue_summary":
      return message("document.reading_overdue_summary", { count: Number(p.missing) || 0 });
  }
  return message("document.plain");
}

export function riskNotice({ p, event, actor, key, by, quote, message }: NotificationText) {
  switch (event) {
    case "risk_accepted":
      return message("risk.risk_accepted", { until: str(p.until) });
    case "risk_rejected":
    case "risk_acceptance_expired":
      return message(`risk.${event}`);
    case "risk_review_due":
    case "risk_treatment_due":
      return message(`risk.${event}`, { due: str(p.due) });
    case "contract_expiring":
      return message("risk.contract_expiring", {
        contract: str(p.contract),
        provider: str(p.provider),
        date: str(p.end_date),
      });
    case "incident_classified":
      return message("risk.incident_classified", { outcome: str(p.outcome), scheme: str(p.scheme) });
    case "notification_due":
    case "notification_overdue":
      return message(`risk.${event}`, { stage: str(p.stage), scheme: str(p.scheme), due: str(p.due) });
    case "privacy_breach_possible":
      return message("risk.privacy_breach_possible", { due: str(p.due) });
    case "privacy_breach_to_assess":
      return <Rich k="privacy.page.notifToAssess" slots={{ actor, key, by, quote }} />;
  }
  return message("risk.plain");
}
