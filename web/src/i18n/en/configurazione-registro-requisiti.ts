import type { Translation } from "../types";
import type it from "../it/configurazione-registro-requisiti";

export default {
  "configurazione.audit.action.requirement.create": "Requirement created",
  "configurazione.audit.action.requirement.update": "Requirement changed",
  "configurazione.audit.action.requirement.baseline": "Requirement baseline set",
  "configurazione.audit.action.requirement.ready": "Requirement marked ready",
  "configurazione.audit.action.requirement.verify": "Requirement verified",
  "configurazione.audit.action.requirement_catalog.draft": "Requirements catalogue draft saved",
  "configurazione.audit.action.requirement_catalog.discard": "Requirements catalogue draft discarded",
  "configurazione.audit.action.requirement_catalog.publish": "Requirements catalogue published",
  "configurazione.audit.action.requirement_config.import": "Requirements configuration imported",
  "configurazione.audit.action.requirement_settings.update": "Requirements settings changed",
  "configurazione.audit.action.exception.create": "Exception requested",
  "configurazione.audit.action.exception.update": "Exception changed",
  "configurazione.audit.action.exception_policy.update": "Exception policy changed",
} satisfies Translation<typeof it>;
