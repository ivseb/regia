// Rules between request and project and comparison of two data: events "a linked element enters…", actions on the
// linked element, "another datum" in conditions.
import type { Translation } from "../types";
import type it from "../it/regole-collegati";

export default {
  "regole.spiega": "Explanation",
  "regole.cond.confronta": "Compare with",
  "regole.cond.unValore": "a value",
  "regole.cond.unAltroDato": "another datum",
  "regole.cond.altroDato": "The other datum",
  "regole.cond.aiuto":
    'To compare two data of the same element, for example the maximum estimate with the approved budget, choose "another datum". If either is missing, the condition is not true.',
  "regole.cond.badRef": '"{value}" is not a datum: another datum is written in braces, for example {budget_approvato}',
  "regole.evento.gruppo": "A linked element",
  "regole.evento.scelta": "a linked element enters a phase…",
  "regole.evento.modo": "How to indicate the linked element's phase",
  "regole.evento.nomeFase": "Name of the linked element's phase",
  "regole.evento.nomeFaseEsempio": "Phase name",
  "regole.evento.aiuto":
    "A request's linked element is its project; a project's is the request it comes from. It is better to indicate the phase by meaning: it still works if the phase has been renamed or has a different name in the other process.",
  "regole.evento.collegato.phase": 'a linked element enters the phase "{value}"',
  "regole.evento.collegato.meaning": 'a linked element enters a phase with the meaning "{value}"',
  "regole.evento.collegato.category": 'a linked element enters a "{value}" phase',
  "regole.modo.significato": "by meaning",
  "regole.modo.nome": "by name",
  "regole.modo.categoria": "by category",
  "regole.tipo.create_project": "Create the project from the request",
  "regole.tipo.set_linked_phase": "Change the phase of linked elements",
  "regole.tipo.register_in_portfolio": "Register the project in the portfolio",
  "regole.azione.create_project": "create the project from the request",
  "regole.azione.create_projectTesto": "The project is created from the request.",
  "regole.azione.create_projectAiuto":
    "Like creating it by hand, with the request's data, roles and impacts. If the request already has a project, or is not yet approved, it does nothing.",
  "regole.azione.register_in_portfolio": "register the project in the portfolio",
  "regole.azione.register_in_portfolioTesto": "The project enters the portfolio.",
  "regole.azione.register_in_portfolioAiuto":
    "For a project born without a request: creates the origin request with its title and description, with the same unit and the same sponsor if any, links it and leaves it in the initial phase. If the project already has a request, it does nothing.",
  "regole.azione.set_linked_phase": 'move the linked elements to the phase "{phase}"',
  "regole.azione.set_linked_phaseSignificato": 'move the linked elements to a phase with the meaning "{phase}"',
  "regole.azione.set_linked_phaseAiuto":
    "Moves a request's project, or a project's origin request, to the chosen phase. Anything that cannot make that step is skipped, and the history says so.",
  "regole.azione.faseCollegatiModo": "How to indicate the linked elements' phase",
  "regole.azione.faseCollegatiNome": "Name of the linked elements' phase",
} satisfies Translation<typeof it>;
