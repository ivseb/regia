import type { Key } from "../../i18n/core";
import type { NotificationKind } from "../../api";
import type { ModuleKey } from "../../modules";

/** Ancora della sezione nel profilo. */
export const NOTIFICATIONS_ID = "notifications";

export type KindLabel = { label: Key; hint: Key };
export const KIND_LABELS: Record<NotificationKind, KindLabel> = {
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

/** Tipi di avviso utili a chi ha solo il portale: il resto riguarda il lavoro interno. */
const PORTAL_KINDS: string[] = ["mention", "comment", "phase", "report", "org"];

export const KIND_GROUPS = ["waiting", "work", "info"] as const;
export type KindGroup = (typeof KIND_GROUPS)[number];

/**
 * Che cosa vuole l'avviso da chi lo riceve. Un tipo che porta sia richieste sia esiti sta fra quelli che
 * aspettano una risposta: spegnendolo si perderebbero anche le richieste.
 */
const GROUP_OF: Record<NotificationKind | "audit", KindGroup> = {
  approval: "waiting",
  mention: "waiting",
  review: "waiting",
  sla: "waiting",
  referent: "waiting",
  requirement: "waiting",
  document: "waiting",
  report: "waiting",
  project: "waiting",
  timesheet: "waiting",
  risk: "waiting",
  vulnerability: "waiting",
  external_service: "waiting",
  access: "waiting",
  config_change: "waiting",
  audit: "waiting",
  role: "work",
  program: "work",
  meeting: "work",
  budget: "work",
  delegation: "work",
  correction: "work",
  by_admin: "work",
  comment: "info",
  phase: "info",
  org: "info",
  automation: "info",
  ai: "info",
};

/** Un tipo che il server aggiunge prima dell'interfaccia resta visibile, fra quelli del proprio lavoro. */
export const groupOf = (kind: string): KindGroup => GROUP_OF[kind as NotificationKind] ?? "work";

/** I tipi che esistono solo con il loro modulo: a modulo spento non arrivano e non si mostrano. */
const MODULE_OF: Partial<Record<NotificationKind | "audit", ModuleKey>> = {
  timesheet: "timesheet",
  vulnerability: "devsecops",
  document: "knowledge",
  risk: "grc",
  audit: "grc",
  project: "projects",
  program: "projects",
};

type Channel = "in_app" | "email";
type Pref = { kind: string; in_app: boolean; email: boolean; mandatory?: boolean };

/** I tipi da mostrare, divisi per gruppo; i gruppi senza tipi non ci sono. */
export function groupedKinds<P extends Pref>(kinds: P[], on: (module: ModuleKey) => boolean, portal: boolean) {
  const shown = kinds.filter((k) => {
    const module = MODULE_OF[k.kind as NotificationKind];
    return (!module || on(module)) && (!portal || PORTAL_KINDS.includes(k.kind));
  });
  return KIND_GROUPS.map((group) => ({ group, kinds: shown.filter((k) => groupOf(k.kind) === group) })).filter(
    (g) => g.kinds.length > 0,
  );
}

const editable = (k: Pref, channel: Channel) => channel === "email" || !k.mandatory;

/** Lo stato della casella di un gruppo; «none» anche quando non c'è niente da scegliere. */
export function groupState(kinds: Pref[], channel: Channel): "all" | "some" | "none" {
  const choices = kinds.filter((k) => editable(k, channel));
  const active = choices.filter((k) => k[channel]).length;
  return active === 0 ? "none" : active === choices.length ? "all" : "some";
}

/** Tutte le scelte, con quelle dei tipi indicati portate a `value`: il server le vuole insieme. */
export function withChannel<P extends Pref>(all: P[], targets: Pref[], channel: Channel, value: boolean): P[] {
  const names = new Set(targets.filter((k) => editable(k, channel)).map((k) => k.kind));
  return all.map((k) => (names.has(k.kind) ? { ...k, [channel]: value } : k));
}
