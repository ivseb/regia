// Testi degli incarichi su un'unità (pages/organization/UnitAssignments.tsx, AssignDialog.tsx).
import type { Source } from "../types";

export default {
  "assignments.title": "Incarichi",
  "assignments.help":
    "Chi ha un ruolo su quest'unità lo ha anche sulle sotto-unità, salvo «solo questa unità»: vede e lavora gli elementi di questa parte dell'organizzazione.",
  "assignments.none": "Nessun incarico su quest'unità.",
  "assignments.assign": "Assegna un incarico",
  "assignments.role": "Ruolo",
  "assignments.holderKind": "A chi",
  "assignments.holder.member": "Una persona",
  "assignments.holder.group": "Un gruppo",
  "assignments.holder.unit": "Chi sta in un'unità",
  "assignments.holderIncludeSub": "Anche chi sta nelle sue sotto-unità",
  "assignments.onlyThisUnit": "Solo questa unità, non le sotto-unità",
  "assignments.from": "Dal",
  "assignments.until": "Fino al (compreso)",
  "assignments.reason": "Motivo",
  "assignments.reasonHint": "Resta nel registro e nella scheda dell'incarico.",
  "assignments.save": "Assegna",
  "assignments.revoke": "Revoca",
  "assignments.revokeTitle": "Revoca dell'incarico",
  "assignments.revokeHint": "L'incarico smette di valere subito e resta nella storia.",
  "assignments.revokeConfirm": "Revoca adesso",
  "assignments.onlyHere": "solo questa unità",
  "assignments.since": "dal {date}",
  "assignments.untilDate": "fino al {date}",
  "assignments.ended": "concluso",
  "assignments.origin.manual": "dato da chi amministra",
  "assignments.origin.manager": "dato dal responsabile",
  "assignments.origin.idp": "dall'identità aziendale",
  "assignments.origin.system": "dalla struttura",
  "assignments.visibility.label": "Chi non ha incarichi vede",
  "assignments.visibility.restricted": "Niente",
  "assignments.visibility.summary": "La sintesi pubblicata",
  "assignments.visibility.open": "Tutto, in lettura",
  "assignments.visibility.restrictedHint":
    "Il lavoro dell'unità lo vede solo chi ha un incarico su di essa o su un'unità sopra, e chi vi è coinvolto.",
  "assignments.visibility.summaryHint":
    "Gli altri interni vedono la sintesi pubblicata dei progetti dell'unità, non le story né le richieste riservate.",
  "assignments.visibility.openHint":
    "Tutti gli interni leggono il lavoro dell'unità; per modificarlo serve un incarico.",
  "assignments.memberRole": "Ruolo di chi ne fa parte",
  "assignments.memberRoleNone": "Nessuno",
  "assignments.delegableOnly": "Puoi assegnare i ruoli delegabili, su quest'unità e su quelle sotto, mai a te stesso.",
} satisfies Source;
