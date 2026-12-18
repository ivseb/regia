// Accordatura C: ritocchi di usabilità a portale, «Da fare», Attività, lavoro dei team, documenti, guida e accesso.
import type { Source } from "../types";

export default {
  // Portale: «Controlla e invia»
  "accordatura.c.portale.nonIndicata": "non indicata",
  "accordatura.c.portale.mancano": "Mancano: {cosa}.",
  "accordatura.c.portale.chiLaRiceve": "Chi la riceve dovrà chiedertelo.",
  "accordatura.c.portale.completa": "Completa",
  "accordatura.c.portale.inviaLoStesso": "Invia lo stesso",

  // «Da fare»
  "accordatura.c.dafare.sei": "Sei: {roles}",
  "accordatura.c.dafare.mostra": "mostra",
  "accordatura.c.dafare.nascondi": "Nascondi",
  "accordatura.c.dafare.accessiAParte":
    "È una sezione a parte: non è compresa nel conteggio «cose aspettano te» in alto.",
  "accordatura.c.dafare.esito.approve": "Approva: se tutti approvano, la richiesta passa in «{phase}».",
  "accordatura.c.dafare.esito.approveStay": "Approva: la richiesta resta nella fase in cui è.",
  "accordatura.c.dafare.esito.conditions":
    "Con condizioni: la richiesta passa in «{phase}» e le condizioni restano da soddisfare.",
  "accordatura.c.dafare.esito.defer":
    "Rinvia: la richiesta torna in «{phase}» e chi la segue riceve la tua motivazione.",
  "accordatura.c.dafare.esito.deferStay":
    "Rinvia: la richiesta resta nella fase in cui è e chi la segue riceve la tua motivazione.",
  "accordatura.c.dafare.esito.reject":
    "Respingi: la richiesta passa in «{phase}» e chi la segue riceve la tua motivazione.",
  "accordatura.c.dafare.esito.rejectStay":
    "Respingi: la richiesta resta nella fase in cui è e chi la segue riceve la tua motivazione.",

  // Attività
  "accordatura.c.attivita.intro":
    "Gli avvisi su ciò che succede intorno a te. Quelli che corrispondono a qualcosa che aspetta una tua azione portano il rimando «È in Da fare»: lì si agisce.",
  "accordatura.c.attivita.inDaFare": "È in Da fare",

  // Backlog e sprint
  "accordatura.c.backlog.avvioBloccato":
    "Non si può avviare: nello spazio c'è già lo sprint attivo «{sprint}». Chiudilo prima.",

  // Board
  "accordatura.c.board.annulla": "Annulla",
  "accordatura.c.board.annullato": "{key} è tornata in «{phase}».",
  "accordatura.c.board.nonAnnullato": "{key} non è tornata indietro: {reason}",

  // Documenti
  "accordatura.c.documenti.versioneLavoro": "Versione di lavoro v{version}:",

  // Guida e primo avvio
  "accordatura.c.avvio.vaBene": "Va bene: {lingua}",
  "accordatura.c.avvio.nonMostrare": "Non mostrare più",
  "accordatura.c.percorso.fuoriConto": {
    one: "{count} tappa facoltativa o non necessaria non è nel conto",
    other: "{count} tappe facoltative o non necessarie non sono nel conto",
  },

  // Accesso
  "accordatura.c.login.dimenticata":
    "Password dimenticata? Chiedi all'amministratore della tua organizzazione di reimpostarla.",
} satisfies Source;
