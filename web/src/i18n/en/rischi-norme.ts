// Regulations that apply to the organization, risk transition confirmation and incident texts. Keys «rischi.norme.».
import type { Source } from "../types";

export default {
  "rischi.norme.conf.titolo": "Compliance: evidence",
  "rischi.norme.conf.preavviso": "Notice days",
  "rischi.norme.conf.preavvisoAiuto": "How many days before it expires an evidence is flagged (0 to 365).",
  "rischi.norme.conf.durata": "Default validity (days)",
  "rischi.norme.conf.durataAiuto": "How long a new evidence is valid when nothing else is set (1 to 1825).",
  "rischi.norme.dora": "DORA",
  "rischi.norme.critica": "Critical function",
  "rischi.norme.criticoBreve": "critical",
  "rischi.norme.criticoDora": "critical · DORA",
  "rischi.norme.soloCritiche": "critical functions only",
  "rischi.norme.soloCriticheDora": "critical functions only (DORA)",
  "rischi.norme.titolo": "Which regulations apply to the organization",
  "rischi.norme.intro": "This choice decides which labels, schemes and notification forms appear in Regia.",
  "rischi.norme.dora.label": "DORA (financial entities, insurers, intermediaries)",
  "rischi.norme.dora.aiuto":
    "If on: applications with a critical function carry the «DORA» label, incidents are also classified with the DORA scheme, and the notification asks for the LEI code and the type of financial entity. If off: critical functions stay, without the name of the regulation, and the DORA incident scheme is switched off. Notifications already created do not change.",
  "rischi.norme.salva": "Save the choice",
  "rischi.norme.salvata": "Choice saved.",
  "rischi.norme.soloAdmin": "Only risk administrators can change this choice.",
  "rischi.norme.conferma.titolo.assessed": "Mark the risk as assessed?",
  "rischi.norme.conferma.titolo.treatment": "Move the risk to treatment?",
  "rischi.norme.conferma.nota": "Note (optional)",
  "rischi.norme.conferma.ok": "Confirm",
  "rischi.norme.conferma.annulla": "Cancel",
  "rischi.norme.conferma.aiuto": "The step stays in the risk history, with your note if you write one.",
  "rischi.norme.inc.faseRisolto": " Now start the postmortem or close the incident.",
  "rischi.norme.rimedio.postmortem": "Fill in the postmortem",
  "rischi.norme.rimedio.notifiche": "Open the notifications",
} satisfies Source;
