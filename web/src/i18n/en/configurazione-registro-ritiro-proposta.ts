// Audit log: "I no longer need it" (C16) and "Propose to the committee" (C33).
import type { Translation } from "../types";
import type it from "../it/configurazione-registro-ritiro-proposta";

export default {
  "configurazione.audit.action.demand.close_ask": "Closing of the request asked by the requester",
  "configurazione.audit.action.demand.nudge": "Nudge to the request followers, sent by the requester",
  "configurazione.audit.action.demand.close_answer": "Closing request decided",
  "configurazione.audit.action.governance.proposal.create": "Request proposed to a body",
  "configurazione.audit.action.governance.proposal.add": "Proposal put on the agenda",
  "configurazione.audit.action.governance.proposal.decline": "Proposal to the body not accepted",
  "configurazione.audit.action.governance.proposal.withdraw": "Proposal to the body withdrawn",
} satisfies Translation<typeof it>;
