// Stati vuoti di un'organizzazione appena nata: una frase che dice a cosa serve la pagina e l'azione
// giusta, senza la query in mostra (area «lavoro»).
import type { Source } from "../types";

export default {
  "work.vuoti.business_request.titolo": "Ancora nessuna richiesta",
  "work.vuoti.business_request.testo":
    "Una richiesta è la proposta di un lavoro o di un investimento: da qui passa alla valutazione e alla decisione.",
  "work.vuoti.business_request.azione": "Crea la prima richiesta",
  "work.vuoti.risk.titolo": "Nessun rischio registrato",
  "work.vuoti.risk.testo":
    "Il registro tiene i rischi con probabilità, impatto e trattamento. Registra il primo, anche solo da rivedere.",
  "work.vuoti.risk.azione": "Registra il primo rischio",
  "work.vuoti.incident.titolo": "Nessun incidente registrato",
  "work.vuoti.incident.testo":
    "Qui si apre un incidente quando qualcosa si rompe: scadenze e notifiche alle autorità partono da lì.",
  "work.vuoti.incident.azione": "Vai agli incidenti",
  "work.vuoti.control.titolo": "Nessun controllo",
  "work.vuoti.control.testo":
    "Un controllo è ciò che fate per rispettare un requisito normativo, con le sue evidenze. Si crea dalla conformità.",
  "work.vuoti.control.azione": "Vai ai controlli",
  "work.vuoti.page.titolo": "Nessun documento",
  "work.vuoti.page.testo":
    "I documenti stanno negli spazi di documentazione: runbook, decisioni di architettura, policy.",
  "work.vuoti.page.azione": "Vai ai documenti",
  "work.vuoti.application.titolo": "Nessuna applicazione",
  "work.vuoti.application.testo":
    "Il catalogo delle applicazioni serve a collegare richieste, rischi, controlli e rilasci a ciò che usate davvero.",
  "work.vuoti.application.azione": "Vai al catalogo",
  "work.vuoti.logical_asset.titolo": "Nessun asset",
  "work.vuoti.logical_asset.testo": "Gli asset sono i sistemi, i dati e i servizi su cui poggiano le applicazioni.",
  "work.vuoti.logical_asset.azione": "Vai al catalogo",
  "work.vuoti.impact.titolo": "Nessun impatto",
  "work.vuoti.impact.testo":
    "Un impatto nasce quando una richiesta tocca un'applicazione o un team: compare qui da solo.",
  "work.vuoti.modello": "Oppure parti da un modello",

  "work.vuoti.board.titolo": "Il board è vuoto",
  "work.vuoti.board.testo":
    "Il lavoro compare qui quando un team lo prende in carico. Crea la prima storia dal backlog; se hai scritto un filtro, toglilo.",
  "work.vuoti.board.azione": "Vai al backlog",

  "work.vuoti.rischi.titolo": "Nessun rischio aperto",
  "work.vuoti.rischi.testo":
    "Il registro tiene i rischi con probabilità, impatto e trattamento. Registra il primo, anche solo da rivedere.",
  "work.vuoti.rischi.azione": "Registra il primo rischio",

  "work.vuoti.conformita.modello": "Parti da un modello",

  "work.vuoti.documenti.titolo": "Nessuno spazio di documentazione",
  "work.vuoti.documenti.testo":
    "Uno spazio raccoglie le pagine di un gruppo di lavoro. Runbook, decisioni di architettura e policy hanno già i loro template.",
  "work.vuoti.documenti.azione": "Crea il primo spazio",
} satisfies Source;
