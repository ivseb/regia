// «Chi sei per Regia» in testa a «Da fare» (web/src/pages/DaFareRuolo.tsx). Le chiavi iniziano con
// «dafare.ruolo.»: vedi web/src/i18n/GLOSSARIO.md.
import type { Source } from "../types";

export default {
  "dafare.ruolo.title": "Per Regia sei: {roles}",
  "dafare.ruolo.noneTitle": "Non hai ancora un ruolo nei processi",
  "dafare.ruolo.none": "Qui sotto trovi ciò che ti assegnano. Quando ti daranno un ruolo, per esempio in un team o su una richiesta, qui vedrai da dove partire.",
  "dafare.ruolo.tour": "È la prima volta?",

  "dafare.ruolo.admin.name": "Amministratore",
  "dafare.ruolo.admin.next": "Configura l'organizzazione partendo da «Inizia da qui». Quando un passo è fermo puoi agire d'ufficio, con una motivazione.",
  "dafare.ruolo.admin.link": "Apri la configurazione",

  "dafare.ruolo.demand.name": "Demand manager",
  "dafare.ruolo.demand.next": "Porta avanti le richieste: apri valutazioni e impatti e prepara la decisione.",
  "dafare.ruolo.demand.link": "Apri le richieste",

  "dafare.ruolo.decider.name": "Sponsor",
  "dafare.ruolo.decider.next": "Decidi le approvazioni che aspettano te: sono qui sotto, in «Decisioni».",
  "dafare.ruolo.decider.link": "Apri le approvazioni",

  "dafare.ruolo.pm.name": "Project manager",
  "dafare.ruolo.pm.next": "Parti dai progetti: piano, work package e status report.",
  "dafare.ruolo.pm.link": "Apri i progetti",

  "dafare.ruolo.team.name": "Team",
  "dafare.ruolo.team.named": "Team {teams}",
  "dafare.ruolo.team.next": "Accetta gli impatti del tuo team e porta avanti le story sulla board.",
  "dafare.ruolo.team.link": "Apri la board",

  "dafare.ruolo.finance.name": "Finanza",
  "dafare.ruolo.finance.next": "Controlla budget e costi delle richieste e dei progetti.",
  "dafare.ruolo.finance.link": "Apri budget e costi",

  "dafare.ruolo.assurance.name": "Valutatore",
  "dafare.ruolo.assurance.next": "Compila ed esamina le valutazioni che toccano al tuo gruppo.",
  "dafare.ruolo.assurance.link": "Apri le valutazioni",

  "dafare.ruolo.release.name": "Release manager",
  "dafare.ruolo.release.next": "Pianifica i rilasci, collega gli elementi e genera la certificazione.",
  "dafare.ruolo.release.link": "Apri i rilasci",
  "dafare.ruolo.requester.name": "Richiedente",
  "dafare.ruolo.requester.next": "Apri una richiesta e seguila fino alla decisione.",
  "dafare.ruolo.requester.link": "Nuova richiesta",
} satisfies Source;
