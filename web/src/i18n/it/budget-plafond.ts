// Totali del plafond, budget senza area, frasi omogenee su richiesta e area, conferme: chiavi «budget.plafond.».
import type { Source } from "../types";

export default {
  // Nota di una bozza che torna indietro: l'etichetta segue l'esito.
  "budget.plafond.note.rejected": "Respinto:",
  "budget.plafond.note.deferred": "Rinviato:",
  "budget.plafond.note.withdrawn": "Ritirato:",

  // Conferma nell'eliminazione di una voce di costo.
  "budget.plafond.costDelete.ask": "Eliminare la voce?",
  "budget.plafond.costDelete.yes": "Sì, elimina",

  // Scheda della richiesta: numeri confrontabili tra loro.
  "budget.plafond.areaApproved": "Budget già approvato: nell'area restano {residual}",
  "budget.plafond.areaInside": "Dentro il budget: chiede {requested}, nell'area restano {residual} disponibili",
  "budget.plafond.areaOutside": "Sotto la linea di taglio: prima di questa ci sono richieste per {before}, nell'area restano {residual}",

  // Albero dei budget: plafond dell'esercizio e budget approvati senza area.
  "budget.plafond.year.label": "Plafond dell'esercizio",
  "budget.plafond.year.envelope": "Plafond",
  "budget.plafond.year.approved": "Approvato (tutti i budget)",
  "budget.plafond.year.residual": "Residuo",
  "budget.plafond.unassigned.title": "Budget approvati senza area: {amount} ({count})",
  "budget.plafond.unassigned.help": "Pesano sul plafond ma non stanno in nessun nodo dell'albero. Assegna un'area a ciascuno perché i totali per area tornino con quelli dell'esercizio.",
  "budget.plafond.unassigned.assign": "Assegna l'area",
  // Costi in un periodo chiuso e azioni non disponibili nel periodo chiuso.
  "budget.plafond.closedPeriodCost": "Voce registrata: la sua data cade nel periodo {period}, già chiuso. La chiusura non tocca i costi, ma i totali di quel periodo sono già stati riportati: controlla che la data sia giusta.",
  "budget.plafond.closedNote": "Periodo chiuso il {date}: per ripartire o trasferire riapri il periodo.",
} satisfies Source;
