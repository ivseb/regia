// Traduzione inglese di it/waivers-plan.ts: le note sui testi stanno lì.
import type { Translation } from "../types";
import type it from "../it/waivers-plan";

export default {
  "waivers.piano.intro": {
    one: "The remediation plan commits to fixing {count} vulnerability by the target date, in steps: each step has its own date and Regia warns when one passes without being done. If they belong to different applications, one plan per application is opened. It is decided by whoever the approval policy names: the requester does not approve it.",
    other:
      "The remediation plan commits to fixing {count} vulnerabilities by the target date, in steps: each step has its own date and Regia warns when one passes without being done. If they belong to different applications, one plan per application is opened. It is decided by whoever the approval policy names: the requester does not approve it.",
  },
  "waivers.piano.tipo": "What you are asking for",
  "waivers.piano.tipo.eccezione": "Exception",
  "waivers.piano.tipo.eccezione.aiuto": "The risk is accepted until the expiry date, with no commitment to fix.",
  "waivers.piano.tipo.piano": "Remediation plan",
  "waivers.piano.tipo.piano.aiuto": "You commit to fixing by the target date, in steps each with its own date.",
  "waivers.piano.obiettivo": "Target date",
  "waivers.piano.tappe": "Plan steps",
  "waivers.piano.tappa": "Step {n}",
  "waivers.piano.azione": "What will be done",
  "waivers.piano.entro": "By",
  "waivers.piano.aggiungi": "Add a step",
  "waivers.piano.togli": "Remove",
  "waivers.piano.serveTappa": "A remediation plan has at least one step, with an action and a date.",
  "waivers.piano.classe": "Class: {name}",
  "waivers.piano.rinnovi": "Renewals: {used} of {max}",
  "waivers.piano.rinnoviSenzaMax": "Renewals: {used}",
  "waivers.piano.rinnovoDi": "Renews {key}",
  "waivers.piano.fatta": "Done",
  "waivers.piano.segnaFatta": "Mark done",
  "waivers.piano.inRitardo": "late",
  "waivers.piano.rinnovaDaScadenze": "Renewals and revocations can also be done from Deadlines",
} satisfies Translation<typeof it>;
