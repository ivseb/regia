import { loc } from "../../i18n/format";
import { decisionName, historyLabel, type HistoryEntry } from "./historyText";

export function approvalLine({ t, h, field, added }: HistoryEntry): string {
  if (field === "withdrawn")
    return added?.to
      ? t("withdrawal.historyBack", {
          stage: String(added?.stage ?? ""),
          to: String(added.to),
          reason: String(added?.reason ?? ""),
        })
      : t("withdrawal.history", { stage: String(added?.stage ?? ""), reason: String(added?.reason ?? "") });
  if (field === "together_partial")
    return t("work.partialSet.storia", {
      covered: ((added?.covered as unknown[]) ?? []).map(String).join(", "),
      remaining: ((added?.remaining as unknown[]) ?? []).map(String).join(", "),
    });
  if (field === "reminded") return t("reminder.history", { stage: String(added?.stage ?? "") });
  if (field === "overdue") return t("reminder.historyOverdue", { stage: String(added?.stage ?? "") });
  if (field === "reassigned")
    return h("approvalReassigned", {
      from: String(added?.from ?? "?"),
      to: String(added?.to ?? "?"),
      reason: String(added?.reason ?? ""),
    });
  // Comitati: decisione riaperta per correggerla, condizioni soddisfatte o riaperte.
  if (field === "reopened")
    return t("committees.storia.reopened", {
      decision: decisionName(String(added?.decision ?? "")),
      stage: String(added?.stage ?? ""),
      reason: String(added?.reason ?? ""),
    });
  if (field === "condition_met")
    return t("committees.storia.conditionMet", { condition: String(added?.condition ?? "") });
  if (field === "condition_reopened")
    return t("committees.storia.conditionReopened", { condition: String(added?.condition ?? "") });
  return field === "requested"
    ? h("approvalRequested")
    : added?.comment
      ? h("approvalDecidedComment", { decision: decisionName(String(added?.decision)), comment: String(added.comment) })
      : h("approvalDecided", { decision: decisionName(String(added?.decision)) });
}

const when = (v: unknown) => (v ? new Date(String(v)).toLocaleDateString(loc()) : "");

export function meetingLine({ t, h, field, added }: HistoryEntry): string {
  const day = when(added?.scheduled_at);
  if (field === "agenda") return h("meetingAgenda", { body: String(added?.body), when: day });
  if (field === "minutes") return h("meetingMinutes", { body: String(added?.body), when: day });
  // Comitati: seduta spostata o annullata, decisione corretta o rettificata.
  if (field === "moved") return t("committees.storia.meetingMoved", { body: String(added?.body), when: day });
  if (field === "cancelled")
    return t("committees.storia.meetingCancelled", {
      body: String(added?.body),
      when: day,
      reason: String(added?.reason ?? ""),
    });
  if (field === "corrected" || field === "rectified") {
    const to = historyLabel(`outcome.${String(added?.decision)}`) ?? String(added?.decision);
    return t(field === "corrected" ? "committees.storia.decisionCorrected" : "committees.storia.decisionAmended", {
      body: String(added?.body),
      when: day,
      outcome: to,
      reason: String(added?.reason ?? ""),
    });
  }
  const outcome = historyLabel(`outcome.${String(added?.decision)}`) ?? String(added?.decision);
  return (
    h("meetingDecision", { body: String(added?.body), when: day, outcome }) +
    (added?.conditions ? h("meetingConditions", { conditions: String(added.conditions) }) : "")
  );
}

export function bookingLine({ t, field, added }: HistoryEntry): string {
  const day = when(added?.scheduled_at);
  if (field === "promise")
    return t("agenda.storia.promise", { body: String(added?.body), date: when(added?.promised_at) });
  if (field === "deliver")
    return t(added?.late ? "agenda.storia.deliverLate" : "agenda.storia.deliver", { body: String(added?.body) });
  if (field === "cancel") return t("agenda.storia.cancel", { body: String(added?.body), when: day });
  if (field === "removed") return t("agenda.storia.removed", { body: String(added?.body), when: day });
  return t("agenda.storia.book", { body: String(added?.body), when: day });
}

export function reviewLine({ h, field, added }: HistoryEntry): string {
  const what = `${String(added?.type ?? h("reviewWord"))} ${String(added?.review ?? "")}`.trim();
  if (field === "opened")
    return h("reviewOpened", { what, team: String(added?.team) }) + (added?.rule ? h("withRule") : "");
  if (field === "decided" && added?.by_answers)
    return h("reviewClosedByAnswers", { what, outcome: String(added?.outcome) });
  if (field === "answers_to_team") return h("reviewAnswersToTeam", { what, team: String(added?.team) });
  if (field === "decided") return h("reviewDecided", { what, outcome: String(added?.outcome) });
  if (field === "cancelled") return h("reviewCancelled", { what });
  if (field === "dispute_opened")
    return h("reviewDisputeOpened", { what, outcome: String(added?.outcome), who: String(added?.who) });
  if (field === "dispute_decided")
    return added?.decision === "changed"
      ? h("reviewDisputeChanged", { what, outcome: String(added?.outcome), previous: String(added?.previous) })
      : h("reviewDisputeConfirmed", { what, outcome: String(added?.outcome) });
  if (field === "fields_written")
    return h("reviewFieldsWritten", { what, fields: ((added?.fields as string[] | undefined) ?? []).join(", ") });
  return h("review", { what });
}
