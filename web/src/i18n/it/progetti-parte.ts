// La parte del progetto: il work package come strumento di chi lo segue. Chi segue la parte, i suoi conti (stima di
// costo, quota di budget, consumato), le sue milestone, e il quadro delle parti nella scheda del progetto.
import type { Source } from "../types";

export default {
  "progetti.parte.who.title": "Chi segue questa parte",
  "progetti.parte.who.none": "Nessuno",
  "progetti.parte.who.appoint": "Nomina: {role}",
  "progetti.parte.who.toAccept":
    "L'area non ha ancora accettato questa parte. Quando la accetta, il referente del team nomina chi la segue.",
  "progetti.parte.who.can":
    "Chi segue la parte la pianifica: attività, milestone e stima di costo. Il resto del progetto resta a chi lo coordina.",
  "progetti.parte.money.title": "Conti della parte",
  "progetti.parte.money.estimate": "Stima di costo",
  "progetti.parte.money.estimateHelp": "La scrive chi segue la parte. Entra nel costo pianificato del progetto.",
  "progetti.parte.money.fromArea":
    "Viene dalla stima fatta sulla richiesta: scrivila qui per confermarla o correggerla.",
  "progetti.parte.money.budget": "Quota di budget",
  "progetti.parte.money.budgetHelp": "La assegna chi coordina il progetto, dentro il budget approvato.",
  "progetti.parte.money.noBudget": "Non ancora assegnata",
  "progetti.parte.money.actual": "Consumato",
  "progetti.parte.money.committed": "più {amount} impegnati",
  "progetti.parte.money.left": "Resta",
  "progetti.parte.money.over": "Oltre la quota di {amount}",
  "progetti.parte.money.unit": "euro",
  "progetti.parte.ms.title": "Milestone della parte",
  "progetti.parte.ms.none":
    "Nessuna milestone. Chi segue la parte fissa qui le sue date importanti: il progetto le vede tra le sue.",
  "progetti.parte.ms.name": "Nome della milestone",
  "progetti.parte.ms.date": "Data",
  "progetti.parte.ms.add": "Aggiungi la milestone",
  "progetti.parte.sum.title": "Conti delle parti",
  "progetti.parte.sum.part": "Parte",
  "progetti.parte.sum.who": "Chi la segue",
  "progetti.parte.sum.estimate": "Stima",
  "progetti.parte.sum.budget": "Quota",
  "progetti.parte.sum.actual": "Consumato",
  "progetti.parte.sum.accepted": "Accettata",
  "progetti.parte.sum.yes": "Sì",
  "progetti.parte.sum.no": "Non ancora",
  "progetti.parte.sum.total": "Totale",
  "progetti.parte.sum.assigned": "Quote assegnate: {assigned} su {approved} di budget approvato.",
  "progetti.parte.sum.assignedNoBudget": "Quote assegnate: {assigned}. Il progetto non ha ancora un budget approvato.",
  "progetti.parte.sum.toAccept":
    "Parti ancora da accettare: {count}. Il progetto parte quando ogni area ha accettato la sua.",
  "progetti.parte.sum.toAcceptStarted":
    "Parti ancora da accettare: {count}. Il progetto è già partito: coinvolgi le aree che mancano, finché non accettano il loro lavoro non comincia.",
  "progetti.parte.sum.teamOnly": "{team} (nessuno nominato)",
} satisfies Source;
