// Traduzione inglese di it/casa-what-to-do.ts: le note sui testi stanno lì.
import type { Translation } from "../types";
import type it from "../it/casa-what-to-do";

export default {
  "casa.cosaFare.title": "What do you want to do?",
  "casa.cosaFare.intro": "The most common questions. You only see the ones you can do.",
  "casa.cosaFare.altre": { one: "One more question", other: "{count} more questions" },
  "casa.cosaFare.meno": "Show fewer questions",
  "casa.cosaFare.q.riprendi": "Resume a request withdrawn or closed by mistake",
  "casa.cosaFare.q.riprendi.h":
    "Open the request and use the resume transition in the “Path” panel. If it's missing, a process admin can add it from there in one click, or move just that request back to a stage it has been through with “Correct the stage”.",
  "casa.cosaFare.q.coinvolgi": "Involve a team in a process",
  "casa.cosaFare.q.obbligatorio": "Make a field required",
  "casa.cosaFare.q.obbligatorio.h": "Open the field and choose from which stage it's required.",
  "casa.cosaFare.q.fasiPiano": "Change the phases of a project plan",
  "casa.cosaFare.q.fasiPiano.h": "Plan templates say which phases a project starts with: duplicate one and adapt it.",
  "casa.cosaFare.q.passaggio": "Change the status transitions of a type",
  "casa.cosaFare.q.passaggio.h":
    "Pick the process of the type (request, project…): the transitions diagram is at the top of the page.",
  "casa.cosaFare.q.approva": "Decide who approves",
  "casa.cosaFare.q.approva.h":
    "In the process, open the transition: choose there whether it needs an approval and from whom.",
  "casa.cosaFare.q.comitato": "Change the members of a governance board",
  "casa.cosaFare.q.questionario": "Add a question to a questionnaire",
  "casa.cosaFare.q.persona": "Add a person or change what they can do",
  "casa.cosaFare.q.sostituisci": "Cover for someone who is away or leaving",
  "casa.cosaFare.q.sostituisci.h":
    "Open the person: at the bottom of the page, “When they are away”, choose who decides in their place and until when. For someone leaving the company use “Suspend” with the handover.",
  "casa.cosaFare.q.sostituisci.k":
    "holiday vacation leave cover covering substitute deputy replace absent absence sick delegate handover leaving",
  "casa.cosaFare.q.avvisi": "Send an alert or take an action automatically",
  "casa.cosaFare.q.avvisi.h": "“When… then…” rules live in the process. Automations shows when they ran.",
  "casa.cosaFare.q.norma": "Decide which applications a regulation applies to",
  "casa.cosaFare.q.rilascio": "Change what blocks a release",
  "casa.cosaFare.q.sistema": "Connect an external system",
  "casa.indice.readOnly": "read-only",
  "casa.indice.openReadOnly": "Open {name} (read-only)",
  "casa.indice.e.people.k":
    "users user members invite add person permissions roles groups team access password mfa security substitute substitutes deputy cover absent absence leave vacation holiday sick handover leaving",
  "casa.indice.e.fields.k": "required mandatory field data form attribute",
  "casa.indice.e.processes.k":
    "flow workflow status stage transition approval approver who approves check checks reopen resume go back withdrawn",
  "casa.indice.e.automations.k": "notifications notification alerts email automatic rules",
  "casa.indice.e.reviews.k":
    "questionnaire questionnaires question questions opinion team security legal architecture privacy reminder",
  "casa.indice.e.bodies.k": "committee committees board who approves approver approval",
  "casa.indice.e.scorecard.k": "priority score criteria weights ranking",
  "casa.indice.e.gate.k": "release deploy block production waiver waivers",
  "casa.indice.e.vulns.k": "security cve deadlines sla renovate actions ci workflow dependencies fixes",
  "casa.indice.e.rules.k": "legal regulation laws dora nis2 gdpr compliance scope",
  "casa.indice.e.webhooks.k": "notifications events external system integration connect",
} satisfies Translation<typeof it>;
