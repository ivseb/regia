// Traduzione inglese di it/help.ts: le note sui testi stanno lì.
import type { Translation } from "../types";
import type it from "../it/help";

export default {
  "help.hint": "Explanation of the term “{term}”",
  "help.close": "Close the explanation",

  "help.term.richiesta":
    "A request is something someone asks the organisation for: a project, a change, a spend. It follows a process until it is decided.",
  "help.term.fase":
    "A stage is one stretch of the process. A request is always in exactly one stage, and moving to the next one takes a few conditions.",
  "help.term.valutazione":
    "A review (or opinion) is a questionnaire a competent team fills in or examines to say whether the request is fine from its point of view: security, architecture, privacy.",
  "help.term.impatto":
    "An impact is the effect of the request on one application and on the team that runs it. Every team involved gets one.",
  "help.term.epic":
    "An epic is the work a team opens in its own space when it accepts an impact. It gathers the stories that deliver it.",
  "help.term.story":
    "A story is a small, concrete piece of work inside an epic. When all of them are closed, the epic is done.",
  "help.term.approvazione":
    "An approval is a decision by a person or a body (yes, no, with conditions) that is needed to enter a stage.",
  "help.term.regola":
    "A rule makes something happen on its own when the request enters a stage, for example opening a review or assigning a role. It is set up in the process.",
  "help.term.processo":
    "The process is the path a request follows: the stages, the allowed moves, who can make them and the rules that fire.",
  "help.term.versione":
    "Every change to the process creates a new version. Requests already under way stay on the version they started with.",

  "help.term.progetto":
    "The project is the plan of an approved request: stages, dates, people and work packages. The project manager runs it.",
  "help.term.workpackage":
    "A work package is a piece of the project given to a team or a supplier, with dates and an estimate. When a team does it, it becomes an epic in its space.",
  "help.term.spazio": "A space is where a team works: its epics, stories, board and sprints live there.",
  "help.term.ciclo":
    "A test cycle is a round of tests on an application, a version and an environment: who runs which cases and with what result.",
  "help.term.gate":
    "A gate is a check that says whether you can move on: the gate of a project stage or the gate before production.",
  "help.term.change":
    "The change is the authorized change to production, with its number (for example in ServiceNow). It gathers the releases that deliver it.",
  "help.term.rilascio":
    "A release is a version of a service, with the stories and bugs it contains. It may be just published or already installed in an environment: deployments say which.",
  "help.term.certificazione":
    "Certification is the document with the evidence for a change: what was released, the tests, the security checks and the gate.",
  "help.term.baseline":
    "The baseline is the approved plan, frozen on a given date: date and cost shifts are measured from it.",
  "help.term.sal":
    "A progress claim is the supplier's statement of how much work is done: whoever decides on the project accepts or rejects it, and payment follows.",

  "help.more": "How things connect (documentation)",
  "help.name.richiesta": "Request",
  "help.name.fase": "Stage",
  "help.name.valutazione": "Review",
  "help.name.impatto": "Impact",
  "help.name.epic": "Epic",
  "help.name.story": "Story",
  "help.name.approvazione": "Approval",
  "help.name.regola": "Rule",
  "help.name.processo": "Process",
  "help.name.versione": "Version",
  "help.name.progetto": "Project",
  "help.name.workpackage": "Work package",
  "help.name.spazio": "Space",
  "help.name.ciclo": "Test cycle",
  "help.name.gate": "Gate",
  "help.name.change": "Change",
  "help.name.rilascio": "Release",
  "help.name.certificazione": "Certification",
  "help.name.baseline": "Baseline",
  "help.name.sal": "Progress claim",
} satisfies Translation<typeof it>;
