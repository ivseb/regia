// Proposte di aggiornamento dei processi di partenza (web/src/pages/processes/ProcessProposals.tsx, engine/proposals.go).
import type { Source } from "../types";

export default {
  "proposals.resume_where_left.title": "«{label}» può tornare alla fase giusta",
  "proposals.resume_where_left.body":
    "Nel processo «{process}», «{label}» riporta sempre in «{to}». Con l'aggiornamento torna alla fase in cui il lavoro era prima della sospensione, e possono farlo gli stessi ruoli che possono sospendere.",
  "proposals.confirm_start.title": "«{label}» può chiedere conferma",
  "proposals.confirm_start.body":
    "Nel processo «{process}», «{label}» parte con un clic. Con l'aggiornamento chiede conferma e dice che cosa succede.",
  "proposals.withdraw_on_request.title": "Ritirare una richiesta già presa in carico",
  "proposals.withdraw_on_request.body":
    "Nel processo «{process}», dopo la presa in carico il richiedente non può più ritirare la richiesta. Con l'aggiornamento c'è «{label}»: chi gestisce la domanda la ritira, con la motivazione.",
  "proposals.reopen_incident.title": "Riaprire un incidente chiuso",
  "proposals.reopen_incident.body":
    "Nel processo «{process}» un incidente chiuso non si riapre. Con l'aggiornamento c'è «{label}», con la motivazione: torna in «{to}».",
  "proposals.cancel_in_progress.title": "Annullare un incidente già in gestione",
  "proposals.cancel_in_progress.body":
    "Nel processo «{process}», «{label}» c'è solo prima della presa in carico. Con l'aggiornamento si annulla anche da «{phase}», per esempio un falso allarme scoperto tardi.",
  "proposals.reopen_sprint.title": "Riaprire uno sprint chiuso",
  "proposals.reopen_sprint.body":
    "Nel processo «{process}» uno sprint chiuso non si riapre. Con l'aggiornamento c'è «{label}», con la motivazione: resta l'impegno dell'avvio e gli incompiuti già spostati restano dove sono.",
  "proposals.cancel_active_sprint.title": "Annullare uno sprint avviato per errore",
  "proposals.cancel_active_sprint.body":
    "Nel processo «{process}», «{label}» c'è solo prima dell'avvio. Con l'aggiornamento si annulla anche da «{phase}», con la motivazione: gli elementi non chiusi tornano nel backlog.",
  "proposals.restore_draft.title": "Ripristinare un documento obsoleto",
  "proposals.restore_draft.body":
    "Nel processo «{process}» un documento obsoleto non torna indietro. Con l'aggiornamento c'è «{label}», con la motivazione: torna in «{to}» e si può rivedere e approvare di nuovo.",
  "proposals.start_without_budget.title": "«{label}» senza l'avviso sul budget per i progetti nati da zero",
  "proposals.start_without_budget.body":
    "Nel processo «{process}», «{label}» avvisa «budget non approvato» anche su un progetto senza richieste né budget. Con l'aggiornamento l'avviso resta solo per chi un budget ce l'ha e non è ancora approvato.",
  "proposals.effect":
    "Nasce una versione nuova del processo, pubblicata subito. Gli elementi in «{phase}» passano alla versione nuova; gli altri restano sulla loro finché non li migri dal processo.",
  "proposals.ready": "La versione in vigore del processo ce l'ha già: manca solo portarci gli elementi in «{phase}».",
  "proposals.apply": "Aggiorna il processo",
  "proposals.applyConfirm": "Pubblicare una versione nuova del processo «{process}» con «{label}»?",
  "proposals.move": "Porta sulla versione in vigore",
  "proposals.moveConfirm": "Portare sulla versione in vigore gli elementi in «{phase}»?",
  "proposals.ask": "Per applicarlo, chiedi a chi amministra i processi.",
  "proposals.askOwner": "Per applicarlo, chiedi a {who}, responsabile del processo.",
  "proposals.done": {
    one: "Fatto: «{label}» è nella versione {version} del processo «{process}»; un elemento in questa fase la usa già.",
    other:
      "Fatto: «{label}» è nella versione {version} del processo «{process}»; {count} elementi in questa fase la usano già.",
  },
} satisfies Source;
