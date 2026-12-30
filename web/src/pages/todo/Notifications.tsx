import { fromQuery } from "../../lib/posture";
import { Fragment, createContext, useContext, useState, type ReactNode } from "react";
import { SECTION_ID } from "./TodoParts";
import { Link } from "@tanstack/react-router";
import { useInfiniteQuery, useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { collab, type Notification, type NotificationKind, type NotificationPrefs } from "../../api";
import { todoApi } from "../../api/todoApi";
import { PageHeader, useMe } from "../../shell";
import { ElementTitle, ErrorNote, SectionTitle } from "../../components/ui";
import { useT } from "../../i18n/react";
import { lookup, tr, type Key, type Params } from "../../i18n/core";
import { fmtDate, fmtTime } from "../../i18n/format";
import { moneyExact } from "../../lib/money";
import { ModuleChip, type UiModule } from "../../components/moduleIcon";
import { weekLabel } from "../../api/tempoApi";
import { AccessDescribe, AccessNotifLink } from "../access/notif";
import { dayText } from "../../api/substitutesApi";

// Notifiche in-app (piano, passo 3): elenco per giorno, lettura, preferenze.

export const KIND_LABELS: Record<NotificationKind, { label: Key; hint: Key }> = {
  mention: { label: "work.notifications.kind.mention.label", hint: "work.notifications.kind.mention.hint" },
  comment: { label: "work.notifications.kind.comment.label", hint: "work.notifications.kind.comment.hint" },
  role: { label: "work.notifications.kind.role.label", hint: "work.notifications.kind.role.hint" },
  phase: { label: "work.notifications.kind.phase.label", hint: "work.notifications.kind.phase.hint" },
  approval: { label: "work.notifications.kind.approval.label", hint: "work.notifications.kind.approval.hint" },
  referent: { label: "work.notifications.kind.referent.label", hint: "work.notifications.kind.referent.hint" },
  review: { label: "work.notifications.kind.review.label", hint: "work.notifications.kind.review.hint" },
  sla: { label: "work.notifications.kind.sla.label", hint: "work.notifications.kind.sla.hint" },
  report: { label: "work.notifications.kind.report.label", hint: "work.notifications.kind.report.hint" },
  requirement: {
    label: "work.notifications.kind.requirement.label",
    hint: "work.notifications.kind.requirement.hint",
  },
  // Knowledge (piano, passo 19).
  document: { label: "work.notifications.kind.document.label", hint: "work.notifications.kind.document.hint" },
  vulnerability: {
    label: "work.notifications.kind.vulnerability.label",
    hint: "work.notifications.kind.vulnerability.hint",
  },
  // Budget: l'etichetta si legge al momento dell'uso, così segue la lingua.
  budget: { label: "budget.notif.label", hint: "budget.notif.hint" },
  risk: { label: "work.notifications.kind.risk.label", hint: "work.notifications.kind.risk.hint" },
  timesheet: { label: "work.notifications.kind.timesheet.label", hint: "work.notifications.kind.timesheet.hint" },
  project: { label: "work.notifications.kind.project.label", hint: "work.notifications.kind.project.hint" },
  ai: { label: "ai.notif.label", hint: "ai.notif.hint" },
  // Automazioni: notifiche delle regole dei processi (docs/development/automations.md).
  automation: { label: "settings.regole.notif.label", hint: "settings.regole.notif.hint" },
  // Revisione degli accessi (docs/development/access-review.md).
  program: { label: "programs.title", hint: "programs.notice" },
  access: { label: "access.notif.label", hint: "access.notif.hint" },
  // Sostituti per assenza (docs/development/substitutes.md).
  delegation: { label: "substitutes.notif.label", hint: "substitutes.notif.hint" },
  // Sedute degli organi spostate o annullate (notify/meetings.go).
  meeting: { label: "notifications.meeting.notif.label", hint: "notifications.meeting.notif.hint" },
  // Modifiche alla configurazione da approvare (docs/development/four-eyes.md).
  config_change: { label: "settings.quattroOcchi.notif.label", hint: "settings.quattroOcchi.notif.hint" },
  // Avvisi dell'organizzazione (docs/org-notices.md): in app sono obbligatori.
  org: { label: "settings.avvisi.notif.label", hint: "settings.avvisi.notif.hint" },
  // Azioni d'ufficio di chi amministra (engine/by_admin.go).
  by_admin: { label: "byAdmin.notif.label", hint: "byAdmin.notif.hint" },
  // Correzioni di dati bloccati (engine/fields/fields_corrections.go).
  correction: { label: "correction.notif.label", hint: "correction.notif.hint" },
  external_service: { label: "externals.notif.label", hint: "externals.notif.hint" },
};

const str = (v: unknown) => (typeof v === "string" ? v : "");

/** Chi ha solo il portale (membri «requester», shell.tsx): niente menu interni, frasi da richiedente. */
/** Che cosa è successo a una seduta (notify/meetings.go): ogni evento ha la sua frase. */
const MEETING_EVENTS = [
  "scheduled",
  "series_scheduled",
  "moved",
  "relocated",
  "cancelled",
  "series_moved",
  "series_cancelled",
];

function usePortalOnly(): boolean {
  return useMe().data?.active_tenant?.member_type === "requester";
}

/** Tipi di avviso utili a chi ha solo il portale: il resto riguarda il lavoro interno. */
const PORTAL_KINDS: string[] = ["mention", "comment", "phase", "report", "org"];

/**
 * Il cambio di fase visto dal richiedente: tornata da lui (prima fase), approvata (uscita in avanti da
 * una fase di approvazione), conclusa, ferma (annullata o respinta), altrimenti andata avanti.
 */
type PortalPhase = "back" | "approved" | "closed" | "stopped" | "moved";
function portalPhase(p: Record<string, unknown>): PortalPhase {
  if (p.to_first === true) return "back";
  if (p.approved === true) return "approved";
  if (p.to_category === "done") return "closed";
  if (p.to_category === "cancelled") return "stopped";
  return "moved";
}
const portalPhaseKey = (p: Record<string, unknown>): Key => `notifications.messages.${portalPhase(p)}` as Key;
const PORTAL_GROUP: Record<PortalPhase, Key> = {
  back: "notifications.messages.groupBack",
  approved: "notifications.messages.groupApproved",
  closed: "notifications.messages.groupClosed",
  stopped: "notifications.messages.groupStopped",
  moved: "notifications.messages.groupMoved",
};

/** Nome e spiegazione di un tipo di avviso; i tipi senza voce in KIND_LABELS (audit) dal catalogo. */
function kindText(kind: string, part: "label" | "hint"): string {
  const k = KIND_LABELS[kind as NotificationKind];
  if (k) return tr(k[part]);
  return lookup(`notifications.messages.kind.${kind}.${part}`) ?? (part === "label" ? kind : "");
}
const moneyText = (cents: unknown) => moneyExact(Number(cents) || 0);

const TONE: Record<string, string> = {
  b: "font-semibold",
  d: "font-semibold text-danger",
  f: "font-semibold text-flag",
};

/**
 * Frase del catalogo con pezzi di JSX (`slots`) e con tre segni di enfasi: <b>…</b> grassetto,
 * <d>…</d> grassetto rosso, <f>…</f> grassetto arancio. Come <Trans>, ma con questi segni.
 */
function Rich({ k, params, slots }: { k: Key; params?: Params; slots?: Record<string, ReactNode> }) {
  const t = useT();
  const keep: Params = { ...params };
  for (const name of Object.keys(slots ?? {})) keep[name] = `{${name}}`;
  const fill = (text: string) =>
    text.split(/(\{\w+\})/g).map((p, i) => {
      const m = /^\{(\w+)\}$/.exec(p);
      return m && slots && m[1] in slots ? (
        <Fragment key={i}>{slots[m[1]]}</Fragment>
      ) : (
        <Fragment key={i}>{p}</Fragment>
      );
    });
  return (
    <>
      {t(k, keep)
        .split(/(<[bdf]>.*?<\/[bdf]>)/g)
        .map((part, i) => {
          const m = /^<([bdf])>(.*)<\/\1>$/.exec(part);
          return m ? (
            <span key={i} className={TONE[m[1]]}>
              {fill(m[2])}
            </span>
          ) : (
            <Fragment key={i}>{fill(part)}</Fragment>
          );
        })}
    </>
  );
}

/** Testo della notifica (lo stesso delle email, notify.Describe). */
export function Describe({ n }: { n: Notification }) {
  const t = useT();
  const portal = usePortalOnly();
  const key = n.element_key ? (
    <span className="font-mono text-[12.5px] font-medium text-accent">{n.element_key}</span>
  ) : n.kind === "approval" && n.payload.title ? (
    <span className="font-semibold">{str(n.payload.title)}</span>
  ) : (
    t("work.notifications.anItem")
  ); // un trasferimento tra due aree
  const actor = <span className="font-semibold">{n.actor_name}</span>;
  const by = <span className="text-muted"> · {n.actor_name}</span>;
  const p = n.payload;
  const quote = p.quote ? (
    <span className="text-muted">{t("work.notifications.quote", { quote: str(p.quote) })}</span>
  ) : null;
  const when = p.due ? t("work.notifications.byDate", { due: str(p.due) }) : "";
  const R = (k: string, params?: Params, slots?: Record<string, ReactNode>) => (
    <Rich k={`work.notifications.${k}` as Key} params={params} slots={{ actor, key, by, quote, ...slots }} />
  );
  const ev = str(p.event);
  switch (n.kind) {
    case "mention":
      return R(p.inline ? "mention.inline" : "mention.plain");
    case "comment":
      switch (ev) {
        case "inline_comment":
        case "inline_reply":
        case "inline_resolved":
        case "inline_reopened":
          return R(`comment.${ev}`);
      }
      return R("comment.plain");
    case "role":
      return R(p.group ? "role.group" : "role.user", { role: str(p.role_name).toLowerCase() });
    case "phase":
      // Per chi usa solo il portale: cosa vuol dire per la sua richiesta, non il nome tecnico della fase.
      if (portal && !p.withdrawn) return <Rich k={portalPhaseKey(p)} params={{ to: str(p.to) }} slots={{ key }} />;
      if (p.withdrawn) return R("phase.withdrawn", { from: str(p.from), to: str(p.to), comment: str(p.comment) });
      if (p.comment) return R("phase.comment", { from: str(p.from), to: str(p.to), comment: str(p.comment) });
      return R("phase", { from: str(p.from), to: str(p.to) });
    case "approval":
      if (ev === "withdrawn" || ev === "reminder" || ev === "overdue" || ev === "escalation")
        return R(`approval.${ev}`, {
          stage: str(p.stage),
          reason: str(p.reason),
          due: str(p.due),
          waiting: str(p.waiting),
        });
      // Deciso d'ufficio da chi amministra al posto di chi legge: non aspetta più la sua decisione.
      if (ev === "by_admin_approved" || ev === "by_admin_rejected" || ev === "by_admin_deferred")
        return (
          <Rich
            k={`separation.notif.${ev}`}
            params={{ stage: str(p.stage), reason: str(p.reason) }}
            slots={{ actor, key }}
          />
        );
      if (ev === "ratified" || ev === "not_ratified")
        return <Rich k={`waivers.notif.${ev}`} params={{ body: str(p.body), stage: str(p.stage) }} slots={{ key }} />;
      // L'avviso di firma dice di che cosa si tratta (chiave e titolo), non in che «fase» sta.
      if (n.title) return <Rich k="portal.notif.firma" params={{ title: n.title }} slots={{ key }} />;
      if (!n.element_key && p.title)
        return <Rich k="portal.notif.firma" params={{ title: str(p.title) }} slots={{ key: str(p.stage) }} />;
      return R(ev === "nobody" ? "approval.nobody" : "approval", { stage: str(p.stage) });
    case "referent":
      if (ev === "estimate_nudge") return <Rich k="notifications.messages.estimateNudge" slots={{ actor, key }} />;
      if (ev === "doc_nudge")
        return (
          <Rich
            k="notifications.messages.docNudge"
            params={{ document: str(p.document), project: str(p.project) }}
            slots={{ actor }}
          />
        );
      // «Non mi serve più»: il richiedente chiede di chiudere, chi la segue risponde.
      if (ev === "follow_nudge")
        return p.quote ? (
          <Rich k="portal.notif.nudge" params={{ quote: str(p.quote) }} slots={{ actor, key }} />
        ) : (
          <Rich k="portal.notif.nudgeNoNote" slots={{ actor, key }} />
        );
      if (ev === "close_requested")
        return (
          <Rich k="requesterWithdrawal.notif.closeRequested" params={{ quote: str(p.quote) }} slots={{ actor, key }} />
        );
      if (ev === "close_closed") return <Rich k="requesterWithdrawal.notif.closeClosed" slots={{ actor, key }} />;
      if (ev === "close_declined")
        return (
          <Rich k="requesterWithdrawal.notif.closeDeclined" params={{ quote: str(p.quote) }} slots={{ actor, key }} />
        );
      if (ev === "question_asked")
        return <Rich k="requestPage.notif.asked" params={{ quote: str(p.quote) }} slots={{ actor, key }} />;
      if (ev === "question_answered")
        return <Rich k="requestPage.notif.answered" params={{ quote: str(p.quote) }} slots={{ actor, key }} />;
      if (ev === "estimate_proposed" || ev === "estimate_declined")
        return <Rich k={`requestPage.notif.${ev}`} params={{ quote: str(p.quote) }} slots={{ actor, key }} />;
      if (ev === "estimate_accepted") return <Rich k="requestPage.notif.estimate_accepted" slots={{ actor, key }} />;
      if (ev === "clarify_asked")
        return <Rich k="portal.chiarimento.notif.asked" params={{ quote: str(p.quote) }} slots={{ actor, key }} />;
      if (ev === "clarify_answered")
        return <Rich k="portal.chiarimento.notif.answered" params={{ quote: str(p.quote) }} slots={{ actor, key }} />;
      if (ev === "return_answered")
        return (
          <Rich k="portal.chiarimento.notif.returnAnswered" params={{ quote: str(p.quote) }} slots={{ actor, key }} />
        );
      if (ev === "request_corrected") return <Rich k="portal.chiarimento.notif.corrected" slots={{ actor, key }} />;
      return R("referent");
    case "review":
      switch (ev) {
        case "opened":
        case "submitted":
        case "clarification":
          return R(`review.${ev}`, { team: str(p.team) });
        case "section":
          return R("review.section", { section: str(p.section) });
        case "unassigned":
          return R("review.unassigned", { team: str(p.team) });
        case "decided":
          return R("review.decided", { outcome: str(p.outcome) });
        case "dispute":
          return R("review.dispute", { outcome: str(p.outcome) });
        case "dispute_confirmed":
          return R("review.dispute_confirmed", { outcome: str(p.outcome) });
        case "dispute_changed":
          return R("review.dispute_changed", { outcome: str(p.outcome) });
      }
      return R("review.plain");
    case "sla":
      switch (ev) {
        case "reminder":
          return R("sla.reminder", { due: str(p.due), team: str(p.team) });
        case "overdue":
          return R("sla.overdue", { due: str(p.due) });
        case "escalation":
          return R("sla.escalation", { count: Number(p.late_days) || 0, team: str(p.team) });
      }
      return R("sla.plain");
    case "report":
      switch (ev) {
        case "due":
        case "overdue":
          return R(`report.${ev}`, { due: str(p.due) });
        case "submitted": {
          const rag = str(p.overall);
          const overall =
            rag === "green" || rag === "amber" || rag === "red" ? t(`work.notifications.rag.${rag}` as Key) : "";
          return R("report.submitted", { overall });
        }
        case "update_requested":
          return <Rich k="projects.statusReports.notify" slots={{ actor, key, quote }} />;
      }
      return R("report.plain");
    case "requirement":
      switch (ev) {
        case "assigned":
        case "exception_revoked":
          return R(`requirement.${ev}`, { requirement: str(p.requirement) });
        case "to_verify":
          return R("requirement.to_verify", { application: str(p.application) });
        case "verified":
        case "rejected":
          return R(`requirement.${ev}`, { impact: str(p.impact) });
        case "exception_approved":
        case "exception_rejected":
        case "exception_expired":
          return R(`requirement.${ev}`, { requirement: str(p.requirement) });
        case "exception_expiring":
          return R("requirement.exception_expiring", { date: str(p.expires_on) });
      }
      return R("requirement.plain");
    case "document":
      switch (ev) {
        case "review_due":
        case "review_overdue":
        case "reading_overdue":
          return R(`document.${ev}`, { due: str(p.due), version: String(p.version) });
        case "reading_requested":
        case "reading_reminder":
        case "reading_reopened":
          return R(`document.${ev}`, { version: String(p.version), when });
        case "reading_overdue_summary":
          return R("document.reading_overdue_summary", { count: Number(p.missing) || 0 });
      }
      return R("document.plain");
    case "risk":
      switch (ev) {
        case "risk_accepted":
          return R("risk.risk_accepted", { until: str(p.until) });
        case "risk_rejected":
        case "risk_acceptance_expired":
          return R(`risk.${ev}`);
        case "risk_review_due":
        case "risk_treatment_due":
          return R(`risk.${ev}`, { due: str(p.due) });
        case "contract_expiring":
          return R("risk.contract_expiring", {
            contract: str(p.contract),
            provider: str(p.provider),
            date: str(p.end_date),
          });
        case "incident_classified":
          return R("risk.incident_classified", { outcome: str(p.outcome), scheme: str(p.scheme) });
        case "notification_due":
        case "notification_overdue":
          return R(`risk.${ev}`, { stage: str(p.stage), scheme: str(p.scheme), due: str(p.due) });
        case "privacy_breach_possible":
          return R("risk.privacy_breach_possible", { due: str(p.due) });
        case "privacy_breach_to_assess":
          return <Rich k="privacy.page.notifToAssess" slots={{ actor, key, by, quote }} />;
      }
      return R("risk.plain");
    case "timesheet": {
      const week = str(p.week) ? weekLabel(str(p.week)) : "";
      switch (ev) {
        case "submitted":
          return R("timesheet.submitted", { member: str(p.member), week, count: Number(p.count) || 1 });
        case "approved":
        case "reopened":
          return R(`timesheet.${ev}`, { week });
        case "rejected":
          return R("timesheet.rejected", { week, comment: str(p.comment) });
        case "correction":
          return R("timesheet.correction", { member: str(p.member), week, comment: str(p.comment) });
        case "correction_declined":
          return R("timesheet.correction_declined", { week, comment: str(p.comment) });
      }
      return R("timesheet.plain", { week });
    }
    case "project":
      switch (ev) {
        case "conflict":
          return R("project.conflict", {
            project: str(p.project),
            other: str(p.other),
            application: str(p.application),
            until: p.until ? fmtDate(str(p.until)) : "",
          });
        case "claim_submitted":
          return R("project.claim_submitted", { number: String(p.number ?? ""), work_package: str(p.work_package) });
        case "deliverable_delivered":
          return R("project.deliverable_delivered");
        case "dependency_late":
          return R("project.dependency_late", {
            milestone: str(p.milestone),
            other: str(p.other),
            project: str(p.project),
            need: p.need ? fmtDate(str(p.need)) : "",
            date: p.date ? fmtDate(str(p.date)) : "",
          });
        // Campagna di demand: apertura, invito e sollecito di una scadenza.
        case "campaign_open":
          return <Rich k="campaign.notif.open" params={{ campaign: str(p.campaign) }} />;
        case "campaign_invite":
          return <Rich k="campaign.notif.invite" params={{ campaign: str(p.campaign) }} />;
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
      return R("project.plain");
    case "program":
      if (p.condition === "late") return tr("programs.late");
      if (p.condition === "today") return tr("programs.today");
      if (p.condition === "soon") return tr("programs.soon");
      return tr("programs.notice");
    case "access":
      return <AccessDescribe p={p} />;
    case "by_admin": {
      const params = { who: str(p.in_place_of), reason: str(p.reason) };
      const e = ev.startsWith("field_locked_") ? "field_locked" : ev;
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
    case "correction":
      return (
        <Rich
          k="correction.notif.line"
          params={{ fields: str(p.fields), reason: str(p.reason) }}
          slots={{ actor, key }}
        />
      );
    case "config_change": {
      const params = { by: str(p.by), title: str(p.title), note: str(p.note) };
      const k = ["proposed", "approved", "rejected", "superseded", "withdrawn"].includes(ev) ? ev : "plain";
      return <Rich k={`settings.quattroOcchi.notif.${k}` as Key} params={params} />;
    }
    case "external_service": {
      const k = ev === "asked" || ev === "settled" ? ev : "plain";
      return <Rich k={`externals.notif.${k}`} params={{ by: str(p.by), name: str(p.name) }} />;
    }
    case "delegation": {
      const params = { member: str(p.member), actor: str(p.actor), from: dayText(str(p.from)), to: dayText(str(p.to)) };
      return (
        <Rich
          k={
            ev === "named_by"
              ? "substitutes.notif.named_by"
              : ev === "revoked"
                ? "substitutes.notif.revoked"
                : "substitutes.notif.named"
          }
          params={params}
        />
      );
    }
    case "meeting": {
      const params = {
        title: str(p.title),
        body: str(p.body),
        date: dayText(str(p.date)),
        time: str(p.time),
        before_date: dayText(str(p.before_date)),
        before_time: str(p.before_time),
        reason: str(p.reason),
        count: Number(p.count) || 0,
      };
      // Proposta al comitato e punto aggiunto.
      if (ev === "proposal")
        return (
          <Rich k="committee.notif.proposal" params={{ body: str(p.body), ask: str(p.ask) }} slots={{ actor, key }} />
        );
      if (ev === "proposal_added") return <Rich k="committee.notif.proposalAdded" params={params} slots={{ key }} />;
      if (ev === "proposal_withdrawn")
        return <Rich k="committee.notif.proposalWithdrawn" params={{ body: str(p.body) }} slots={{ actor, key }} />;
      if (ev === "proposal_declined")
        return <Rich k="committee.notif.proposalDeclined" params={params} slots={{ key }} />;
      if (ev === "agenda_added")
        return <Rich k="committee.notif.agendaAdded" params={{ ...params, item: str(p.item) }} slots={{ actor }} />;
      const k = MEETING_EVENTS.includes(ev) ? ev : "plain";
      return <Rich k={`notifications.meeting.notif.${k}` as Key} params={params} slots={{ actor }} />;
    }
    case "org": {
      const known = ["phase_enter", "created", "approval_opened"].includes(ev);
      return (
        <Rich
          k={(known ? `settings.avvisi.notif.${ev}` : "settings.avvisi.notif.plain") as Key}
          params={{
            stage: str(p.stage),
            process: str(p.process),
            message_suffix: str(p.message) ? `: ${str(p.message)}` : "",
          }}
          slots={{ key }}
        />
      );
    }
    case "automation":
      return str(p.message) ? (
        <>
          {key} {str(p.message)}
        </>
      ) : (
        <>
          {key} {t("settings.regole.notif.vuota", { rule: str(p.rule) })}
        </>
      );
    case "ai":
      if (ev === "budget_warning")
        return <Rich k="ai.notif.budget_warning" params={{ percent: Number(p.percent) || 0, month: str(p.month) }} />;
      if (ev === "wiki_failed") return <>{t("ai.notif.wiki_failed")}</>;
      return <>{t("ai.notif.plain")}</>;
    case "budget":
      // «Chiedi il budget alla finanza» (internal/api/todo_budget.go).
      if (ev === "budget_requested") return <Rich k="budget.notif.requested" slots={{ actor, key }} />;
      if (ev === "area_assigned")
        return (
          <>
            {tr("budgetAreas.notif.assigned", {
              area: str(p.node),
              period: str(p.period),
              amount: moneyText(p.amount_cents),
            })}
          </>
        );
      if (ev === "budget_reduced")
        return (
          <>
            {key}{" "}
            {tr("budget.notif.reduced", {
              approved: moneyText(p.approved_cents),
              presented: moneyText(p.presented_cents),
            })}
          </>
        );
      if (ev === "transfer_done")
        return (
          <>
            <span className="font-semibold text-flag">{tr("budget.notif.transferDoneLabel")}</span>{" "}
            {tr("budget.notif.transferDone", { amount: moneyText(p.amount_cents), from: str(p.from), to: str(p.to) })}
          </>
        );
      if (ev === "budget_overrun")
        return (
          <>
            <span className="font-semibold text-danger">{tr("budget.notif.overrunLabel")}</span>{" "}
            {tr("budget.notif.overrun", {
              key: str(p.key),
              exposure: moneyText(p.exposure_cents),
              approved: moneyText(p.approved_cents),
            })}
          </>
        );
      return (
        <>
          <span className="font-semibold text-flag">{tr("budget.notif.closing")}</span>{" "}
          {tr("budget.notif.text", {
            amount: moneyText(p.residual_cents),
            node: str(p.node),
            period: str(p.period),
            count: Number(p.days) || 0,
          })}
        </>
      );
    case "vulnerability": {
      const count = Number(p.count) || 0;
      const many = t("work.notifications.vuln.count", { count });
      switch (ev) {
        case "vuln_due_soon":
          return R("vuln.vuln_due_soon", { many, due: str(p.due) });
        case "vuln_overdue":
          return R("vuln.vuln_overdue", { many, step: str(p.step), days: Number(p.days) || 0 });
        case "vuln_exception_approved":
        case "vuln_exception_expiring":
          return R(`vuln.${ev}`, { exception: str(p.exception), until: str(p.until) });
        case "security_ask":
          return <Rich k="posture.notif.ask" slots={{ actor, key }} />;
        case "security_answer":
          return <Rich k="posture.notif.answer" slots={{ actor, key }} />;
        case "action_checked":
        case "action_back":
          return <Rich k={ev === "action_back" ? "actions.notif.back" : "actions.notif.checked"} slots={{ key }} />;
        case "action_time":
          return <Rich k="actions.notif.time" params={{ until: str(p.until) }} slots={{ actor, key }} />;
        case "action_granted":
        case "action_refused":
          return (
            <Rich
              k={ev === "action_granted" ? "actions.notif.granted" : "actions.notif.refused"}
              params={{ until: str(p.until) }}
              slots={{ key }}
            />
          );
        case "action_closed":
          return <Rich k="actions.notif.closed" slots={{ actor, key }} />;
        case "closure_waiting":
          return <Rich k="posture.notif.closure" slots={{ actor, key }} />;
        case "closure_decided":
          return (
            <Rich k={p.accepted ? "posture.notif.closureYes" : "posture.notif.closureNo"} slots={{ actor, key }} />
          );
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
              k={ev === "pipeline_key_soon" ? "posture.notif.keySoon" : "posture.notif.keyEnded"}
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
          return R(`vuln.${ev}`, { exception: str(p.exception) });
      }
      return R("vuln.plain");
    }
  }
  return <>{n.kind}</>;
}

/** Un avviso che nomina un'applicazione ne apre la scheda; la sicurezza apre la sua pagina quando deve decidere lì. */
const opensReach = ({ payload: p }: Notification) =>
  p.event === "apps_opened" || (p.event === "app_opened" && !!p.security && !!p.waiting);
const opensSecrets = ({ payload: p }: Notification) =>
  p.event === "apps_secrets" || (p.event === "app_secrets" && !!p.security);
/** La riga di «Sicurezza in sintesi» che un avviso apre. */
function postureLine({ payload: p }: Notification): "unapproved" | "exploited" | "expiring" | undefined {
  if (p.event === "releases_unapproved" || (p.event === "release_unapproved" && p.security)) return "unapproved";
  // Un rischio accettato non è fra i problemi da correggere: si apre dove si può decidere di nuovo.
  if (p.event === "app_exploited" && p.security && p.accepted) return "expiring";
  if (p.event === "apps_exploited" || (p.event === "app_exploited" && p.security)) return "exploited";
  return undefined;
}
const APP_TABS: Record<string, "production" | "gate"> = {
  app_opened: "production",
  release_unapproved: "gate",
};

/** Gli avvisi che si aprono nella pagina dei collegamenti. */
/** Una richiesta della sicurezza: chi l'ha fatta la segue in «Azioni», chi ne risponde fra le sue applicazioni. */
function opensActions({ kind, payload: p }: Notification): "/devsecops/actions" | "/my-applications" | undefined {
  const event = str(p.event);
  if (kind !== "vulnerability" || !(event.startsWith("action_") || event === "security_answer")) return undefined;
  return p.security || event === "action_time" || event === "security_answer"
    ? "/devsecops/actions"
    : "/my-applications";
}
const LINK_EVENTS = ["connection_stopped", "connections_stopped", "pipeline_key_soon", "pipeline_key_ended"];

function dayLabel(iso: string): string {
  const d = new Date(iso);
  const today = new Date();
  const start = (x: Date) => new Date(x.getFullYear(), x.getMonth(), x.getDate()).getTime();
  const diff = Math.round((start(today) - start(d)) / 86_400_000);
  if (diff === 0) return tr("work.notifications.today");
  if (diff === 1) return tr("work.notifications.yesterday");
  return fmtDate(d, {
    weekday: "long",
    day: "numeric",
    month: "long",
    year: d.getFullYear() === today.getFullYear() ? undefined : "numeric",
  });
}

/** Contatore delle notifiche non lette (campanella del guscio). */
export function useUnread(enabled: boolean) {
  return useQuery({ queryKey: ["notifications", "count"], queryFn: collab.unread, enabled, refetchInterval: 120_000 });
}

/** Modulo di provenienza di una notifica, ricavato dal tipo di avviso (nessuno per commenti e menzioni). */
function moduleOfKind(kind: NotificationKind): UiModule | undefined {
  switch (kind) {
    case "phase":
    case "approval":
    case "referent":
    case "org":
    case "meeting":
      return "demand";
    case "review":
      return "arch";
    case "requirement":
    case "risk":
    case "sla":
      return "grc";
    case "document":
      return "knowledge";
    case "vulnerability":
      return "devsecops";
    case "budget":
    case "report":
      return "budget";
    case "timesheet":
    case "project":
      return "work";
    case "ai":
      return "platform";
    default:
      return undefined;
  }
}

/**
 * Gli avvisi che corrispondono a un'azione ancora aperta in «Da fare» (stessa decisione, stessa settimana di timesheet
 * da approvare, stessa modifica da approvare, stessa menzione non letta): dicono la sezione dove si trova.
 */
const InTodo = createContext<(n: Notification) => string | null>(() => null);

function useInTodo(enabled: boolean): (n: Notification) => string | null {
  const todo = useQuery({ queryKey: ["todo"], queryFn: todoApi.todo, enabled, staleTime: 30_000 });
  const d = todo.data;
  return (n) => {
    if (!d) return null;
    if (n.kind === "approval" && n.element_key && d.decisions.some((x) => x.element_key === n.element_key))
      return SECTION_ID.decisions;
    if (
      n.kind === "approval" &&
      !n.element_key &&
      !n.read_at &&
      d.decisions.some((x) => !x.element_key && x.title === n.payload.title)
    )
      return SECTION_ID.decisions;
    if (
      n.kind === "timesheet" &&
      n.payload.event === "submitted" &&
      d.time.some(
        (w) => w.kind === "approve" && w.week === str(n.payload.week) && w.member_id === str(n.payload.member_id),
      )
    )
      return SECTION_ID.time;
    if (n.kind === "config_change" && d.config_proposals.some((p) => p.id === str(n.payload.proposal_id)))
      return SECTION_ID.config;
    if (n.kind === "mention" && !n.read_at && d.mentions.some((m) => m.id === n.id)) return SECTION_ID.mentions;
    return null;
  };
}

function Row({ n, onOpen }: { n: Notification; onOpen: (n: Notification) => void }) {
  const t = useT();
  const unread = !n.read_at;
  const excerpt = str(n.payload.excerpt);
  const mod = moduleOfKind(n.kind);
  const body = (
    <>
      <span className={`mt-1.5 size-2 shrink-0 ${unread ? "bg-accent" : ""}`} aria-hidden="true" />
      {/* Il testo per i lettori di schermo si aggiunge al nome del link, non lo sostituisce
          (prima si sentiva solo l'etichetta, senza il testo della notifica). */}
      {unread && <span className="sr-only">{t("work.notifications.unreadSr")}</span>}
      {mod && <ModuleChip module={mod} size="sm" className="mt-0.5 shrink-0" />}
      <span className="flex min-w-0 flex-1 flex-col gap-0.5">
        <span className={unread ? "" : "text-muted"}>
          <Describe n={n} />
        </span>
        {n.title && (
          <span className="min-w-0 text-[12.5px] break-words text-muted">
            <ElementTitle type={n.type} title={n.title} />
          </span>
        )}
        {excerpt && <span className="min-w-0 text-[12.5px] break-words text-muted">«{excerpt}»</span>}
      </span>
      <time dateTime={n.created_at} className="shrink-0 font-mono text-[11.5px] text-muted tabular">
        {fmtTime(n.created_at)}
      </time>
    </>
  );
  const cls = `flex items-start gap-3 px-4 py-2.5 md:px-7 no-underline text-fg hover:bg-sel/60`;
  const where = useContext(InTodo)(n);
  return (
    <li className="border-b border-hair">
      {n.kind === "ai" && n.payload.event === "wiki_failed" ? (
        <Link to="/profile/wiki" className={cls} onClick={() => onOpen(n)}>
          {body}
        </Link>
      ) : n.kind === "ai" ? (
        <Link to="/settings/ai/usage" className={cls} onClick={() => onOpen(n)}>
          {body}
        </Link>
      ) : n.kind === "program" ? (
        <Link to="/portal/programs" className={cls} onClick={() => onOpen(n)}>
          {body}
        </Link>
      ) : n.kind === "access" ? (
        <AccessNotifLink payload={n.payload} className={cls} onClick={() => onOpen(n)}>
          {body}
        </AccessNotifLink>
      ) : n.kind === "config_change" ? (
        <Link
          to="/settings/proposals/$id"
          params={{ id: str(n.payload.proposal_id) }}
          className={cls}
          onClick={() => onOpen(n)}
        >
          {body}
        </Link>
      ) : n.kind === "external_service" && str(n.payload.service_id) ? (
        <Link
          to="/external-services/$id"
          params={{ id: str(n.payload.service_id) }}
          className={cls}
          onClick={() => onOpen(n)}
        >
          {body}
        </Link>
      ) : n.kind === "delegation" ? (
        <Link to="/profile" hash="sostituti" className={cls} onClick={() => onOpen(n)}>
          {body}
        </Link>
      ) : n.kind === "meeting" && str(n.payload.body_id) ? (
        <Link to="/governance" className={cls} onClick={() => onOpen(n)}>
          {body}
        </Link>
      ) : n.kind === "meeting" && str(n.payload.meeting_id) ? (
        <Link
          to="/governance/meetings/$id"
          params={{ id: str(n.payload.meeting_id) }}
          className={cls}
          onClick={() => onOpen(n)}
        >
          {body}
        </Link>
      ) : n.kind === "project" && str(n.payload.event).startsWith("campaign_") ? (
        // L'invito alla campagna porta dove si apre la richiesta; il sollecito, alle richieste.
        <Link
          to={str(n.payload.event) === "campaign_reminder" ? "/portal" : "/portal/new"}
          className={cls}
          onClick={() => onOpen(n)}
        >
          {body}
        </Link>
      ) : n.kind === "timesheet" ? (
        <Link
          to="/time"
          search={{
            week: str(n.payload.week) || undefined,
            person:
              n.payload.event === "submitted" || n.payload.event === "correction"
                ? str(n.payload.member_id) || undefined
                : undefined,
          }}
          className={cls}
          onClick={() => onOpen(n)}
        >
          {body}
        </Link>
      ) : n.kind === "vulnerability" &&
        (n.payload.event === "security_ask" ||
          (["app_exploited", "app_secrets"].includes(str(n.payload.event)) && !n.payload.security)) ? (
        <Link to="/my-applications" className={cls} onClick={() => onOpen(n)}>
          {body}
        </Link>
      ) : opensActions(n) ? (
        <Link to={opensActions(n) ?? "/my-applications"} className={cls} onClick={() => onOpen(n)}>
          {body}
        </Link>
      ) : n.kind === "vulnerability" && LINK_EVENTS.includes(str(n.payload.event)) ? (
        <Link
          to="/settings/links"
          search={str(n.payload.event).startsWith("pipeline_key") ? { mine: true } : { state: "stopped" }}
          className={cls}
          onClick={() => onOpen(n)}
        >
          {body}
        </Link>
      ) : opensReach(n) ? (
        <Link
          to="/devsecops/reach"
          search={n.payload.waiting ? { view: "missing" } : { all: true }}
          className={cls}
          onClick={() => onOpen(n)}
        >
          {body}
        </Link>
      ) : opensSecrets(n) ? (
        <Link
          to="/devsecops/vulnerabilities"
          search={{ view: "list", category: "secret" }}
          className={cls}
          onClick={() => onOpen(n)}
        >
          {body}
        </Link>
      ) : postureLine(n) ? (
        <Link
          to="/devsecops/posture"
          search={{ all: true, open: postureLine(n) }}
          className={cls}
          onClick={() => onOpen(n)}
        >
          {body}
        </Link>
      ) : n.kind === "vulnerability" && ["protection_soon", "protection_ended"].includes(str(n.payload.event)) ? (
        <Link to="/devsecops/reach" search={{ view: "protections" }} className={cls} onClick={() => onOpen(n)}>
          {body}
        </Link>
      ) : n.kind === "vulnerability" && ["security_report", "closure_waiting"].includes(str(n.payload.event)) ? (
        <Link
          to="/devsecops/posture"
          search={
            str(n.payload.event) === "security_report"
              ? { ...fromQuery(str(n.payload.query)), report: true }
              : { all: true, open: str(n.payload.event) === "closure_waiting" ? "closures" : undefined }
          }
          className={cls}
          onClick={() => onOpen(n)}
        >
          {body}
        </Link>
      ) : n.element_key && n.type === "review" ? (
        <Link to="/assessments/$key" params={{ key: n.element_key }} className={cls} onClick={() => onOpen(n)}>
          {body}
        </Link>
      ) : n.element_key && n.type === "page" ? (
        // Le pagine si aprono nei documenti (/e/KEY ci rimanda comunque); chi entra solo dal portale
        // ci arriva da autore: il portale porta /documents/KEY al suo documento da scrivere.
        <Link to="/documents/$key" params={{ key: n.element_key }} className={cls} onClick={() => onOpen(n)}>
          {body}
        </Link>
      ) : !n.element_key && (n.kind === "approval" || n.kind === "budget") ? (
        // Un trasferimento tra due aree, o il budget di un'area: si vedono tra le aree.
        <Link to="/budget" className={cls} onClick={() => onOpen(n)}>
          {body}
        </Link>
      ) : n.element_key && n.kind === "approval" ? (
        <Link
          to="/e/$key"
          params={{ key: n.element_key }}
          search={{ tab: "approvals" }}
          className={cls}
          onClick={() => onOpen(n)}
        >
          {body}
        </Link>
      ) : n.element_key && n.kind === "report" ? (
        <Link
          to="/e/$key"
          params={{ key: n.element_key }}
          search={{ tab: "status" }}
          className={cls}
          onClick={() => onOpen(n)}
        >
          {body}
        </Link>
      ) : n.element_key && APP_TABS[str(n.payload.event)] ? (
        <Link
          to="/e/$key"
          params={{ key: n.element_key }}
          search={{ tab: APP_TABS[str(n.payload.event)] }}
          className={cls}
          onClick={() => onOpen(n)}
        >
          {body}
        </Link>
      ) : n.element_key ? (
        <Link
          to="/e/$key"
          params={{ key: n.element_key }}
          hash={n.kind === "mention" || n.kind === "comment" ? "commenti" : "dettaglio"}
          className={cls}
          onClick={() => onOpen(n)}
        >
          {body}
        </Link>
      ) : (
        <button className={`${cls} w-full text-left`} onClick={() => onOpen(n)}>
          {body}
        </button>
      )}
      {where && (
        <p className="m-0 px-4 pb-2 text-[12.5px] md:pl-[3.25rem] md:pr-7">
          <Link
            to="/todo"
            hash={where}
            className="touch-44 inline-flex items-center font-semibold text-accent underline md:min-h-0"
          >
            {t("notifications.activity.inDaFare")}
          </Link>
        </p>
      )}
    </li>
  );
}

/** Avvisi dello stesso giorno sullo stesso elemento: una riga di riepilogo con Silenzia, i dettagli ripiegati. */
type Group = {
  id: string;
  elementId: string | null;
  key: string;
  title: string;
  type: string;
  items: Notification[];
  /** Avanzamenti della stessa ora verso la stessa fase su richieste diverse: una riga sola («15 richieste sono passate in …»). */
  bundle?: { to: string };
};

/**
 * Nel portale gli avanzamenti di tante richieste alla stessa ora (la stessa fase, lo stesso passaggio) sono una riga sola.
 * Gli altri avvisi si raggruppano per richiesta, tranne quelli di firma: restano sempre in chiaro, uno per riga.
 */
function groupByElement(items: Notification[], portal = false): Group[] {
  const out: Group[] = [];
  const bundles = new Map<string, Group>();
  const perHour = new Map<string, Set<string>>();
  const moveKey = (n: Notification) => `${str(n.payload.to)}|${n.created_at.slice(0, 13)}`;
  // Solo gli avanzamenti semplici: «è tornata da te», le approvazioni e le chiusure restano ognuna per conto suo.
  const isMove = (n: Notification) =>
    portal && n.kind === "phase" && !n.payload.withdrawn && !!n.element_key && portalPhase(n.payload) === "moved";
  if (portal) {
    for (const n of items) {
      if (!isMove(n)) continue;
      const k = moveKey(n);
      if (!perHour.has(k)) perHour.set(k, new Set());
      perHour.get(k)!.add(n.element_key);
    }
  }
  const byKey = new Map<string, Group>();
  for (const n of items) {
    if (isMove(n) && (perHour.get(moveKey(n))?.size ?? 0) > 1) {
      const k = moveKey(n);
      let b = bundles.get(k);
      if (!b) {
        b = {
          id: `bundle-${k}`,
          elementId: null,
          key: "",
          title: "",
          type: "",
          items: [],
          bundle: { to: str(n.payload.to) },
        };
        bundles.set(k, b);
        out.push(b);
      }
      b.items.push(n);
      continue;
    }
    if (n.kind === "approval") {
      // La firma richiesta non finisce in un gruppo: si vede e si apre da sola.
      out.push({ id: `_${n.id}`, elementId: n.element_id, key: "", title: n.title, type: n.type, items: [n] });
      continue;
    }
    const k = n.element_key || `_${n.id}`;
    let g = byKey.get(k);
    if (!g) {
      g = { id: k, elementId: n.element_id, key: n.element_key, title: n.title, type: n.type, items: [] };
      byKey.set(k, g);
      out.push(g);
    }
    g.items.push(n);
  }
  return out;
}

/**
 * «3 passaggi, ultimo: Accettato» per le fasi; altrimenti il numero di avvisi. Nel portale l'ultimo
 * passaggio a parole del richiedente: «È tornata da te», «Approvata», «Respinta».
 */
function groupSummary(g: Group, t: ReturnType<typeof useT>, portal: boolean): string {
  if (g.bundle) return t("portal.notif.movedMany", { count: g.items.length, to: g.bundle.to });
  const phases = g.items.filter((n) => n.kind === "phase");
  if (phases.length > 1 && phases.length === g.items.length) {
    if (portal) return t(PORTAL_GROUP[portalPhase(phases[0].payload)], { to: str(phases[0].payload.to) });
    return t("todo.act.phases", { count: phases.length, last: str(phases[0].payload.to) });
  }
  return t("todo.act.group", { count: g.items.length });
}

function GroupRow({
  g,
  silenced,
  onOpen,
  onSilence,
}: {
  g: Group;
  silenced: boolean;
  onOpen: (n: Notification) => void;
  onSilence: (g: Group, on: boolean) => void;
}) {
  const t = useT();
  const [open, setOpen] = useState(false);
  const portal = usePortalOnly();
  if (g.items.length === 1 && !g.key) return <Row n={g.items[0]} onOpen={onOpen} />;
  if (g.bundle) {
    const unreadAny = g.items.some((n) => !n.read_at);
    return (
      <li className="border-b border-hair" data-testid="notifiche-raggruppo">
        <div className="flex flex-wrap items-center gap-x-3 gap-y-1 px-4 py-2.5 md:px-7">
          <span className={`size-2 shrink-0 ${unreadAny ? "bg-accent" : ""}`} aria-hidden="true" />
          <span className={`min-w-0 flex-[1_1_200px] break-words font-medium ${unreadAny ? "" : "text-muted"}`}>
            {groupSummary(g, t, portal)}
          </span>
          <button className="btn py-1 text-[12.5px]" aria-expanded={open} onClick={() => setOpen(!open)}>
            {open ? t("todo.act.hide") : t("todo.act.show")}
          </button>
        </div>
        {open && (
          <ol className="m-0 list-none p-0">
            {g.items.map((n) => (
              <Row key={n.id} n={n} onOpen={onOpen} />
            ))}
          </ol>
        )}
      </li>
    );
  }
  const single = g.items.length === 1;
  const unread = g.items.some((n) => !n.read_at);
  // Silenzia vale per l'elemento: tace solo gli avvisi informativi (commenti, ruoli, fasi), mai ciò che chiede un'azione.
  const canSilence = !!g.key && !!g.elementId;
  return (
    <li className="border-b border-hair">
      {!single && (
        <div className="flex flex-wrap items-center gap-x-3 gap-y-1 px-4 py-2.5 md:px-7">
          <span className={`size-2 shrink-0 ${unread ? "bg-accent" : ""}`} aria-hidden="true" />
          <Link
            to={g.type === "page" ? "/documents/$key" : "/e/$key"}
            params={{ key: g.key }}
            className="shrink-0 font-mono text-[12.5px] font-medium text-accent no-underline hover:underline"
          >
            {g.key}
          </Link>
          <span className="min-w-0 flex-[1_1_200px] break-words font-medium">
            <ElementTitle type={g.type} title={g.title} />
          </span>
          <span className="min-w-0 flex-[1_1_160px] text-[12.5px] text-muted">
            {groupSummary(g, t, portal)}
            {/* Il titolo del gruppo dice l'ultimo fatto, non solo quanti avvisi sono. */}
            {!g.items.every((n) => n.kind === "phase") && (
              <>
                {" · "}
                {t("portal.notif.last")} <Describe n={g.items[0]} />
              </>
            )}
          </span>
          <span className="flex shrink-0 gap-2">
            <button className="btn py-1 text-[12.5px]" aria-expanded={open} onClick={() => setOpen(!open)}>
              {open ? t("todo.act.hide") : t("todo.act.show")}
            </button>
            {canSilence && (
              <button
                className="btn btn-quiet py-1 text-[12.5px]"
                aria-label={
                  silenced ? t("todo.act.unsilenceSpacing", { key: g.key }) : t("todo.act.silenceAria", { key: g.key })
                }
                onClick={() => onSilence(g, !silenced)}
              >
                {silenced ? t("todo.act.unsilence") : t("todo.act.silence")}
              </button>
            )}
          </span>
        </div>
      )}
      {(single || open) && (
        <ol className="m-0 list-none p-0">
          {g.items.map((n) => (
            <Row key={n.id} n={n} onOpen={onOpen} />
          ))}
        </ol>
      )}
      {single && canSilence && (
        <div className="flex flex-wrap items-center gap-2 px-4 pb-2 md:px-7">
          <button
            className="btn btn-quiet py-1 text-[12.5px]"
            aria-label={
              silenced ? t("todo.act.unsilenceSpacing", { key: g.key }) : t("todo.act.silenceAria", { key: g.key })
            }
            onClick={() => onSilence(g, !silenced)}
          >
            {silenced ? t("todo.act.unsilence") : t("todo.act.silence")}
          </button>
          {silenced && <span className="text-[12px] text-muted">{t("todo.act.silencedHint")}</span>}
        </div>
      )}
      {!single && silenced && (
        <p className="m-0 px-4 pb-2 text-[12px] text-muted md:px-7">{t("todo.act.silencedHint")}</p>
      )}
    </li>
  );
}

export function Notifications() {
  const t = useT();
  const qc = useQueryClient();
  const [unreadOnly, setUnreadOnly] = useState(false);
  const portal = usePortalOnly();
  const list = useInfiniteQuery({
    queryKey: ["notifications", "list", unreadOnly],
    queryFn: ({ pageParam }) => collab.notifications(unreadOnly, pageParam),
    initialPageParam: undefined as string | undefined,
    getNextPageParam: (last) => last.next,
  });
  const count = useUnread(true);
  const refresh = () => qc.invalidateQueries({ queryKey: ["notifications"] });
  const read = useMutation({ mutationFn: (id: string) => collab.markRead(id), onSuccess: refresh });
  const readAll = useMutation({ mutationFn: collab.markAllRead, onSuccess: refresh });
  const silenced = useQuery({ queryKey: ["notifications", "silenced"], queryFn: todoApi.silenced });
  const silence = useMutation({
    mutationFn: ({ g, on }: { g: Group; on: boolean }) => todoApi.silence(g.key, on),
    onSuccess: () => {
      refresh();
      qc.invalidateQueries({ queryKey: ["todo"] });
    },
  });
  const inTodo = useInTodo(!portal);
  const items = list.data?.pages.flatMap((p) => p.items) ?? [];
  const silencedIds = new Set(silenced.data?.items ?? []);

  const groups: { day: string; groups: Group[] }[] = [];
  const perDay: { day: string; items: Notification[] }[] = [];
  for (const n of items) {
    const day = dayLabel(n.created_at);
    if (perDay.at(-1)?.day !== day) perDay.push({ day, items: [] });
    perDay.at(-1)!.items.push(n);
  }
  for (const d of perDay) groups.push({ day: d.day, groups: groupByElement(d.items, portal) });

  return (
    <InTodo.Provider value={inTodo}>
      <PageHeader
        aiuto={portal ? t("notifications.messages.portalIntro") : t("notifications.activity.intro")}
        path={portal ? t("shell.portal.name") : t("todo.act.path")}
        title={portal ? t("notifications.messages.portalTitle") : t("todo.nav.activity")}
        actions={
          <>
            {/* Chi ha solo il portale non ha «Da fare»: torna alle sue richieste. */}
            {portal ? (
              <Link to="/portal" className="btn no-underline">
                {t("notifications.messages.portalBack")}
              </Link>
            ) : (
              <Link to="/todo" className="btn no-underline">
                {t("todo.act.todo")}
              </Link>
            )}
            <button
              className="btn"
              disabled={readAll.isPending || !count.data?.unread}
              onClick={() => readAll.mutate()}
            >
              {t("work.notifications.markAll")}
            </button>
          </>
        }
      />
      <div
        role="tablist"
        aria-label={t("work.notifications.filter")}
        className="flex gap-6 border-b border-hair px-4 pt-1 md:px-7"
      >
        {[false, true].map((u) => (
          <button
            key={String(u)}
            role="tab"
            aria-selected={unreadOnly === u}
            className={`pb-2.5 ${unreadOnly === u ? "border-b-2 border-fg font-semibold" : "text-muted hover:text-fg"}`}
            onClick={() => setUnreadOnly(u)}
          >
            {u ? t("work.notifications.tabUnread") : t("work.notifications.tabAll")}
            {u && !!count.data?.unread && (
              <span className="ml-1.5 font-mono text-[11.5px] tabular">
                {count.data.unread >= 100 ? "99+" : count.data.unread}
              </span>
            )}
          </button>
        ))}
      </div>
      <ErrorNote error={list.error ?? readAll.error ?? silence.error} />
      {groups.map((g) => (
        <section key={g.day} aria-label={g.day}>
          <h2 className="label m-0 border-b-2 border-rule px-4 pt-5 pb-1.5 first-letter:uppercase md:px-7">{g.day}</h2>
          <ol className="m-0 list-none p-0">
            {g.groups.map((x) => (
              <GroupRow
                key={x.id}
                g={x}
                silenced={!!x.elementId && silencedIds.has(x.elementId)}
                onOpen={(n) => !n.read_at && read.mutate(n.id)}
                onSilence={(grp, on) => silence.mutate({ g: grp, on })}
              />
            ))}
          </ol>
        </section>
      ))}
      {list.data && items.length === 0 && (
        <p className="px-4 py-8 text-muted md:px-7">
          {unreadOnly ? t("work.notifications.emptyUnread") : t("work.notifications.empty")}
        </p>
      )}
      {list.hasNextPage && (
        <div className="px-4 md:px-7">
          <button className="btn my-4" onClick={() => list.fetchNextPage()} disabled={list.isFetchingNextPage}>
            {list.isFetchingNextPage ? t("work.notifications.loading") : t("work.notifications.more")}
          </button>
        </div>
      )}
      <Preferences />
    </InTodo.Provider>
  );
}

function Preferences() {
  const t = useT();
  const qc = useQueryClient();
  const portal = usePortalOnly();
  const prefs = useQuery({ queryKey: ["notification-prefs"], queryFn: collab.prefs });
  const save = useMutation({
    mutationFn: (kinds: NotificationPrefs["kinds"]) => collab.setPrefs(kinds),
    onSuccess: (p) => qc.setQueryData(["notification-prefs"], p),
  });
  if (!prefs.data) return null;
  const data = save.isPending && save.variables ? { ...prefs.data, kinds: save.variables } : prefs.data;
  const toggle = (kind: NotificationKind, field: "in_app" | "email") =>
    save.mutate(data.kinds.map((k) => (k.kind === kind ? { ...k, [field]: !k[field] } : k)));
  return (
    <section
      className="mt-6 flex max-w-3xl flex-col gap-2 px-4 pb-10 md:px-7"
      aria-label={t("work.notifications.prefsAria")}
    >
      <SectionTitle>{t("work.notifications.prefs")}</SectionTitle>
      <p className="m-0 text-[12.5px] text-muted">
        {t("work.notifications.prefsIntro")}
        {!data.email_available && t("work.notifications.noEmail")}
      </p>
      <table className="w-full border-collapse">
        <thead>
          <tr className="label h-8 text-left">
            <th scope="col" className="border-b border-rule pr-3">
              {t("work.notifications.colEvent")}
            </th>
            <th scope="col" className="w-16 border-b border-rule text-center">
              {t("work.notifications.colInApp")}
            </th>
            <th scope="col" className="w-16 border-b border-rule text-center">
              {t("work.notifications.colEmail")}
            </th>
          </tr>
        </thead>
        <tbody>
          {data.kinds
            .filter((k) => !portal || PORTAL_KINDS.includes(k.kind))
            .map((k) => (
              <tr key={k.kind} className="border-b border-hair">
                <td className="py-2 pr-3">
                  <span className="block font-medium">{kindText(k.kind, "label")}</span>
                  <span className="block text-[12px] text-muted">{kindText(k.kind, "hint")}</span>
                  {k.mandatory && (
                    <span className="block text-[12px] text-muted" data-testid="preferenze-obbligatorio">
                      {t("settings.avvisi.notif.mandatory")}
                    </span>
                  )}
                </td>
                <td className="text-center">
                  {k.mandatory ? (
                    <span className="text-[12px] font-semibold text-muted">{t("settings.avvisi.notif.always")}</span>
                  ) : (
                    <label className="inline-flex items-center justify-center max-md:size-11">
                      <input
                        type="checkbox"
                        className="size-4 max-md:size-5 accent-[var(--accent)]"
                        aria-label={t("work.notifications.ariaInApp", { label: kindText(k.kind, "label") })}
                        checked={k.in_app}
                        onChange={() => toggle(k.kind, "in_app")}
                      />
                    </label>
                  )}
                </td>
                <td className="text-center">
                  <label className="inline-flex items-center justify-center max-md:size-11">
                    <input
                      type="checkbox"
                      className="size-4 max-md:size-5 accent-[var(--accent)]"
                      aria-label={t("work.notifications.ariaEmail", { label: kindText(k.kind, "label") })}
                      checked={k.email && data.email_available}
                      disabled={!data.email_available}
                      onChange={() => toggle(k.kind, "email")}
                    />
                  </label>
                </td>
              </tr>
            ))}
        </tbody>
      </table>
      <ErrorNote error={save.error} />
    </section>
  );
}
