// Traduzione inglese di it/risks-regulations.ts: le note sui testi stanno lì.
import type { Source } from "../types";

export default {
  "risks.norme.conf.titolo": "Evidence notices and validity",
  "risks.norme.conf.notice": "Notice days",
  "risks.norme.conf.noticeHelp": "How many days before it expires an evidence is flagged (0 to 365).",
  "risks.norme.conf.durata": "Default validity (days)",
  "risks.norme.conf.durationHelp": "How long a new evidence is valid when nothing else is set (1 to 1825).",
  "risks.norme.dora": "DORA",
  "risks.norme.critica": "Critical function",
  "risks.norme.criticalShort": "critical",
  "risks.norme.criticalDora": "critical · DORA",
  "risks.norme.onlyCritical": "critical functions only",
  "risks.norme.onlyCriticalNow": "critical functions only (DORA)",
  "risks.norme.titolo": "Which regulations apply to the organization",
  "risks.norme.intro": "This choice decides which labels, schemes and notification forms appear in Regia.",
  "risks.norme.dora.label": "DORA (financial entities, insurers, intermediaries)",
  "risks.norme.dora.aiuto":
    "If on: applications with a critical function carry the «DORA» label, incidents are also classified with the DORA scheme, and the notification asks for the LEI code and the type of financial entity. If off: critical functions stay, without the name of the regulation, and the DORA incident scheme is switched off. Notifications already created do not change.",
  "risks.norme.salva": "Save the choice",
  "risks.norme.salvata": "Choice saved.",
  "risks.norme.soloAdmin": "Only risk administrators can change this choice.",
  "risks.norme.conferma.titolo.assessed": "Mark the risk as assessed?",
  "risks.norme.conferma.titolo.treatment": "Move the risk to treatment?",
  "risks.norme.conferma.nota": "Note (optional)",
  "risks.norme.conferma.ok": "Confirm",
  "risks.norme.conferma.annulla": "Cancel",
  "risks.norme.conferma.aiuto": "The step stays in the risk history, with your note if you write one.",
  "risks.norme.inc.stageResolved": " Now start the postmortem or close the incident.",
  "risks.norme.remedy.postmortem": "Fill in the postmortem",
  "risks.norme.remedy.notifiche": "Open the notifications",
} satisfies Source;
