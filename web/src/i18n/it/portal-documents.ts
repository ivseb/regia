// Portale: i documenti da scrivere (pages/PortalDocuments.tsx). Chi il piano documentale indica come autore scrive
// la sola pagina del suo documento. Le chiavi iniziano con «portal.»: vedi web/src/i18n/GLOSSARIO.md.
import type { Source } from "../types";

export default {
  "portal.documenti.path": "Portale · Documenti da scrivere",
  "portal.documenti.title": "Documento da scrivere",
  "portal.documenti.back": "← Torna al portale",
  "portal.documenti.notFound": "Questo documento non c'è o non sei tu a doverlo scrivere.",
  "portal.documenti.fase": "fase {phase}",
  "portal.documenti.versione": "versione {n}",
  "portal.documenti.chiApprova": "chi lo approva",
  "portal.documenti.stato.daScrivere": "Da scrivere",
  "portal.documenti.stato.inRevisione": "In revisione",
  "portal.documenti.stato.approvato": "Approvato",
  "portal.documenti.stato.nuovaVersione": "Nuova versione in bozza",
  "portal.documenti.stato.completato": "Completato",
  "portal.documenti.home.title": "Documenti da scrivere",
  "portal.documenti.home.count": "{open} da scrivere su {total}",
  "portal.documenti.home.showAll": "Mostra tutti ({count})",
  "portal.documenti.home.intro":
    "Il progetto chiede questi documenti e sei tu a scriverli. Quando un documento è pronto, mandalo in revisione.",
  "portal.documenti.home.write": "Scrivi",
  "portal.documenti.home.open": "Apri",
  "portal.documenti.home.openNamed": "Apri il documento {name}",
  "portal.documenti.sit.daScrivere":
    "Scrivi il documento e, quando è pronto, mandalo in revisione. Lo approva: {approvers}.",
  "portal.documenti.sit.inRevisione":
    "È in revisione. Lo approva: {approvers}. Finché non c'è la decisione non si modifica.",
  "portal.documenti.sit.approvato":
    "Approvato: vale la versione {n}. Se lo modifichi si apre una nuova versione da approvare, e intanto resta in vigore quella approvata.",
  "portal.documenti.sit.respinto": "Rimandato indietro da {who} il {date}. Correggilo e mandalo di nuovo in revisione.",
  "portal.documenti.sit.senzaApprovatori":
    "Questo documento non ha chi lo approva: quando è pronto, segnalo completato.",
  "portal.documenti.sit.nuovaVersione":
    "Stai scrivendo una nuova versione: intanto resta in vigore la versione {n} approvata. Quando è pronta, mandala in revisione. La approva: {approvers}.",
  "portal.documenti.sit.completato": "Completato.",
  "portal.documenti.lock.altro": "{name} sta modificando il documento (fino alle {time}).",
  "portal.documenti.lock.subentra": "Continua tu",
  "portal.documenti.testo": "Testo",
  "portal.documenti.vuoto": "Il documento è ancora vuoto.",
  "portal.documenti.inVigore": "In vigore resta la versione approvata {n} del {date}.",
  "portal.documenti.azioni": "Cosa puoi fare",
  "portal.documenti.scrivi": "Scrivi il documento",
  "portal.documenti.modifica": "Modifica",
  "portal.documenti.manda": "Manda in revisione",
  "portal.documenti.completa": "Segna completato",
  "portal.documenti.commento": "Messaggio per chi lo approva (facoltativo)",
  "portal.documenti.commentoAiuto": "Per esempio cosa è cambiato rispetto alla versione precedente.",
  "portal.documenti.primaScrivi": "Prima scrivi e salva il testo: poi potrai mandarlo in revisione.",
  "portal.documenti.bloccato": "Perché non si può ancora mandare in revisione",
  "portal.documenti.sentDone": "Mandato in revisione. Lo approva: {approvers}. Ti arriva una notifica quando decidono.",
  "portal.documenti.completedDone": "Documento completato.",
  "portal.documenti.editor.title": "Scrivi il documento",
  "portal.documenti.editor.intro":
    "Scrivi a blocchi: con «/» inserisci un titolo, un elenco, una tabella o un avviso. Il testo si salva quando premi «Salva»; nel frattempo resta una bozza in questo browser.",
  "portal.documenti.editor.bozzaRipresa": "Ho ripreso il testo che non avevi salvato.",
  "portal.documenti.editor.nota": "Nota della versione (facoltativa)",
  "portal.documenti.editor.notaEsempio": "Per esempio: aggiunti i casi del cliente moroso",
  "portal.documenti.editor.salva": "Salva",
  "portal.documenti.editor.annulla": "Annulla",
} satisfies Source;
