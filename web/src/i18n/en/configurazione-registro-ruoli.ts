// Audit log: labels of the role editor actions on the card (internal/api/stakeholders.go).
import type { Translation } from "../types";
import type it from "../it/configurazione-registro-ruoli";

export default {
  "configurazione.audit.action.element.stakeholder.set": "Role assigned on an element",
  "configurazione.audit.action.element.stakeholder.remove": "Role removed from an element",
  "configurazione.audit.action.stakeholder_role.capabilities": "Role capabilities changed",
} satisfies Translation<typeof it>;
