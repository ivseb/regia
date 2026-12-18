// La parte del progetto: il work package come strumento di chi lo segue. Chi segue la parte, i suoi conti (stima di
// costo, quota di budget, consumato), le sue milestone, e il quadro delle parti nella scheda del progetto.
import type { Source } from "../types";

export default {
  "projects.parte.who.title": "Chi segue questa parte",
  "projects.parte.who.none": "Nessuno",
  "projects.parte.who.appoint": "Nomina: {role}",
  "projects.parte.who.toAccept":
    "L'area non ha ancora accettato questa parte. Quando la accetta, il referente del team nomina chi la segue.",
  "projects.parte.who.can":
    "Chi segue la parte la pianifica: attività, milestone e stima di costo. Il resto del progetto resta a chi lo coordina.",
  "projects.parte.money.title": "Conti della parte",
  "projects.parte.money.estimate": "Stima di costo",
  "projects.parte.money.estimateHelp": "La scrive chi segue la parte. Entra nel costo pianificato del progetto.",
  "projects.parte.money.fromArea":
    "Viene dalla stima fatta sulla richiesta: scrivila qui per confermarla o correggerla.",
  "projects.parte.money.budget": "Quota di budget",
  "projects.parte.money.budgetHelp": "La assegna chi coordina il progetto, dentro il budget approvato.",
  "projects.parte.money.noBudget": "Non ancora assegnata",
  "projects.parte.money.actual": "Consumato",
  "projects.parte.money.committed": "più {amount} impegnati",
  "projects.parte.money.left": "Resta",
  "projects.parte.money.over": "Oltre la quota di {amount}",
  "projects.parte.money.unit": "euro",
  "projects.parte.ms.title": "Milestone della parte",
  "projects.parte.ms.none":
    "Nessuna milestone. Chi segue la parte fissa qui le sue date importanti: il progetto le vede tra le sue.",
  "projects.parte.ms.name": "Nome della milestone",
  "projects.parte.ms.date": "Data",
  "projects.parte.ms.add": "Aggiungi la milestone",
  "projects.parte.sum.title": "Conti delle parti",
  "projects.parte.sum.part": "Parte",
  "projects.parte.sum.who": "Chi la segue",
  "projects.parte.sum.estimate": "Stima",
  "projects.parte.sum.budget": "Quota",
  "projects.parte.sum.actual": "Consumato",
  "projects.parte.sum.accepted": "Accettata",
  "projects.parte.sum.yes": "Sì",
  "projects.parte.sum.no": "Non ancora",
  "projects.parte.sum.total": "Totale",
  "projects.parte.sum.assigned": "Quote assegnate: {assigned} su {approved} di budget approvato.",
  "projects.parte.sum.assignedNoBudget": "Quote assegnate: {assigned}. Il progetto non ha ancora un budget approvato.",
  "projects.parte.sum.toAccept":
    "Parti ancora da accettare: {count}. Il progetto parte quando ogni area ha accettato la sua.",
  "projects.parte.sum.toAcceptStarted":
    "Parti ancora da accettare: {count}. Il progetto è già partito: coinvolgi le aree che mancano, finché non accettano il loro lavoro non comincia.",
  "projects.parte.sum.teamOnly": "{team} (nessuno nominato)",
} satisfies Source;
