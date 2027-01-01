import { Rich, type NotificationText } from "./NotificationText";
import { str } from "./groups";

export function vulnerabilityNotice({ p, event, t, actor, key, message }: NotificationText) {
  const count = Number(p.count) || 0;
  const many = t("work.notifications.vuln.count", { count });
  switch (event) {
    case "vuln_due_soon":
      return message("vuln.vuln_due_soon", { many, due: str(p.due) });
    case "vuln_overdue":
      return message("vuln.vuln_overdue", { many, step: str(p.step), days: Number(p.days) || 0 });
    case "vuln_exception_approved":
    case "vuln_exception_expiring":
      return message(`vuln.${event}`, { exception: str(p.exception), until: str(p.until) });
    case "security_ask":
      return <Rich k="posture.notif.ask" slots={{ actor, key }} />;
    case "security_answer":
      return <Rich k="posture.notif.answer" slots={{ actor, key }} />;
    case "action_checked":
    case "action_back":
      return <Rich k={event === "action_back" ? "actions.notif.back" : "actions.notif.checked"} slots={{ key }} />;
    case "action_time":
      return <Rich k="actions.notif.time" params={{ until: str(p.until) }} slots={{ actor, key }} />;
    case "action_granted":
    case "action_refused":
      return (
        <Rich
          k={event === "action_granted" ? "actions.notif.granted" : "actions.notif.refused"}
          params={{ until: str(p.until) }}
          slots={{ key }}
        />
      );
    case "action_closed":
      return <Rich k="actions.notif.closed" slots={{ actor, key }} />;
    case "closure_waiting":
      return <Rich k="posture.notif.closure" slots={{ actor, key }} />;
    case "closure_decided":
      return <Rich k={p.accepted ? "posture.notif.closureYes" : "posture.notif.closureNo"} slots={{ actor, key }} />;
    case "security_report":
      return <>{t("posture.notif.monthly")}</>;
    case "connection_stopped":
      return <Rich k="posture.notif.stopped" params={{ date: str(p.since) }} slots={{ key }} />;
    case "connections_stopped":
      return <>{t("posture.notif.stoppedMany", { count })}</>;
    case "app_opened":
      return (
        <Rich
          k={
            !p.waiting
              ? "posture.notif.opened"
              : p.security
                ? "posture.notif.openedConfirm"
                : "posture.notif.openedWaiting"
          }
          params={{ environment: str(p.environment) }}
          slots={{ key }}
        />
      );
    case "apps_opened":
      return <>{t("posture.notif.openedMany", { count })}</>;
    case "app_exploited":
      return (
        <Rich
          k={
            p.accepted
              ? "posture.notif.exploitedAccepted"
              : p.due
                ? "posture.notif.exploited"
                : "posture.notif.exploitedUndated"
          }
          params={{ count, date: str(p.due) }}
          slots={{ key }}
        />
      );
    case "apps_exploited":
      return <>{t("posture.notif.exploitedMany", { count })}</>;
    case "app_secrets":
      return (
        <Rich
          k={p.due ? "posture.notif.secrets" : "posture.notif.secretsUndated"}
          params={{ count, date: str(p.due) }}
          slots={{ key }}
        />
      );
    case "apps_secrets":
      return <>{t("posture.notif.secretsMany", { count })}</>;
    case "release_unapproved":
      return count > 1 ? (
        <Rich k="posture.notif.unapprovedOfApp" params={{ count }} slots={{ key }} />
      ) : (
        <Rich
          k={p.asked ? "posture.notif.refused" : "posture.notif.unapproved"}
          params={{ version: str(p.version), environment: str(p.environment) }}
          slots={{ key }}
        />
      );
    case "releases_unapproved":
      return <>{t("posture.notif.unapprovedMany", { count })}</>;
    case "pipeline_key_soon":
    case "pipeline_key_ended":
      return (
        <Rich
          k={event === "pipeline_key_soon" ? "posture.notif.keySoon" : "posture.notif.keyEnded"}
          params={{ date: str(p.until) }}
          slots={{ key }}
        />
      );
    case "protection_soon":
    case "protection_ended":
      return (
        <>
          {t(p.event === "protection_soon" ? "posture.notif.retestSoon" : "posture.notif.retestEnded", {
            name: str(p.protection),
            date: str(p.until),
          })}
        </>
      );
    case "vuln_plan_step_late":
      return (
        <Rich
          k="waivers.notif.stepLate"
          params={{ exception: str(p.exception), step: Number(p.step) || 0, due: str(p.due) }}
          slots={{ key }}
        />
      );
    case "vuln_exception_rejected":
    case "vuln_exception_expired":
    case "vuln_exception_revoked":
      return message(`vuln.${event}`, { exception: str(p.exception) });
  }
  return message("vuln.plain");
}
