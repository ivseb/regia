import type { Key } from "../../../i18n/core";
import { dayText } from "../../../api/substitutesApi";
import { Rich, type NotificationText } from "./NotificationText";
import { str } from "./groups";

/** Che cosa è successo a una seduta (notify/meetings.go): ogni evento ha la sua frase. */
const MEETING_EVENTS = [
  "scheduled",
  "series_scheduled",
  "moved",
  "relocated",
  "cancelled",
  "series_moved",
  "series_cancelled",
  "booking_removed",
];

export function adminNotice({ p, event, actor, key }: NotificationText) {
  const params = { who: str(p.in_place_of), reason: str(p.reason) };
  const e = event.startsWith("field_locked_") ? "field_locked" : event;
  const known = [
    "review_answer",
    "review_decide",
    "review_prescription",
    "review_assign",
    "gate_override",
    "field_locked",
  ];
  const k = known.includes(e) ? e : params.reason ? "withReason" : "plain";
  return <Rich k={`byAdmin.notif.${k}` as Key} params={params} slots={{ actor, key }} />;
}

export function correctionNotice({ p, actor, key }: NotificationText) {
  return (
    <Rich k="correction.notif.line" params={{ fields: str(p.fields), reason: str(p.reason) }} slots={{ actor, key }} />
  );
}

export function configNotice({ p, event }: NotificationText) {
  const params = { by: str(p.by), title: str(p.title), note: str(p.note) };
  const k = ["proposed", "approved", "rejected", "superseded", "withdrawn"].includes(event) ? event : "plain";
  return <Rich k={`settings.quattroOcchi.notif.${k}` as Key} params={params} />;
}

export function externalNotice({ p, event }: NotificationText) {
  const k = event === "asked" || event === "settled" ? event : "plain";
  return <Rich k={`externals.notif.${k}`} params={{ by: str(p.by), name: str(p.name) }} />;
}

export function delegationNotice({ p, event }: NotificationText) {
  const params = { member: str(p.member), actor: str(p.actor), from: dayText(str(p.from)), to: dayText(str(p.to)) };
  return (
    <Rich
      k={
        event === "named_by"
          ? "substitutes.notif.named_by"
          : event === "revoked"
            ? "substitutes.notif.revoked"
            : "substitutes.notif.named"
      }
      params={params}
    />
  );
}

export function meetingNotice({ p, event, t, actor, key }: NotificationText) {
  const params = {
    title: str(p.title),
    body: str(p.body),
    date: dayText(str(p.date)),
    time: str(p.time),
    before_date: dayText(str(p.before_date)),
    before_time: str(p.before_time),
    reason: str(p.reason),
    count: Number(p.count) || 0,
    why: str(p.reason) ? t("notifications.meeting.notif.why", { reason: str(p.reason) }) : "",
  };
  // Proposta al comitato e punto aggiunto.
  if (event === "proposal")
    return <Rich k="committee.notif.proposal" params={{ body: str(p.body), ask: str(p.ask) }} slots={{ actor, key }} />;
  if (event === "proposal_added") return <Rich k="committee.notif.proposalAdded" params={params} slots={{ key }} />;
  if (event === "proposal_withdrawn")
    return <Rich k="committee.notif.proposalWithdrawn" params={{ body: str(p.body) }} slots={{ actor, key }} />;
  if (event === "proposal_declined")
    return <Rich k="committee.notif.proposalDeclined" params={params} slots={{ key }} />;
  if (event === "agenda_added")
    return <Rich k="committee.notif.agendaAdded" params={{ ...params, item: str(p.item) }} slots={{ actor }} />;
  const k = MEETING_EVENTS.includes(event) ? event : "plain";
  return <Rich k={`notifications.meeting.notif.${k}` as Key} params={params} slots={{ actor, key }} />;
}

export function orgNotice({ p, event, key }: NotificationText) {
  const known = ["phase_enter", "created", "approval_opened"].includes(event);
  return (
    <Rich
      k={(known ? `settings.avvisi.notif.${event}` : "settings.avvisi.notif.plain") as Key}
      params={{
        stage: str(p.stage),
        process: str(p.process),
        message_suffix: str(p.message) ? `: ${str(p.message)}` : "",
      }}
      slots={{ key }}
    />
  );
}

export function automationNotice({ p, t, key }: NotificationText) {
  return str(p.message) ? (
    <>
      {key} {str(p.message)}
    </>
  ) : (
    <>
      {key} {t("settings.regole.notif.vuota", { rule: str(p.rule) })}
    </>
  );
}

export function aiNotice({ p, event, t }: NotificationText) {
  if (event === "budget_warning")
    return <Rich k="ai.notif.budget_warning" params={{ percent: Number(p.percent) || 0, month: str(p.month) }} />;
  if (event === "wiki_failed") return <>{t("ai.notif.wiki_failed")}</>;
  return <>{t("ai.notif.plain")}</>;
}
