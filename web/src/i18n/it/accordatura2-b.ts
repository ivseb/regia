// Accordatura 2 B: una sola pagina «Portafoglio» (assorbe la vecchia Graduatoria) e un solo budget.
import type { Source } from "../types";

export default {
  "accordatura2.b.crumb.portfolio": "portafoglio",
  "accordatura2.b.view.main": "Classifica e scenari",
  "accordatura2.b.row.up": "Sposta {key} più in alto (ora in posizione {n})",
  "accordatura2.b.row.down": "Sposta {key} più in basso (ora in posizione {n})",
  "accordatura2.b.fin.feeds": "Questo esercizio alimenta il budget disponibile del portafoglio ({basis}).",
  "accordatura2.b.fin.manualBudget": "Il portafoglio usa un budget impostato a mano.",
  "accordatura2.b.fin.useForPortfolio": "Usa questo esercizio per il portafoglio",
  "accordatura2.b.fin.portfolioBudget": "Budget del portafoglio",
  "accordatura2.b.link.auto": "Proposto dall'unità richiedente: {unit}.",
  "accordatura2.b.link.change": "Cambia",
  "accordatura2.b.link.no_unit": "La richiesta non ha un'unità richiedente: il nodo si sceglie a mano.",
  "accordatura2.b.link.no_node":
    "Né l'unità richiedente né quelle sopra di lei hanno un nodo di budget in questo esercizio: il nodo si sceglie a mano.",
  "accordatura2.b.link.no_room":
    "Il nodo dell'unità richiedente non ha abbastanza residuo per questo budget: riducilo, scegli un altro nodo o chiedi un trasferimento.",
  "accordatura2.b.link.distributed": "Già dato ai nodi sotto",
} satisfies Source;
