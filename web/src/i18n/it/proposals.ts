// Proposte di aggiornamento dei processi di partenza (web/src/pages/ProcessProposals.tsx, engine/proposals.go).
import type { Source } from "../types";

export default {
  "proposals.riprendi_da_dove_era.title": "«{label}» può tornare alla fase giusta",
  "proposals.riprendi_da_dove_era.body":
    "Nel processo «{process}», «{label}» riporta sempre in «{to}». Con l'aggiornamento torna alla fase in cui il lavoro era prima della sospensione, e possono farlo gli stessi ruoli che possono sospendere.",
  "proposals.conferma_avvio.title": "«{label}» può chiedere conferma",
  "proposals.conferma_avvio.body":
    "Nel processo «{process}», «{label}» parte con un clic. Con l'aggiornamento chiede conferma e dice che cosa succede.",
  "proposals.ritiro_su_richiesta.title": "Ritirare una richiesta già presa in carico",
  "proposals.ritiro_su_richiesta.body":
    "Nel processo «{process}», dopo la presa in carico il richiedente non può più ritirare la richiesta. Con l'aggiornamento c'è «{label}»: chi gestisce la domanda la ritira, con la motivazione.",
  "proposals.riapri_incidente.title": "Riaprire un incidente chiuso",
  "proposals.riapri_incidente.body":
    "Nel processo «{process}» un incidente chiuso non si riapre. Con l'aggiornamento c'è «{label}», con la motivazione: torna in «{to}».",
  "proposals.annulla_in_gestione.title": "Annullare un incidente già in gestione",
  "proposals.annulla_in_gestione.body":
    "Nel processo «{process}», «{label}» c'è solo prima della presa in carico. Con l'aggiornamento si annulla anche da «{phase}», per esempio un falso allarme scoperto tardi.",
  "proposals.riapri_sprint.title": "Riaprire uno sprint chiuso",
  "proposals.riapri_sprint.body":
    "Nel processo «{process}» uno sprint chiuso non si riapre. Con l'aggiornamento c'è «{label}», con la motivazione: resta l'impegno dell'avvio e gli incompiuti già spostati restano dove sono.",
  "proposals.annulla_sprint_attivo.title": "Annullare uno sprint avviato per errore",
  "proposals.annulla_sprint_attivo.body":
    "Nel processo «{process}», «{label}» c'è solo prima dell'avvio. Con l'aggiornamento si annulla anche da «{phase}», con la motivazione: gli elementi non chiusi tornano nel backlog.",
  "proposals.ripristina_bozza.title": "Ripristinare un documento obsoleto",
  "proposals.ripristina_bozza.body":
    "Nel processo «{process}» un documento obsoleto non torna indietro. Con l'aggiornamento c'è «{label}», con la motivazione: torna in «{to}» e si può rivedere e approvare di nuovo.",
  "proposals.avvio_senza_budget.title": "«{label}» senza l'avviso sul budget per i progetti nati da zero",
  "proposals.avvio_senza_budget.body":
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
