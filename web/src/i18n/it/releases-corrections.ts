// Correggere un rilascio già uscito: collegare o cambiare il change, annullare la registrazione a mano
// (pages/devsecops/FixRelease.tsx; server: devsecops/release_void.go).
import type { Source } from "../types";

export default {
  "releases.fix.collega": "Collega un change",
  "releases.fix.cambia": "Cambia il change",
  "releases.fix.titleLink": "Collega un change a questo rilascio",
  "releases.fix.titleChange": "Cambia il change di questo rilascio",
  "releases.fix.richiesta": "Richiesta (facoltativa)",
  "releases.fix.nota":
    "Il change si scrive sul rilascio e sui deploy della stessa versione. Le decisioni del gate già prese non cambiano: restano quelle di allora, con il change di allora.",
  "releases.fix.conferma": "Salva il change",
  "releases.fix.annulla": "Annulla",
  "releases.fix.now": "Adesso è {change}: scegli quello giusto.",
  "releases.fix.serveChange": "Scegli un change o scrivi il numero.",
  "releases.cancelReg.open": "Annulla questa registrazione",
  "releases.cancelReg.titolo": "Annullare la registrazione di questo rilascio?",
  "releases.cancelReg.testo":
    "Il rilascio non risulta più uscito: sparisce dall'elenco e da ciò che gira in produzione, e il piano torna «pianificato», pronto per essere registrato di nuovo. Il change e le decisioni del gate restano come sono. Si annulla solo ciò che è stato registrato a mano.",
  "releases.cancelReg.motivo": "Perché si annulla",
  "releases.cancelReg.conferma": "Sì, annulla la registrazione",
  "releases.cancelReg.no": "Non annullare",
  "releases.cancelReg.fatta": "Registrazione annullata da {nome} il {quando}: {motivo}",
} satisfies Source;
