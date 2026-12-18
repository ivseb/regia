// Proposte di aggiornamento dei processi di partenza (web/src/pages/ProposteProcesso.tsx, engine/proposals.go).
import type { Source } from "../types";

export default {
  "proposte.riprendi_da_dove_era.title": "«{label}» può tornare alla fase giusta",
  "proposte.riprendi_da_dove_era.body":
    "Nel processo «{process}», «{label}» riporta sempre in «{to}». Con l'aggiornamento torna alla fase in cui il lavoro era prima della sospensione, e possono farlo gli stessi ruoli che possono sospendere.",
  "proposte.conferma_avvio.title": "«{label}» può chiedere conferma",
  "proposte.conferma_avvio.body":
    "Nel processo «{process}», «{label}» parte con un clic. Con l'aggiornamento chiede conferma e dice che cosa succede.",
  "proposte.ritiro_su_richiesta.title": "Ritirare una richiesta già presa in carico",
  "proposte.ritiro_su_richiesta.body":
    "Nel processo «{process}», dopo la presa in carico il richiedente non può più ritirare la richiesta. Con l'aggiornamento c'è «{label}»: chi gestisce la domanda la ritira, con la motivazione.",
  "proposte.riapri_incidente.title": "Riaprire un incidente chiuso",
  "proposte.riapri_incidente.body":
    "Nel processo «{process}» un incidente chiuso non si riapre. Con l'aggiornamento c'è «{label}», con la motivazione: torna in «{to}».",
  "proposte.annulla_in_gestione.title": "Annullare un incidente già in gestione",
  "proposte.annulla_in_gestione.body":
    "Nel processo «{process}», «{label}» c'è solo prima della presa in carico. Con l'aggiornamento si annulla anche da «{phase}», per esempio un falso allarme scoperto tardi.",
  "proposte.riapri_sprint.title": "Riaprire uno sprint chiuso",
  "proposte.riapri_sprint.body":
    "Nel processo «{process}» uno sprint chiuso non si riapre. Con l'aggiornamento c'è «{label}», con la motivazione: resta l'impegno dell'avvio e gli incompiuti già spostati restano dove sono.",
  "proposte.annulla_sprint_attivo.title": "Annullare uno sprint avviato per errore",
  "proposte.annulla_sprint_attivo.body":
    "Nel processo «{process}», «{label}» c'è solo prima dell'avvio. Con l'aggiornamento si annulla anche da «{phase}», con la motivazione: gli elementi non chiusi tornano nel backlog.",
  "proposte.ripristina_bozza.title": "Ripristinare un documento obsoleto",
  "proposte.ripristina_bozza.body":
    "Nel processo «{process}» un documento obsoleto non torna indietro. Con l'aggiornamento c'è «{label}», con la motivazione: torna in «{to}» e si può rivedere e approvare di nuovo.",
  "proposte.avvio_senza_budget.title": "«{label}» senza l'avviso sul budget per i progetti nati da zero",
  "proposte.avvio_senza_budget.body":
    "Nel processo «{process}», «{label}» avvisa «budget non approvato» anche su un progetto senza richieste né budget. Con l'aggiornamento l'avviso resta solo per chi un budget ce l'ha e non è ancora approvato.",
  "proposte.effect":
    "Nasce una versione nuova del processo, pubblicata subito. Gli elementi in «{phase}» passano alla versione nuova; gli altri restano sulla loro finché non li migri dal processo.",
  "proposte.ready": "La versione in vigore del processo ce l'ha già: manca solo portarci gli elementi in «{phase}».",
  "proposte.apply": "Aggiorna il processo",
  "proposte.applyConfirm": "Pubblicare una versione nuova del processo «{process}» con «{label}»?",
  "proposte.move": "Porta sulla versione in vigore",
  "proposte.moveConfirm": "Portare sulla versione in vigore gli elementi in «{phase}»?",
  "proposte.ask": "Per applicarlo, chiedi a chi amministra i processi.",
  "proposte.askOwner": "Per applicarlo, chiedi a {who}, responsabile del processo.",
  "proposte.done": {
    one: "Fatto: «{label}» è nella versione {version} del processo «{process}»; un elemento in questa fase la usa già.",
    other:
      "Fatto: «{label}» è nella versione {version} del processo «{process}»; {count} elementi in questa fase la usano già.",
  },
} satisfies Source;
