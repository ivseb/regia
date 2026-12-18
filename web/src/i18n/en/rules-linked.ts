// Traduzione inglese di it/rules-linked.ts: le note sui testi stanno lì.
import type { Translation } from "../types";
import type it from "../it/rules-linked";

export default {
  "rules.spiega": "Explanation",
  "rules.cond.confronta": "Compare with",
  "rules.cond.unValore": "a value",
  "rules.cond.unAltroDato": "another datum",
  "rules.cond.altroDato": "The other datum",
  "rules.cond.aiuto":
    'To compare two data of the same element, for example the maximum estimate with the approved budget, choose "another datum". If either is missing, the condition is not true.',
  "rules.cond.badRef": '"{value}" is not a datum: another datum is written in braces, for example {budget_approvato}',
  "rules.evento.gruppo": "A linked element",
  "rules.evento.scelta": "a linked element enters a phase…",
  "rules.evento.modo": "How to indicate the linked element's phase",
  "rules.evento.nomeFase": "Name of the linked element's phase",
  "rules.evento.nomeFaseEsempio": "Phase name",
  "rules.evento.aiuto":
    "A request's linked element is its project; a project's is the request it comes from. It is better to indicate the phase by meaning: it still works if the phase has been renamed or has a different name in the other process.",
  "rules.evento.collegato.phase": 'a linked element enters the phase "{value}"',
  "rules.evento.collegato.meaning": 'a linked element enters a phase with the meaning "{value}"',
  "rules.evento.collegato.category": 'a linked element enters a "{value}" phase',
  "rules.modo.significato": "by meaning",
  "rules.modo.nome": "by name",
  "rules.modo.categoria": "by category",
  "rules.tipo.create_project": "Create the project from the request",
  "rules.tipo.set_linked_phase": "Change the phase of linked elements",
  "rules.tipo.register_in_portfolio": "Register the project in the portfolio",
  "rules.azione.create_project": "create the project from the request",
  "rules.azione.create_projectTesto": "The project is created from the request.",
  "rules.azione.create_projectAiuto":
    "Like creating it by hand, with the request's data, roles and impacts. If the request already has a project, or is not yet approved, it does nothing.",
  "rules.azione.register_in_portfolio": "register the project in the portfolio",
  "rules.azione.register_in_portfolioTesto": "The project enters the portfolio.",
  "rules.azione.register_in_portfolioAiuto":
    "For a project born without a request: creates the origin request with its title and description, with the same unit and the same sponsor if any, links it and leaves it in the initial phase. If the project already has a request, it does nothing.",
  "rules.azione.set_linked_phase": 'move the linked elements to the phase "{phase}"',
  "rules.azione.set_linked_phaseSignificato": 'move the linked elements to a phase with the meaning "{phase}"',
  "rules.azione.set_linked_phaseAiuto":
    "Moves a request's project, or a project's origin request, to the chosen phase. Anything that cannot make that step is skipped, and the history says so.",
  "rules.azione.faseCollegatiModo": "How to indicate the linked elements' phase",
  "rules.azione.faseCollegatiNome": "Name of the linked elements' phase",
} satisfies Translation<typeof it>;
