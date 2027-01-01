import type { Key } from "../../../i18n/core";
import { Rich, type NotificationText } from "./NotificationText";
import { portalPhase, str } from "./groups";

const portalPhaseKey = (p: Record<string, unknown>): Key => `notifications.messages.${portalPhase(p)}` as Key;

export function mentionNotice({ p, message }: NotificationText) {
  return message(p.inline ? "mention.inline" : "mention.plain");
}

export function commentNotice({ event, message }: NotificationText) {
  switch (event) {
    case "inline_comment":
    case "inline_reply":
    case "inline_resolved":
    case "inline_reopened":
      return message(`comment.${event}`);
  }
  return message("comment.plain");
}

export function roleNotice({ p, message }: NotificationText) {
  return message(p.group ? "role.group" : "role.user", { role: str(p.role_name).toLowerCase() });
}

export function phaseNotice({ p, portal, key, message }: NotificationText) {
  // Per chi usa solo il portale: cosa vuol dire per la sua richiesta, non il nome tecnico della fase.
  if (portal && !p.withdrawn) return <Rich k={portalPhaseKey(p)} params={{ to: str(p.to) }} slots={{ key }} />;
  if (p.withdrawn) return message("phase.withdrawn", { from: str(p.from), to: str(p.to), comment: str(p.comment) });
  if (p.comment) return message("phase.comment", { from: str(p.from), to: str(p.to), comment: str(p.comment) });
  return message("phase", { from: str(p.from), to: str(p.to) });
}

export function approvalNotice({ n, p, event, actor, key, message }: NotificationText) {
  if (event === "withdrawn" || event === "reminder" || event === "overdue" || event === "escalation")
    return message(`approval.${event}`, {
      stage: str(p.stage),
      reason: str(p.reason),
      due: str(p.due),
      waiting: str(p.waiting),
    });
  // Deciso d'ufficio da chi amministra al posto di chi legge: non aspetta più la sua decisione.
  if (event === "by_admin_approved" || event === "by_admin_rejected" || event === "by_admin_deferred")
    return (
      <Rich
        k={`separation.notif.${event}`}
        params={{ stage: str(p.stage), reason: str(p.reason) }}
        slots={{ actor, key }}
      />
    );
  if (event === "ratified" || event === "not_ratified")
    return <Rich k={`waivers.notif.${event}`} params={{ body: str(p.body), stage: str(p.stage) }} slots={{ key }} />;
  // L'avviso di firma dice di che cosa si tratta (chiave e titolo), non in che «fase» sta.
  if (n.title) return <Rich k="portal.notif.firma" params={{ title: n.title }} slots={{ key }} />;
  if (!n.element_key && p.title)
    return <Rich k="portal.notif.firma" params={{ title: str(p.title) }} slots={{ key: str(p.stage) }} />;
  return message(event === "nobody" ? "approval.nobody" : "approval", { stage: str(p.stage) });
}

export function referentNotice({ p, event, actor, key, message }: NotificationText) {
  if (event === "estimate_nudge") return <Rich k="notifications.messages.estimateNudge" slots={{ actor, key }} />;
  if (event === "doc_nudge")
    return (
      <Rich
        k="notifications.messages.docNudge"
        params={{ document: str(p.document), project: str(p.project) }}
        slots={{ actor }}
      />
    );
  // «Non mi serve più»: il richiedente chiede di chiudere, chi la segue risponde.
  if (event === "follow_nudge")
    return p.quote ? (
      <Rich k="portal.notif.nudge" params={{ quote: str(p.quote) }} slots={{ actor, key }} />
    ) : (
      <Rich k="portal.notif.nudgeNoNote" slots={{ actor, key }} />
    );
  if (event === "close_requested")
    return (
      <Rich k="requesterWithdrawal.notif.closeRequested" params={{ quote: str(p.quote) }} slots={{ actor, key }} />
    );
  if (event === "close_closed") return <Rich k="requesterWithdrawal.notif.closeClosed" slots={{ actor, key }} />;
  if (event === "close_declined")
    return <Rich k="requesterWithdrawal.notif.closeDeclined" params={{ quote: str(p.quote) }} slots={{ actor, key }} />;
  if (event === "question_asked")
    return <Rich k="requestPage.notif.asked" params={{ quote: str(p.quote) }} slots={{ actor, key }} />;
  if (event === "question_answered")
    return <Rich k="requestPage.notif.answered" params={{ quote: str(p.quote) }} slots={{ actor, key }} />;
  if (event === "estimate_proposed" || event === "estimate_declined" || event === "estimate_not_enough")
    return <Rich k={`requestPage.notif.${event}`} params={{ quote: str(p.quote) }} slots={{ actor, key }} />;
  if (event === "estimate_accepted") return <Rich k="requestPage.notif.estimate_accepted" slots={{ actor, key }} />;
  if (event === "clarify_asked")
    return <Rich k="portal.chiarimento.notif.asked" params={{ quote: str(p.quote) }} slots={{ actor, key }} />;
  if (event === "clarify_answered")
    return <Rich k="portal.chiarimento.notif.answered" params={{ quote: str(p.quote) }} slots={{ actor, key }} />;
  if (event === "return_answered")
    return <Rich k="portal.chiarimento.notif.returnAnswered" params={{ quote: str(p.quote) }} slots={{ actor, key }} />;
  if (event === "request_corrected") return <Rich k="portal.chiarimento.notif.corrected" slots={{ actor, key }} />;
  return message("referent");
}
