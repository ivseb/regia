// Correggere un rilascio già uscito: collegare o cambiare il change, annullare la registrazione a mano
// (pages/devsecops/CorreggiRilascio.tsx; server: devsecops/release_void.go).
import type { Source } from "../types";

export default {
  "rilasci.correggi.collega": "Collega un change",
  "rilasci.correggi.cambia": "Cambia il change",
  "rilasci.correggi.titoloCollega": "Collega un change a questo rilascio",
  "rilasci.correggi.titoloCambia": "Cambia il change di questo rilascio",
  "rilasci.correggi.richiesta": "Richiesta (facoltativa)",
  "rilasci.correggi.nota":
    "Il change si scrive sul rilascio e sui deploy della stessa versione. Le decisioni del gate già prese non cambiano: restano quelle di allora, con il change di allora.",
  "rilasci.correggi.conferma": "Salva il change",
  "rilasci.correggi.annulla": "Annulla",
  "rilasci.correggi.adesso": "Adesso è {change}: scegli quello giusto.",
  "rilasci.correggi.serveChange": "Scegli un change o scrivi il numero.",
  "rilasci.annullaReg.apri": "Annulla questa registrazione",
  "rilasci.annullaReg.titolo": "Annullare la registrazione di questo rilascio?",
  "rilasci.annullaReg.testo":
    "Il rilascio non risulta più uscito: sparisce dall'elenco e da ciò che gira in produzione, e il piano torna «pianificato», pronto per essere registrato di nuovo. Il change e le decisioni del gate restano come sono. Si annulla solo ciò che è stato registrato a mano.",
  "rilasci.annullaReg.motivo": "Perché si annulla",
  "rilasci.annullaReg.conferma": "Sì, annulla la registrazione",
  "rilasci.annullaReg.no": "Non annullare",
  "rilasci.annullaReg.fatta": "Registrazione annullata da {nome} il {quando}: {motivo}",
} satisfies Source;
