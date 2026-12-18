// Norme a cui è soggetta l'organizzazione, conferma dei passaggi del rischio e testi dell'incidente. Chiavi «rischi.norme.».
import type { Source } from "../types";

export default {
  "rischi.norme.conf.titolo": "Conformità: evidenze",
  "rischi.norme.conf.preavviso": "Giorni di preavviso",
  "rischi.norme.conf.preavvisoAiuto": "Quanti giorni prima della scadenza un'evidenza si segnala (da 0 a 365).",
  "rischi.norme.conf.durata": "Durata predefinita (giorni)",
  "rischi.norme.conf.durataAiuto": "Per quanto vale un'evidenza nuova se non si indica altro (da 1 a 1825).",
  "rischi.norme.dora": "DORA",
  "rischi.norme.critica": "Funzione critica",
  "rischi.norme.criticoBreve": "critico",
  "rischi.norme.criticoDora": "critico · DORA",
  "rischi.norme.soloCritiche": "solo funzioni critiche",
  "rischi.norme.soloCriticheDora": "solo funzioni critiche (DORA)",
  "rischi.norme.titolo": "A quali norme è soggetta l'organizzazione",
  "rischi.norme.intro": "Questa scelta decide quali etichette, schemi e moduli di notifica compaiono in Regia.",
  "rischi.norme.dora.label": "DORA (entità finanziarie, assicurazioni, intermediari)",
  "rischi.norme.dora.aiuto":
    "Se la attivi: le applicazioni con funzione critica portano l'etichetta «DORA», gli incidenti si classificano anche con lo schema DORA e la notifica chiede il codice LEI e il tipo di entità finanziaria. Se la spegni: restano le funzioni critiche, senza il nome della norma, e lo schema DORA degli incidenti si disattiva. Le notifiche già create non cambiano.",
  "rischi.norme.salva": "Salva la scelta",
  "rischi.norme.salvata": "Scelta salvata.",
  "rischi.norme.soloAdmin": "Solo chi amministra i rischi può cambiare questa scelta.",
  "rischi.norme.conferma.titolo.assessed": "Segnare il rischio come valutato?",
  "rischi.norme.conferma.titolo.treatment": "Mettere il rischio in trattamento?",
  "rischi.norme.conferma.nota": "Nota (facoltativa)",
  "rischi.norme.conferma.ok": "Conferma",
  "rischi.norme.conferma.annulla": "Annulla",
  "rischi.norme.conferma.aiuto": "Il passaggio resta nella cronologia del rischio, con la tua nota se la scrivi.",
  "rischi.norme.inc.faseRisolto": " Ora avvia il postmortem o chiudi l'incidente.",
  "rischi.norme.rimedio.postmortem": "Compila il postmortem",
  "rischi.norme.rimedio.notifiche": "Apri le notifiche",
} satisfies Source;
