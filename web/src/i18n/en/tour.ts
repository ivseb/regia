// Traduzione inglese di it/tour.ts: le note sui testi stanno lì.
import type { Translation } from "../types";
import type it from "../it/tour";

export default {
  "tour.start": "How Regia works",
  "tour.startHint": "A {count}-step tour: the story of a request, from idea to production.",
  "tour.startButton": "Start the guided tour",
  "tour.keywords": "guided tour help how it works introduction",
  "tour.manual": "User manual",
  "tour.docs": "How things connect",
  "tour.newTab": "(documentation, opens in a new tab)",

  "tour.title": "The story of a request",
  "tour.counter": "Step {n} of {total}",
  "tour.next": "Next",
  "tour.back": "Back",
  "tour.finish": "Finish",
  "tour.exit": "Exit",
  "tour.who": "Who uses it:",
  "tour.loading": "Looking for an example request…",
  "tour.example": "We follow a real request: {key} “{title}”.",
  "tour.noExample": "There is no request to show in this organization yet: this step explains it in words.",
  "tour.noData": "This request hasn't got this far yet: this step explains it in words.",

  "tour.step.richiesta.title": "It all starts with a request",
  "tour.step.richiesta.body":
    "A request is something someone asks the organization for: a project, a change, a spend. At the top you see its path: today's stage, who is involved and what happens next.",
  "tour.step.richiesta.who":
    "whoever asks, from the portal or from here, and the demand manager, who follows it until the decision.",

  "tour.step.valutazioni.title": "Reviews",
  "tour.step.valutazioni.body":
    "Before the decision, the competent teams give an opinion. Each one fills in a questionnaire and says whether the request is fine from its point of view.",
  "tour.step.valutazioni.who": "the security, architecture and privacy teams.",
  "tour.step.valutazioni.dove":
    "Reviews can sit on the request, as here, or on the project and on each application it touches: it depends on the chosen template. With “Lean demand, reviews in the project” the request only carries a rough estimate.",

  "tour.step.impatti.title": "Impacts",
  "tour.step.impatti.body":
    "An impact says which application changes and which team works on it. Every team involved gets one, estimates it and accepts it. Here you see them in «Impacts over time», one per row.",
  "tour.step.impatti.who": "the demand manager, who opens them, and the team leads, who estimate them.",

  "tour.step.approvazione.title": "Approval",
  "tour.step.approvazione.body":
    "Once reviews and estimates are ready, the decision maker says yes, no or yes with conditions. It can be a person or a body, such as a committee. Without approval the request doesn't move on.",
  "tour.step.approvazione.who": "the sponsor and the governance bodies.",

  "tour.step.progetto.title": "The project",
  "tour.step.progetto.body":
    "Once the request is approved, the project is born. The project manager splits it into work packages: one piece of work per team or supplier, with dates and an estimate.",
  "tour.step.progetto.who": "the project manager and the PMO.",
  "tour.step.progetto.valutazioni":
    "If the chosen template puts reviews in the project, they open here: on the project as a whole and on each work package, and the project starts once they are closed.",
  "tour.step.progetto.notYet":
    "This request isn't approved yet: its project will come later. This step explains it in words.",

  "tour.step.lavoro.title": "Team epics and stories",
  "tour.step.lavoro.body":
    "When a team accepts an impact, an epic is created in its space. The team splits it into stories, small pieces of work, and moves them forward on the board.",
  "tour.step.lavoro.who": "the development teams and their leads.",

  "tour.step.codice.title": "Commits and production",
  "tour.step.codice.body":
    "Developers write the story key in the commit message. That way the story knows which code delivers it and since when it is in production.",
  "tour.step.codice.who": "developers, and anyone who wants to know whether something is already in production.",

  "tour.step.rilascio.title": "The release",
  "tour.step.rilascio.body":
    "A release is a version of a service: published, or already installed in an environment. It gathers the stories and bugs it contains, and the notes are written from those items.",
  "tour.step.rilascio.who": "the teams and whoever manages releases.",

  "tour.step.vulnerabilita.title": "Vulnerabilities",
  "tour.step.vulnerabilita.body":
    "The release brings the list of components (SBOM) and the scan. Regia knows which vulnerabilities are in production, gives each one a deadline and notifies whoever has to fix it. Fixes, exceptions and bot updates are followed here too.",
  "tour.step.vulnerabilita.who": "security and the teams that fix.",

  "tour.step.certificazione.title": "Certification",
  "tour.step.certificazione.body":
    "For the change, Regia puts the evidence in a single document: what was released, the tests, the security checks and the gate. It is generated, sealed with a fingerprint and kept in the history.",
  "tour.step.certificazione.who": "security, compliance and audit.",

  "tour.step.fine.title": "To sum up",
  "tour.step.fine.body":
    "Request, reviews, impacts, approval, project, epics and stories, commits, release, vulnerabilities, certification: each step grows out of the previous one, and from every page you can trace back to the request.",
  "tour.step.fine.who": "everyone: each person works on their own stretch and sees the others.",
  "tour.step.fine.todo": "Every day, start from “To do”",
} satisfies Translation<typeof it>;
