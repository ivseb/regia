// Visita guidata «La storia di una richiesta» (web/src/pages/guided/GuidedTour.tsx) e punti da cui si avvia.
// Frasi brevi e concrete: chi guarda non conosce ancora Regia.
import type { Source } from "../types";

export default {
  "tour.start": "Come funziona Regia",
  "tour.startHint": "Una visita in {count} passi: la storia di una richiesta, dall'idea alla produzione.",
  "tour.startButton": "Inizia la visita guidata",
  "tour.keywords": "visita guidata aiuto come funziona introduzione tour",
  "tour.manual": "Manuale utente",
  "tour.docs": "Come si collegano le cose",
  "tour.newTab": "(documentazione, si apre in una nuova scheda)",

  "tour.title": "La storia di una richiesta",
  "tour.counter": "Passo {n} di {total}",
  "tour.next": "Avanti",
  "tour.back": "Indietro",
  "tour.finish": "Fine",
  "tour.exit": "Esci",
  "tour.who": "Per chi:",
  "tour.loading": "Cerco una richiesta di esempio…",
  "tour.example": "Seguiamo una richiesta vera: {key} «{title}».",
  "tour.noExample": "In questa organizzazione non c'è ancora una richiesta da mostrare: il passo lo spiega a parole.",
  "tour.noData": "Questa richiesta non è ancora arrivata qui: il passo lo spiega a parole.",

  "tour.step.richiesta.title": "Tutto parte da una richiesta",
  "tour.step.richiesta.body":
    "Una richiesta è ciò che qualcuno chiede all'organizzazione: un progetto, un cambiamento, una spesa. In alto vedi il percorso: la fase di oggi, chi è coinvolto e cosa succede dopo.",
  "tour.step.richiesta.who": "chi chiede, dal portale o da qui, e il demand manager, che la segue fino alla decisione.",

  "tour.step.valutazioni.title": "Le valutazioni",
  "tour.step.valutazioni.body":
    "Prima di decidere, i team competenti danno un parere. Ognuno compila un questionario e dice se la richiesta va bene dal suo punto di vista.",
  "tour.step.valutazioni.who": "i team di sicurezza, architettura e privacy.",
  "tour.step.valutazioni.dove":
    "Le valutazioni possono stare sulla richiesta, come qui, oppure sul progetto e su ogni applicazione toccata: dipende dal modello scelto. Con «Demand snello, valutazioni nel progetto» la richiesta porta solo una stima di massima.",

  "tour.step.impatti.title": "Gli impatti",
  "tour.step.impatti.body":
    "Un impatto dice quale applicazione cambia e quale team ci lavora. Ogni team coinvolto ne riceve uno, lo stima e lo accetta. Qui li vedi in «Impatti nel tempo», uno per riga.",
  "tour.step.impatti.who": "il demand manager, che li apre, e i responsabili dei team, che li stimano.",

  "tour.step.approvazione.title": "L'approvazione",
  "tour.step.approvazione.body":
    "Con pareri e stime pronti, chi decide dice sì, no o sì con condizioni. Può essere una persona o un organo, come un comitato. Senza approvazione la richiesta non va avanti.",
  "tour.step.approvazione.who": "lo sponsor e gli organi di governo.",

  "tour.step.progetto.title": "Il progetto",
  "tour.step.progetto.body":
    "Approvata la richiesta, nasce il progetto. Il project manager lo divide in work package: un pezzo di lavoro per team o per fornitore, con date e stima.",
  "tour.step.progetto.who": "il project manager e il PMO.",
  "tour.step.progetto.valutazioni":
    "Se il modello scelto mette le valutazioni nel progetto, si aprono qui: sul progetto nell'insieme e su ogni work package, e il progetto parte quando sono chiuse.",
  "tour.step.progetto.notYet":
    "Questa richiesta non è ancora approvata: il suo progetto nascerà dopo. Il passo lo spiega a parole.",

  "tour.step.lavoro.title": "Epic e story dei team",
  "tour.step.lavoro.body":
    "Quando un team accetta un impatto, nel suo spazio nasce un epic. Il team lo divide in story, piccoli pezzi di lavoro, e le porta avanti sulla board.",
  "tour.step.lavoro.who": "i team di sviluppo e chi li guida.",

  "tour.step.codice.title": "Commit e produzione",
  "tour.step.codice.body":
    "Chi sviluppa scrive la chiave della story nel messaggio del commit. Così la story sa quale codice la realizza e da quando è in produzione.",
  "tour.step.codice.who": "chi sviluppa, e chiunque voglia sapere se una cosa è già in produzione.",

  "tour.step.rilascio.title": "Il rilascio",
  "tour.step.rilascio.body":
    "Un rilascio è una versione di un servizio: pubblicata, o già installata in un ambiente. Raccoglie le story e i bug che contiene, e le note si scrivono da questi elementi.",
  "tour.step.rilascio.who": "i team e chi gestisce i rilasci.",

  "tour.step.vulnerabilita.title": "Le vulnerabilità",
  "tour.step.vulnerabilita.body":
    "Con il rilascio arrivano l'elenco dei componenti (SBOM) e la scansione. Regia sa quali vulnerabilità sono in produzione, dà a ognuna una scadenza e avvisa chi deve correggerla. Qui si seguono anche correzioni, eccezioni e aggiornamenti dei robot.",
  "tour.step.vulnerabilita.who": "la sicurezza e i team che correggono.",

  "tour.step.certificazione.title": "La certificazione",
  "tour.step.certificazione.body":
    "Per il change, Regia mette in un solo documento le prove: cosa è stato rilasciato, i test, i controlli di sicurezza e il gate. Si genera, si firma con un'impronta e resta nello storico.",
  "tour.step.certificazione.who": "sicurezza, conformità e audit.",

  "tour.step.fine.title": "Ricapitolando",
  "tour.step.fine.body":
    "Richiesta, valutazioni, impatti, approvazione, progetto, epic e story, commit, rilascio, vulnerabilità, certificazione: ogni passo nasce dal precedente, e da ogni pagina risali alla richiesta.",
  "tour.step.fine.who": "tutti: ognuno lavora sul proprio tratto e vede gli altri.",
  "tour.step.fine.todo": "Ogni giorno parti da «Da fare»",
} satisfies Source;
