import type { Translation } from "../types";
import type it from "../it/configurazione-registro-processi";

export default {
  "configurazione.audit.action.process.create": "Process created",
  "configurazione.audit.action.process.update": "Process changed",
  "configurazione.audit.action.process.draft.save": "Process draft saved",
  "configurazione.audit.action.process.draft.discard": "Process draft discarded",
  "configurazione.audit.action.process.publish": "Process published",
  "configurazione.audit.action.process.transition": "Process version moved to another state",
  "configurazione.audit.action.process.activate": "Process version came into force",
  "configurazione.audit.action.process.vigore": "Process validity period changed",
  "configurazione.audit.action.process.import": "Process imported",
  "configurazione.audit.action.process.migrate": "Requests migrated to the new process version",
  "configurazione.audit.action.process.resume.enable": "Resuming requests turned on or off",
  "configurazione.audit.action.process.guide.add": "Process guide added",
  "configurazione.audit.action.process.guide.update": "Process guide changed",
  "configurazione.audit.action.process.guide.remove": "Process guide removed",
  "configurazione.audit.action.coinvolgi.apply": "Team brought into a process",
  "configurazione.audit.action.avvio.process.restore": "Starter process restored",
  "configurazione.audit.action.avvio.model.apply": "Starter model applied",
  "configurazione.audit.action.avvio.step.review": "Starter step confirmed",
  "configurazione.audit.action.avvio.catalog.verify": "Starter catalogue checked",
  "configurazione.audit.action.automation.settings": "Automation settings changed",
  "configurazione.audit.action.automation.run": "Automation run",
} satisfies Translation<typeof it>;
