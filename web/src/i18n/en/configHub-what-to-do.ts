// Traduzione inglese di it/configHub-what-to-do.ts: le note sui testi stanno lì.
import type { Translation } from "../types";
import type it from "../it/configHub-what-to-do";

export default {
  "configHub.whatToDo.title": "What do you want to do?",
  "configHub.whatToDo.intro": "The most common questions. You only see the ones you can do.",
  "configHub.whatToDo.altre": { one: "One more question", other: "{count} more questions" },
  "configHub.whatToDo.less": "Show fewer questions",
  "configHub.whatToDo.q.riprendi": "Resume a request withdrawn or closed by mistake",
  "configHub.whatToDo.q.riprendi.h":
    "Open the request and use the resume transition in the “Path” panel. If it's missing, a process admin can add it from there in one click, or move just that request back to a stage it has been through with “Correct the stage”.",
  "configHub.whatToDo.q.coinvolgi": "Involve a team in a process",
  "configHub.whatToDo.q.obbligatorio": "Make a field required",
  "configHub.whatToDo.q.obbligatorio.h": "Open the field and choose from which stage it's required.",
  "configHub.whatToDo.q.fasiPiano": "Change the phases of a project plan",
  "configHub.whatToDo.q.fasiPiano.h":
    "Plan templates say which phases a project starts with: duplicate one and adapt it.",
  "configHub.whatToDo.q.passaggio": "Change the status transitions of a type",
  "configHub.whatToDo.q.passaggio.h":
    "Pick the process of the type (request, project…): the transitions diagram is at the top of the page.",
  "configHub.whatToDo.q.approva": "Decide who approves",
  "configHub.whatToDo.q.approva.h":
    "In the process, open the transition: choose there whether it needs an approval and from whom.",
  "configHub.whatToDo.q.comitato": "Change the members of a governance board",
  "configHub.whatToDo.q.questionario": "Add a question to a questionnaire",
  "configHub.whatToDo.q.persona": "Add a person or change what they can do",
  "configHub.whatToDo.q.sostituisci": "Cover for someone who is away or leaving",
  "configHub.whatToDo.q.sostituisci.h":
    "Open the person: at the bottom of the page, “When they are away”, choose who decides in their place and until when. For someone leaving the company use “Suspend” with the handover.",
  "configHub.whatToDo.q.sostituisci.k":
    "holiday vacation leave cover covering substitute deputy replace absent absence sick delegate handover leaving",
  "configHub.whatToDo.q.avvisi": "Send an alert or take an action automatically",
  "configHub.whatToDo.q.avvisi.h": "“When… then…” rules live in the process. Automations shows when they ran.",
  "configHub.whatToDo.q.norma": "Decide which applications a regulation applies to",
  "configHub.whatToDo.q.rilascio": "Change what blocks a release",
  "configHub.whatToDo.q.sistema": "Connect an external system",
  "configHub.indice.readOnly": "read-only",
  "configHub.indice.openReadOnly": "Open {name} (read-only)",
  "configHub.indice.e.people.k":
    "users user members invite add person permissions roles groups team access password mfa security substitute substitutes deputy cover absent absence leave vacation holiday sick handover leaving",
  "configHub.indice.e.fields.k": "required mandatory field data form attribute",
  "configHub.indice.e.processes.k":
    "flow workflow status stage transition approval approver who approves check checks reopen resume go back withdrawn",
  "configHub.indice.e.automations.k": "notifications notification alerts email automatic rules",
  "configHub.indice.e.reviews.k":
    "questionnaire questionnaires question questions opinion team security legal architecture privacy reminder",
  "configHub.indice.e.bodies.k": "committee committees board who approves approver approval",
  "configHub.indice.e.scorecard.k": "priority score criteria weights ranking",
  "configHub.indice.e.gate.k": "release deploy block production waiver waivers",
  "configHub.indice.e.vulns.k": "security cve deadlines sla renovate actions ci workflow dependencies fixes",
  "configHub.indice.e.rules.k": "legal regulation laws dora nis2 gdpr compliance scope",
  "configHub.indice.e.webhooks.k": "notifications events external system integration connect",
} satisfies Translation<typeof it>;
