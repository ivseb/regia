// Correggere un rilascio già uscito: collegare o cambiare il change, annullare la registrazione a mano
// (pages/devsecops/FixRelease.tsx; server: devsecops/release_void.go).
import type { Source } from "../types";

export default {
  "releases.correggi.collega": "Collega un change",
  "releases.correggi.cambia": "Cambia il change",
  "releases.correggi.titoloCollega": "Collega un change a questo rilascio",
  "releases.correggi.titoloCambia": "Cambia il change di questo rilascio",
  "releases.correggi.richiesta": "Richiesta (facoltativa)",
  "releases.correggi.nota":
    "Il change si scrive sul rilascio e sui deploy della stessa versione. Le decisioni del gate già prese non cambiano: restano quelle di allora, con il change di allora.",
  "releases.correggi.conferma": "Salva il change",
  "releases.correggi.annulla": "Annulla",
  "releases.correggi.adesso": "Adesso è {change}: scegli quello giusto.",
  "releases.correggi.serveChange": "Scegli un change o scrivi il numero.",
  "releases.annullaReg.apri": "Annulla questa registrazione",
  "releases.annullaReg.titolo": "Annullare la registrazione di questo rilascio?",
  "releases.annullaReg.testo":
    "Il rilascio non risulta più uscito: sparisce dall'elenco e da ciò che gira in produzione, e il piano torna «pianificato», pronto per essere registrato di nuovo. Il change e le decisioni del gate restano come sono. Si annulla solo ciò che è stato registrato a mano.",
  "releases.annullaReg.motivo": "Perché si annulla",
  "releases.annullaReg.conferma": "Sì, annulla la registrazione",
  "releases.annullaReg.no": "Non annullare",
  "releases.annullaReg.fatta": "Registrazione annullata da {nome} il {quando}: {motivo}",
} satisfies Source;
