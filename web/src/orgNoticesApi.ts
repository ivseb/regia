// Client degli avvisi dell'organizzazione (internal/api/org_notices.go, docs/sviluppo/avvisi-organizzazione.md):
// regole «quando una richiesta entra in una fase, avvisa un gruppo», per processo.
import { call } from "./api";

export type OrgEvent = "phase_enter" | "created" | "approval_opened";
export const ORG_EVENTS: OrgEvent[] = ["phase_enter", "created", "approval_opened"];

export type OrgRecipientKind = "group" | "member" | "role" | "body";
export const ORG_RECIPIENT_KINDS: OrgRecipientKind[] = ["group", "member", "role", "body"];

/** Un destinatario: `id` per gruppo, persona e organo, `key` per il ruolo. `name` arriva solo dal server. */
export type OrgRecipient = { kind: OrgRecipientKind; id?: string; key?: string; name?: string };

export type OrgRule = {
  id: string;
  /** Chiave e nome del processo. */
  process: string;
  process_name: string;
  event: OrgEvent;
  stage: string;
  when: string;
  recipients: OrgRecipient[];
  email: boolean;
  message: string;
  enabled: boolean;
  can_edit: boolean;
  created_by_name: string | null;
  created_at: string;
  updated_at: string;
};

export type OrgProcessOption = { key: string; name: string; type: string; phases: string[]; can_edit: boolean };
export type OrgChoice = { key: string; name: string };

export type OrgRuleList = {
  items: OrgRule[];
  processes: OrgProcessOption[];
  roles: OrgChoice[];
  bodies: OrgChoice[];
  /** Il server ha un SMTP configurato. */
  email_available: boolean;
};

export type OrgRuleInput = {
  process: string;
  event: OrgEvent;
  stage: string;
  when: string;
  recipients: OrgRecipient[];
  email: boolean;
  message: string;
  enabled: boolean;
};

const base = "/org-notification-rules";

export const noticesApi = {
  list: (process?: string) =>
    call<OrgRuleList>("GET", process ? `${base}?process=${encodeURIComponent(process)}` : base),
  create: (r: OrgRuleInput) => call<OrgRule>("POST", base, r),
  update: (id: string, r: OrgRuleInput) => call<OrgRule>("PUT", `${base}/${id}`, r),
  remove: (id: string) => call<void>("DELETE", `${base}/${id}`),
};

/** La regola com'è oggi, come si scrive in un modulo. */
export function inputOf(r: OrgRule): OrgRuleInput {
  return {
    process: r.process,
    event: r.event,
    stage: r.stage,
    when: r.when,
    recipients: r.recipients.map((c) => ({ kind: c.kind, ...(c.kind === "role" ? { key: c.key } : { id: c.id }) })),
    email: r.email,
    message: r.message,
    enabled: r.enabled,
  };
}

/** Il modulo vuoto di una regola nuova. */
export const emptyInput = (process: string): OrgRuleInput => ({
  process,
  event: "phase_enter",
  stage: "",
  when: "",
  recipients: [],
  email: false,
  message: "",
  enabled: true,
});

/** Una regola si può salvare: fase quando serve e almeno un destinatario completo. */
export function inputReady(r: OrgRuleInput): boolean {
  if (!r.process) return false;
  if (r.event === "phase_enter" && r.stage === "") return false;
  return r.recipients.length > 0 && r.recipients.every((c) => (c.kind === "role" ? !!c.key : !!c.id));
}
