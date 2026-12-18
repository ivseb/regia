// Testi dei gruppi di chiavi «ea.order.».
import type { Source } from "../types";

export default {
  "ea.order.gruppoCatalogo": "Catalogo",
  "ea.order.gruppoAnalisi": "Analisi",
  "ea.order.impostazioni": "Impostazioni dell'architettura",
  "ea.order.impostazioniBreve": "Impostazioni",
  "ea.order.impostazioniIntro":
    "Qui si configura ciò che le pagine di lavoro usano ma che si cambia di rado: i tipi di relazione tra gli elementi, il catalogo delle tecnologie e le soglie dell'analisi.",
  "ea.order.impostazioniPermesso":
    "Per vedere e cambiare le impostazioni serve il permesso di modifica dell'architettura.",
  "ea.order.siSblocca": "Compilandola si sblocca:",
  "ea.order.aggiungiPrimaMano": "Aggiungi la prima a mano",
  "ea.order.importaCsv": "Importa da CSV",
  "ea.order.esempio": "Esempio di due righe (copialo in un file .csv)",
  "ea.order.copiaEsempio": "Copia l'esempio",
  "ea.order.chiediChiCura":
    "Per cominciare serve chi può modificare l'architettura: chiedilo al referente dell'architettura.",
  "ea.order.tipiRimando": "I tipi di relazione si gestiscono in {link}.",
  "ea.order.tecnologieRimando": "Il catalogo delle tecnologie e le soglie si gestiscono in {link}.",
  "ea.order.deps.vuotaTitolo": "Nessuna dipendenza dichiarata",
  "ea.order.deps.vuotaCosa":
    "Una dipendenza dice che un'applicazione ne chiama un'altra, ne legge i dati o le manda eventi. Serve a sapere chi viene toccato se qualcosa si ferma.",
  "ea.order.deps.vuotaSblocca":
    "l'analisi d'impatto nella mappa (oggi mostra solo «è composto da»), i collegamenti nei diagrammi C4 e l'elenco dei dipendenti nella scheda di ogni applicazione.",
  "ea.order.cap.vuotaTitolo": "Nessuna capability definita",
  "ea.order.cap.vuotaCosa":
    "Una capability è una cosa che l'organizzazione sa fare (per esempio «Pagamenti»), a prescindere da come la fa. Si collega alle applicazioni che la sostengono.",
  "ea.order.cap.vuotaSblocca":
    "la copertura (dove manca un'applicazione e dove ce ne sono troppe), l'analisi d'impatto sulla continuità (BIA) e la lettura della mappa per funzioni di business.",
  "ea.order.rat.doveSiValuta": "Si valuta dalla scheda di ogni applicazione.",
  "ea.order.rat.daValutare": {
    one: "{count} applicazione da valutare",
    other: "{count} applicazioni da valutare",
  },
  "ea.order.rat.comeSiValuta":
    "La valutazione TIME (tollerare, investire, migrare, eliminare) si dà dalla scheda di ogni applicazione: apri il nome qui sotto.",
  "ea.order.rat.vaiTabella": "Oppure valutale subito nella tabella più in basso.",
  "ea.order.rat.eAltre": "e altre {count}",
  "ea.order.rat.tecVuotaTitolo": "Nessuna tecnologia nel catalogo",
  "ea.order.rat.tecVuotaCosa":
    "Le tecnologie sono linguaggi, framework, prodotti e database con le date di fine supporto. Si creano una volta nel catalogo e poi si assegnano dalla scheda di ogni applicazione.",
  "ea.order.rat.tecVuotaSblocca": "le scadenze di fine supporto in questa pagina e i database nei diagrammi C4.",
  "ea.order.rat.tecAggiungi": "Aggiungi la prima tecnologia",
  "ea.order.sezione.senzaDipendenze":
    "Nessuna dipendenza dichiarata: i diagrammi e l'analisi d'impatto di questa applicazione restano vuoti.",
  "ea.order.sezione.noCatalogo": "Nessuna tecnologia nel catalogo: aggiungile da {link}.",
  "ea.order.mappa.unTipo":
    "In questa mappa c'è un solo tipo di collegamento («{type}»). Le dipendenze tra applicazioni (chiamate, dati, eventi) si dichiarano in Dipendenze: senza, l'analisi d'impatto resta vuota.",
  "ea.order.mappa.nessunCollegamento":
    "Nella mappa non c'è nessun collegamento: senza dipendenze l'analisi d'impatto resta vuota.",
  "ea.order.mappa.vaiDipendenze": "Vai a Dipendenze",
} satisfies Source;
