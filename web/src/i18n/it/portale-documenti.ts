// Portale: i documenti da scrivere (pages/PortalDocuments.tsx). Chi il piano documentale indica come autore scrive
// la sola pagina del suo documento. Le chiavi iniziano con «portale.»: vedi web/src/i18n/GLOSSARIO.md.
import type { Source } from "../types";

export default {
  "portale.documenti.path": "Portale · Documenti da scrivere",
  "portale.documenti.title": "Documento da scrivere",
  "portale.documenti.back": "← Torna al portale",
  "portale.documenti.notFound": "Questo documento non c'è o non sei tu a doverlo scrivere.",
  "portale.documenti.fase": "fase {phase}",
  "portale.documenti.versione": "versione {n}",
  "portale.documenti.chiApprova": "chi lo approva",
  "portale.documenti.stato.daScrivere": "Da scrivere",
  "portale.documenti.stato.inRevisione": "In revisione",
  "portale.documenti.stato.approvato": "Approvato",
  "portale.documenti.stato.nuovaVersione": "Nuova versione in bozza",
  "portale.documenti.stato.completato": "Completato",
  "portale.documenti.home.title": "Documenti da scrivere",
  "portale.documenti.home.count": "{open} da scrivere su {total}",
  "portale.documenti.home.showAll": "Mostra tutti ({count})",
  "portale.documenti.home.intro":
    "Il progetto chiede questi documenti e sei tu a scriverli. Quando un documento è pronto, mandalo in revisione.",
  "portale.documenti.home.write": "Scrivi",
  "portale.documenti.home.open": "Apri",
  "portale.documenti.home.openNamed": "Apri il documento {name}",
  "portale.documenti.sit.daScrivere":
    "Scrivi il documento e, quando è pronto, mandalo in revisione. Lo approva: {approvers}.",
  "portale.documenti.sit.inRevisione":
    "È in revisione. Lo approva: {approvers}. Finché non c'è la decisione non si modifica.",
  "portale.documenti.sit.approvato":
    "Approvato: vale la versione {n}. Se lo modifichi si apre una nuova versione da approvare, e intanto resta in vigore quella approvata.",
  "portale.documenti.sit.respinto":
    "Rimandato indietro da {who} il {date}. Correggilo e mandalo di nuovo in revisione.",
  "portale.documenti.sit.senzaApprovatori":
    "Questo documento non ha chi lo approva: quando è pronto, segnalo completato.",
  "portale.documenti.sit.nuovaVersione":
    "Stai scrivendo una nuova versione: intanto resta in vigore la versione {n} approvata. Quando è pronta, mandala in revisione. La approva: {approvers}.",
  "portale.documenti.sit.completato": "Completato.",
  "portale.documenti.lock.altro": "{name} sta modificando il documento (fino alle {time}).",
  "portale.documenti.lock.subentra": "Continua tu",
  "portale.documenti.testo": "Testo",
  "portale.documenti.vuoto": "Il documento è ancora vuoto.",
  "portale.documenti.inVigore": "In vigore resta la versione approvata {n} del {date}.",
  "portale.documenti.azioni": "Cosa puoi fare",
  "portale.documenti.scrivi": "Scrivi il documento",
  "portale.documenti.modifica": "Modifica",
  "portale.documenti.manda": "Manda in revisione",
  "portale.documenti.completa": "Segna completato",
  "portale.documenti.commento": "Messaggio per chi lo approva (facoltativo)",
  "portale.documenti.commentoAiuto": "Per esempio cosa è cambiato rispetto alla versione precedente.",
  "portale.documenti.primaScrivi": "Prima scrivi e salva il testo: poi potrai mandarlo in revisione.",
  "portale.documenti.bloccato": "Perché non si può ancora mandare in revisione",
  "portale.documenti.sentDone":
    "Mandato in revisione. Lo approva: {approvers}. Ti arriva una notifica quando decidono.",
  "portale.documenti.completedDone": "Documento completato.",
  "portale.documenti.editor.title": "Scrivi il documento",
  "portale.documenti.editor.intro":
    "Scrivi a blocchi: con «/» inserisci un titolo, un elenco, una tabella o un avviso. Il testo si salva quando premi «Salva»; nel frattempo resta una bozza in questo browser.",
  "portale.documenti.editor.bozzaRipresa": "Ho ripreso il testo che non avevi salvato.",
  "portale.documenti.editor.nota": "Nota della versione (facoltativa)",
  "portale.documenti.editor.notaEsempio": "Per esempio: aggiunti i casi del cliente moroso",
  "portale.documenti.editor.salva": "Salva",
  "portale.documenti.editor.annulla": "Annulla",
} satisfies Source;
