// Area Architettura: ordine di lavoro (Catalogo → Analisi), stati vuoti che spiegano, impostazioni.
import type { Source } from "../types";

export default {
  "altro.eaordine.gruppoCatalogo": "Catalogo",
  "altro.eaordine.gruppoAnalisi": "Analisi",
  "altro.eaordine.impostazioni": "Impostazioni dell'architettura",
  "altro.eaordine.impostazioniBreve": "Impostazioni",
  "altro.eaordine.impostazioniIntro":
    "Qui si configura ciò che le pagine di lavoro usano ma che si cambia di rado: i tipi di relazione tra gli elementi, il catalogo delle tecnologie e le soglie dell'analisi.",
  "altro.eaordine.impostazioniPermesso":
    "Per vedere e cambiare le impostazioni serve il permesso di modifica dell'architettura.",
  "altro.eaordine.siSblocca": "Compilandola si sblocca:",
  "altro.eaordine.aggiungiPrimaMano": "Aggiungi la prima a mano",
  "altro.eaordine.importaCsv": "Importa da CSV",
  "altro.eaordine.esempio": "Esempio di due righe (copialo in un file .csv)",
  "altro.eaordine.copiaEsempio": "Copia l'esempio",
  "altro.eaordine.chiediChiCura":
    "Per cominciare serve chi può modificare l'architettura: chiedilo al referente dell'architettura.",
  "altro.eaordine.tipiRimando": "I tipi di relazione si gestiscono in {link}.",
  "altro.eaordine.tecnologieRimando": "Il catalogo delle tecnologie e le soglie si gestiscono in {link}.",
  "altro.eaordine.deps.vuotaTitolo": "Nessuna dipendenza dichiarata",
  "altro.eaordine.deps.vuotaCosa":
    "Una dipendenza dice che un'applicazione ne chiama un'altra, ne legge i dati o le manda eventi. Serve a sapere chi viene toccato se qualcosa si ferma.",
  "altro.eaordine.deps.vuotaSblocca":
    "l'analisi d'impatto nella mappa (oggi mostra solo «è composto da»), i collegamenti nei diagrammi C4 e l'elenco dei dipendenti nella scheda di ogni applicazione.",
  "altro.eaordine.cap.vuotaTitolo": "Nessuna capability definita",
  "altro.eaordine.cap.vuotaCosa":
    "Una capability è una cosa che l'organizzazione sa fare (per esempio «Pagamenti»), a prescindere da come la fa. Si collega alle applicazioni che la sostengono.",
  "altro.eaordine.cap.vuotaSblocca":
    "la copertura (dove manca un'applicazione e dove ce ne sono troppe), l'analisi d'impatto sulla continuità (BIA) e la lettura della mappa per funzioni di business.",
  "altro.eaordine.rat.doveSiValuta": "Si valuta dalla scheda di ogni applicazione.",
  "altro.eaordine.rat.daValutare": {
    one: "{count} applicazione da valutare",
    other: "{count} applicazioni da valutare",
  },
  "altro.eaordine.rat.comeSiValuta":
    "La valutazione TIME (tollerare, investire, migrare, eliminare) si dà dalla scheda di ogni applicazione: apri il nome qui sotto.",
  "altro.eaordine.rat.vaiTabella": "Oppure valutale subito nella tabella più in basso.",
  "altro.eaordine.rat.eAltre": "e altre {count}",
  "altro.eaordine.rat.tecVuotaTitolo": "Nessuna tecnologia nel catalogo",
  "altro.eaordine.rat.tecVuotaCosa":
    "Le tecnologie sono linguaggi, framework, prodotti e database con le date di fine supporto. Si creano una volta nel catalogo e poi si assegnano dalla scheda di ogni applicazione.",
  "altro.eaordine.rat.tecVuotaSblocca": "le scadenze di fine supporto in questa pagina e i database nei diagrammi C4.",
  "altro.eaordine.rat.tecAggiungi": "Aggiungi la prima tecnologia",
  "altro.eaordine.sezione.senzaDipendenze":
    "Nessuna dipendenza dichiarata: i diagrammi e l'analisi d'impatto di questa applicazione restano vuoti.",
  "altro.eaordine.sezione.noCatalogo": "Nessuna tecnologia nel catalogo: aggiungile da {link}.",
  "altro.eaordine.mappa.unTipo":
    "In questa mappa c'è un solo tipo di collegamento («{type}»). Le dipendenze tra applicazioni (chiamate, dati, eventi) si dichiarano in Dipendenze: senza, l'analisi d'impatto resta vuota.",
  "altro.eaordine.mappa.nessunCollegamento":
    "Nella mappa non c'è nessun collegamento: senza dipendenze l'analisi d'impatto resta vuota.",
  "altro.eaordine.mappa.vaiDipendenze": "Vai a Dipendenze",
} satisfies Source;
