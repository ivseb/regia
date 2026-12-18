// Projects, documents (the "Voltaria" simulation): the project's "Documents" tab, the "Project sheet"
// template and the wording that says what is meant (the personal wiki, "is about" instead of "evidence").
import type { Translation } from "../types";
import type it from "../it/progetti-documenti";

export default {
  "progetti.documenti.tab": "Documents",
  "progetti.documenti.title": "Project documents",
  "progetti.documenti.intro":
    "The documentation pages linked to this project: the project sheet, minutes, decisions, guides. They live in Documents and you find them here.",
  "progetti.documenti.emptyTitle": "No linked documents",
  "progetti.documenti.emptyText":
    "Everything that documents the project, in one place. Start with the project sheet: objective, scope, people, plan, budget, risks and decisions on one page, already filled in with what the project knows about itself.",
  "progetti.documenti.write": "Write the project sheet",
  "progetti.documenti.writeGo": "Create the sheet",
  "progetti.documenti.writeHelp":
    "The page is created in this space, already linked to the project, and opens for you to complete.",
  "progetti.documenti.space": "Documentation space",
  "progetti.documenti.link": "Link an existing page",
  "progetti.documenti.linkField": "Page to link",
  "progetti.documenti.linkPlaceholder": "Search by title",
  "progetti.documenti.updated": "updated {date}",
  "progetti.documenti.noSpace":
    "There is no documentation space yet: creating one is the first step to write and link pages.",
  "progetti.documenti.noWrite": "You cannot write in any documentation space: ask its owner to give you write access.",
  "progetti.documenti.goDocs": "Go to Documents",

  "progetti.documenti.wikiHint": "Adds to your personal wiki: private notes that only you see until you share a page.",

  "progetti.documenti.evidence.title": "This document is about…",
} satisfies Translation<typeof it>;
