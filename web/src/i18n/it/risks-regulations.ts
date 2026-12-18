// Norme a cui è soggetta l'organizzazione, conferma dei passaggi del rischio e testi dell'incidente. Chiavi «rischi.norme.».
import type { Source } from "../types";

export default {
  "risks.norme.conf.titolo": "Conformità: evidenze",
  "risks.norme.conf.preavviso": "Giorni di preavviso",
  "risks.norme.conf.preavvisoAiuto": "Quanti giorni prima della scadenza un'evidenza si segnala (da 0 a 365).",
  "risks.norme.conf.durata": "Durata predefinita (giorni)",
  "risks.norme.conf.durataAiuto": "Per quanto vale un'evidenza nuova se non si indica altro (da 1 a 1825).",
  "risks.norme.dora": "DORA",
  "risks.norme.critica": "Funzione critica",
  "risks.norme.criticoBreve": "critico",
  "risks.norme.criticoDora": "critico · DORA",
  "risks.norme.soloCritiche": "solo funzioni critiche",
  "risks.norme.soloCriticheDora": "solo funzioni critiche (DORA)",
  "risks.norme.titolo": "A quali norme è soggetta l'organizzazione",
  "risks.norme.intro": "Questa scelta decide quali etichette, schemi e moduli di notifica compaiono in Regia.",
  "risks.norme.dora.label": "DORA (entità finanziarie, assicurazioni, intermediari)",
  "risks.norme.dora.aiuto":
    "Se la attivi: le applicazioni con funzione critica portano l'etichetta «DORA», gli incidenti si classificano anche con lo schema DORA e la notifica chiede il codice LEI e il tipo di entità finanziaria. Se la spegni: restano le funzioni critiche, senza il nome della norma, e lo schema DORA degli incidenti si disattiva. Le notifiche già create non cambiano.",
  "risks.norme.salva": "Salva la scelta",
  "risks.norme.salvata": "Scelta salvata.",
  "risks.norme.soloAdmin": "Solo chi amministra i rischi può cambiare questa scelta.",
  "risks.norme.conferma.titolo.assessed": "Segnare il rischio come valutato?",
  "risks.norme.conferma.titolo.treatment": "Mettere il rischio in trattamento?",
  "risks.norme.conferma.nota": "Nota (facoltativa)",
  "risks.norme.conferma.ok": "Conferma",
  "risks.norme.conferma.annulla": "Annulla",
  "risks.norme.conferma.aiuto": "Il passaggio resta nella cronologia del rischio, con la tua nota se la scrivi.",
  "risks.norme.inc.faseRisolto": " Ora avvia il postmortem o chiudi l'incidente.",
  "risks.norme.rimedio.postmortem": "Compila il postmortem",
  "risks.norme.rimedio.notifiche": "Apri le notifiche",
} satisfies Source;
