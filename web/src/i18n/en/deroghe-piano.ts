// Wave 4 (C12): exception or remediation plan in the request, and steps, class and renewals on the register cards.
import type { Translation } from "../types";
import type it from "../it/deroghe-piano";

export default {
  "deroghe.piano.intro": {
    one: "The remediation plan commits to fixing {count} vulnerability by the target date, in steps: each step has its own date and Regia warns when one passes without being done. If they belong to different applications, one plan per application is opened. It is decided by whoever the approval policy names: the requester does not approve it.",
    other:
      "The remediation plan commits to fixing {count} vulnerabilities by the target date, in steps: each step has its own date and Regia warns when one passes without being done. If they belong to different applications, one plan per application is opened. It is decided by whoever the approval policy names: the requester does not approve it.",
  },
  "deroghe.piano.tipo": "What you are asking for",
  "deroghe.piano.tipo.eccezione": "Exception",
  "deroghe.piano.tipo.eccezione.aiuto": "The risk is accepted until the expiry date, with no commitment to fix.",
  "deroghe.piano.tipo.piano": "Remediation plan",
  "deroghe.piano.tipo.piano.aiuto": "You commit to fixing by the target date, in steps each with its own date.",
  "deroghe.piano.obiettivo": "Target date",
  "deroghe.piano.tappe": "Plan steps",
  "deroghe.piano.tappa": "Step {n}",
  "deroghe.piano.azione": "What will be done",
  "deroghe.piano.entro": "By",
  "deroghe.piano.aggiungi": "Add a step",
  "deroghe.piano.togli": "Remove",
  "deroghe.piano.serveTappa": "A remediation plan has at least one step, with an action and a date.",
  "deroghe.piano.classe": "Class: {name}",
  "deroghe.piano.rinnovi": "Renewals: {used} of {max}",
  "deroghe.piano.rinnoviSenzaMax": "Renewals: {used}",
  "deroghe.piano.rinnovoDi": "Renews {key}",
  "deroghe.piano.fatta": "Done",
  "deroghe.piano.segnaFatta": "Mark done",
  "deroghe.piano.inRitardo": "late",
  "deroghe.piano.rinnovaDaScadenze": "Renewals and revocations can also be done from Deadlines",
} satisfies Translation<typeof it>;
