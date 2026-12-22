// «Chi sei per Regia» in testa a «Da fare» (web/src/pages/todo/TodoRole.tsx). Le chiavi iniziano con
// «dafare.ruolo.»: vedi web/src/i18n/GLOSSARIO.md.
import type { Source } from "../types";

export default {
  "todo.ruolo.title": "Per Regia sei: {roles}",
  "todo.ruolo.noneTitle": "Non hai ancora un ruolo nei processi",
  "todo.ruolo.none":
    "Qui sotto trovi ciò che ti assegnano. Quando ti daranno un ruolo, per esempio in un team o su una richiesta, qui vedrai da dove partire.",
  "todo.ruolo.tour": "È la prima volta?",

  "todo.ruolo.admin.name": "Amministratore",
  "todo.ruolo.admin.next":
    "Configura l'organizzazione partendo da «Inizia da qui». Quando un passo è fermo puoi agire d'ufficio, con una motivazione.",
  "todo.ruolo.admin.link": "Apri la configurazione",

  "todo.ruolo.demand.name": "Demand manager",
  "todo.ruolo.demand.next": "Porta avanti le richieste: apri valutazioni e impatti e prepara la decisione.",
  "todo.ruolo.demand.link": "Apri le richieste",

  "todo.ruolo.decider.name": "Sponsor",
  "todo.ruolo.decider.next": "Decidi le approvazioni che aspettano te.",
  "todo.ruolo.decider.link": "Apri le approvazioni",

  "todo.ruolo.pm.name": "Project manager",
  "todo.ruolo.pm.next": "Parti dai progetti: piano, work package e status report.",
  "todo.ruolo.pm.link": "Apri i progetti",

  "todo.ruolo.team.name": "Team",
  "todo.ruolo.team.named": "Team {teams}",
  "todo.ruolo.team.next": "Accetta gli impatti del tuo team e porta avanti le story sulla board.",
  "todo.ruolo.team.link": "Apri la board",

  "todo.ruolo.finance.name": "Finanza",
  "todo.ruolo.finance.next": "Controlla budget e costi delle richieste e dei progetti.",
  "todo.ruolo.finance.link": "Apri budget e costi",

  "todo.ruolo.assurance.name": "Valutatore",
  "todo.ruolo.assurance.next": "Compila ed esamina le valutazioni che toccano al tuo gruppo.",
  "todo.ruolo.assurance.link": "Apri le valutazioni",

  "todo.ruolo.release.name": "Release manager",
  "todo.ruolo.release.next": "Pianifica i rilasci, collega gli elementi e genera la certificazione.",
  "todo.ruolo.release.link": "Apri i rilasci",
  "todo.ruolo.requester.name": "Richiedente",
  "todo.ruolo.requester.next": "Apri una richiesta e seguila fino alla decisione.",
  "todo.ruolo.requester.link": "Nuova richiesta",
} satisfies Source;
