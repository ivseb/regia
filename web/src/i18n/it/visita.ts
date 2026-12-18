// Visita guidata «La storia di una richiesta» (web/src/pages/VisitaGuidata.tsx) e punti da cui si avvia.
// Frasi brevi e concrete: chi guarda non conosce ancora Regia.
import type { Source } from "../types";

export default {
  "visita.start": "Come funziona Regia",
  "visita.startHint": "Una visita in {count} passi: la storia di una richiesta, dall'idea alla produzione.",
  "visita.startButton": "Inizia la visita guidata",
  "visita.keywords": "visita guidata aiuto come funziona introduzione tour",
  "visita.docs": "Come si collegano le cose",
  "visita.newTab": "(documentazione, si apre in una nuova scheda)",

  "visita.title": "La storia di una richiesta",
  "visita.counter": "Passo {n} di {total}",
  "visita.next": "Avanti",
  "visita.back": "Indietro",
  "visita.finish": "Fine",
  "visita.exit": "Esci",
  "visita.who": "Per chi:",
  "visita.loading": "Cerco una richiesta di esempio…",
  "visita.example": "Seguiamo una richiesta vera: {key} «{title}».",
  "visita.noExample": "In questa organizzazione non c'è ancora una richiesta da mostrare: il passo lo spiega a parole.",
  "visita.noData": "Questa richiesta non è ancora arrivata qui: il passo lo spiega a parole.",

  "visita.step.richiesta.title": "Tutto parte da una richiesta",
  "visita.step.richiesta.body":
    "Una richiesta è ciò che qualcuno chiede all'organizzazione: un progetto, un cambiamento, una spesa. In alto vedi il percorso: la fase di oggi, chi è coinvolto e cosa succede dopo.",
  "visita.step.richiesta.who":
    "chi chiede, dal portale o da qui, e il demand manager, che la segue fino alla decisione.",

  "visita.step.valutazioni.title": "Le valutazioni",
  "visita.step.valutazioni.body":
    "Prima di decidere, i team competenti danno un parere. Ognuno compila un questionario e dice se la richiesta va bene dal suo punto di vista.",
  "visita.step.valutazioni.who": "i team di sicurezza, architettura e privacy.",
  "visita.step.valutazioni.dove":
    "Le valutazioni possono stare sulla richiesta, come qui, oppure sul progetto e su ogni applicazione toccata: dipende dal modello scelto. Con «Demand snello, valutazioni nel progetto» la richiesta porta solo una stima di massima.",

  "visita.step.impatti.title": "Gli impatti",
  "visita.step.impatti.body":
    "Un impatto dice quale applicazione cambia e quale team ci lavora. Ogni team coinvolto ne riceve uno, lo stima e lo accetta. Qui li vedi in «Impatti nel tempo», uno per riga.",
  "visita.step.impatti.who": "il demand manager, che li apre, e i responsabili dei team, che li stimano.",

  "visita.step.approvazione.title": "L'approvazione",
  "visita.step.approvazione.body":
    "Con pareri e stime pronti, chi decide dice sì, no o sì con condizioni. Può essere una persona o un organo, come un comitato. Senza approvazione la richiesta non va avanti.",
  "visita.step.approvazione.who": "lo sponsor e gli organi di governo.",

  "visita.step.progetto.title": "Il progetto",
  "visita.step.progetto.body":
    "Approvata la richiesta, nasce il progetto. Il project manager lo divide in work package: un pezzo di lavoro per team o per fornitore, con date e stima.",
  "visita.step.progetto.who": "il project manager e il PMO.",
  "visita.step.progetto.valutazioni":
    "Se il modello scelto mette le valutazioni nel progetto, si aprono qui: sul progetto nell'insieme e su ogni work package, e il progetto parte quando sono chiuse.",
  "visita.step.progetto.notYet":
    "Questa richiesta non è ancora approvata: il suo progetto nascerà dopo. Il passo lo spiega a parole.",

  "visita.step.lavoro.title": "Epic e story dei team",
  "visita.step.lavoro.body":
    "Quando un team accetta un impatto, nel suo spazio nasce un epic. Il team lo divide in story, piccoli pezzi di lavoro, e le porta avanti sulla board.",
  "visita.step.lavoro.who": "i team di sviluppo e chi li guida.",

  "visita.step.codice.title": "Commit e produzione",
  "visita.step.codice.body":
    "Chi sviluppa scrive la chiave della story nel messaggio del commit. Così la story sa quale codice la realizza e da quando è in produzione.",
  "visita.step.codice.who": "chi sviluppa, e chiunque voglia sapere se una cosa è già in produzione.",

  "visita.step.rilascio.title": "Il rilascio",
  "visita.step.rilascio.body":
    "Un rilascio è una versione di un servizio: pubblicata, o già installata in un ambiente. Raccoglie le story e i bug che contiene, e le note si scrivono da questi elementi.",
  "visita.step.rilascio.who": "i team e chi gestisce i rilasci.",

  "visita.step.vulnerabilita.title": "Le vulnerabilità",
  "visita.step.vulnerabilita.body":
    "Con il rilascio arrivano l'elenco dei componenti (SBOM) e la scansione. Regia sa quali vulnerabilità sono in produzione, dà a ognuna una scadenza e avvisa chi deve correggerla. Qui si seguono anche correzioni, eccezioni e aggiornamenti dei robot.",
  "visita.step.vulnerabilita.who": "la sicurezza e i team che correggono.",

  "visita.step.certificazione.title": "La certificazione",
  "visita.step.certificazione.body":
    "Per il change, Regia mette in un solo documento le prove: cosa è stato rilasciato, i test, i controlli di sicurezza e il gate. Si genera, si firma con un'impronta e resta nello storico.",
  "visita.step.certificazione.who": "sicurezza, conformità e audit.",

  "visita.step.fine.title": "Ricapitolando",
  "visita.step.fine.body":
    "Richiesta, valutazioni, impatti, approvazione, progetto, epic e story, commit, rilascio, vulnerabilità, certificazione: ogni passo nasce dal precedente, e da ogni pagina risali alla richiesta.",
  "visita.step.fine.who": "tutti: ognuno lavora sul proprio tratto e vede gli altri.",
  "visita.step.fine.todo": "Ogni giorno parti da «Da fare»",
} satisfies Source;
