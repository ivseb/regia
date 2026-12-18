import type { Translation } from "../types";
import type it from "../it/visita";

export default {
  "visita.start": "How Regia works",
  "visita.startHint": "A {count}-step tour: the story of a request, from idea to production.",
  "visita.startButton": "Start the guided tour",
  "visita.keywords": "guided tour help how it works introduction",
  "visita.docs": "How things connect",
  "visita.newTab": "(documentation, opens in a new tab)",

  "visita.title": "The story of a request",
  "visita.counter": "Step {n} of {total}",
  "visita.next": "Next",
  "visita.back": "Back",
  "visita.finish": "Finish",
  "visita.exit": "Exit",
  "visita.who": "Who uses it:",
  "visita.loading": "Looking for an example request…",
  "visita.example": "We follow a real request: {key} “{title}”.",
  "visita.noExample": "There is no request to show in this organization yet: this step explains it in words.",
  "visita.noData": "This request hasn't got this far yet: this step explains it in words.",

  "visita.step.richiesta.title": "It all starts with a request",
  "visita.step.richiesta.body":
    "A request is something someone asks the organization for: a project, a change, a spend. At the top you see its path: today's stage, who is involved and what happens next.",
  "visita.step.richiesta.who":
    "whoever asks, from the portal or from here, and the demand manager, who follows it until the decision.",

  "visita.step.valutazioni.title": "Reviews",
  "visita.step.valutazioni.body":
    "Before the decision, the competent teams give an opinion. Each one fills in a questionnaire and says whether the request is fine from its point of view.",
  "visita.step.valutazioni.who": "the security, architecture and privacy teams.",
  "visita.step.valutazioni.dove":
    "Reviews can sit on the request, as here, or on the project and on each application it touches: it depends on the chosen template. With “Lean demand, reviews in the project” the request only carries a rough estimate.",

  "visita.step.impatti.title": "Impacts",
  "visita.step.impatti.body":
    "An impact says which application changes and which team works on it. Every team involved gets one, estimates it and accepts it. Here you see them in «Impacts over time», one per row.",
  "visita.step.impatti.who": "the demand manager, who opens them, and the team leads, who estimate them.",

  "visita.step.approvazione.title": "Approval",
  "visita.step.approvazione.body":
    "Once reviews and estimates are ready, the decision maker says yes, no or yes with conditions. It can be a person or a body, such as a committee. Without approval the request doesn't move on.",
  "visita.step.approvazione.who": "the sponsor and the governance bodies.",

  "visita.step.progetto.title": "The project",
  "visita.step.progetto.body":
    "Once the request is approved, the project is born. The project manager splits it into work packages: one piece of work per team or supplier, with dates and an estimate.",
  "visita.step.progetto.who": "the project manager and the PMO.",
  "visita.step.progetto.valutazioni":
    "If the chosen template puts reviews in the project, they open here: on the project as a whole and on each work package, and the project starts once they are closed.",
  "visita.step.progetto.notYet":
    "This request isn't approved yet: its project will come later. This step explains it in words.",

  "visita.step.lavoro.title": "Team epics and stories",
  "visita.step.lavoro.body":
    "When a team accepts an impact, an epic is created in its space. The team splits it into stories, small pieces of work, and moves them forward on the board.",
  "visita.step.lavoro.who": "the development teams and their leads.",

  "visita.step.codice.title": "Commits and production",
  "visita.step.codice.body":
    "Developers write the story key in the commit message. That way the story knows which code delivers it and since when it is in production.",
  "visita.step.codice.who": "developers, and anyone who wants to know whether something is already in production.",

  "visita.step.rilascio.title": "The release",
  "visita.step.rilascio.body":
    "A release is a version of a service: published, or already installed in an environment. It gathers the stories and bugs it contains, and the notes are written from those items.",
  "visita.step.rilascio.who": "the teams and whoever manages releases.",

  "visita.step.vulnerabilita.title": "Vulnerabilities",
  "visita.step.vulnerabilita.body":
    "The release brings the list of components (SBOM) and the scan. Regia knows which vulnerabilities are in production, gives each one a deadline and notifies whoever has to fix it. Fixes, exceptions and bot updates are followed here too.",
  "visita.step.vulnerabilita.who": "security and the teams that fix.",

  "visita.step.certificazione.title": "Certification",
  "visita.step.certificazione.body":
    "For the change, Regia puts the evidence in a single document: what was released, the tests, the security checks and the gate. It is generated, sealed with a fingerprint and kept in the history.",
  "visita.step.certificazione.who": "security, compliance and audit.",

  "visita.step.fine.title": "To sum up",
  "visita.step.fine.body":
    "Request, reviews, impacts, approval, project, epics and stories, commits, release, vulnerabilities, certification: each step grows out of the previous one, and from every page you can trace back to the request.",
  "visita.step.fine.who": "everyone: each person works on their own stretch and sees the others.",
  "visita.step.fine.todo": "Every day, start from “To do”",
} satisfies Translation<typeof it>;
