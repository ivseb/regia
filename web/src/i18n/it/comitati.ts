// Comitati (verifica di usabilità, terza ondata): organo preciso in «Chi approva» (G9), seduta modificabile
// e annullata con la motivazione (G10), decisioni corrette e rettificate (G11), condizioni come voci (G12).
import type { Source } from "../types";

export default {
  // G9 · «Chi approva»
  "comitati.organi.ambiguo": "Ci sono più organi di questo tipo ({names}): scegli quale decide.",
  "comitati.organi.ambiguoBreve": "più organi: scegli quale",
  "comitati.organi.ambiguoAvviso":
    "Questo iter indica un tipo di organo, non un organo preciso, e gli organi di quel tipo sono più d'uno ({names}). Oggi decide il primo in ordine di nome. Apri «Modifica» e scegli quale organo decide.",
  "comitati.organi.o": " o ",

  // G10 · seduta
  "comitati.seduta.modifica": "Modifica",
  "comitati.seduta.modificaTitolo": "Data, ora e luogo della seduta",
  "comitati.seduta.modificaAiuto":
    "Ordine del giorno e presenze restano come sono. Le richieste all'ordine del giorno segnano lo spostamento nella loro storia.",
  "comitati.seduta.salva": "Salva le modifiche",
  "comitati.seduta.lascia": "Lascia com'è",
  "comitati.seduta.inizia": "Inizia la seduta",
  "comitati.seduta.iniziaDomanda":
    "Iniziare la seduta adesso? Da quel momento si registrano presenze e decisioni, e la seduta non torna pianificata.",
  "comitati.seduta.iniziaConferma": "Sì, inizia la seduta",
  "comitati.seduta.nonOra": "Non ora",
  "comitati.seduta.annulla": "Annulla la seduta…",
  "comitati.seduta.annullaDomanda":
    "Annullare la seduta? Non si può riaprire: per riunire di nuovo l'organo se ne pianifica un'altra. Le richieste ancora da decidere tornano tra le proposte.",
  "comitati.seduta.annullaPerche": "Perché la annulli",
  "comitati.seduta.annullaAiuto": "Resta nella seduta e nella storia delle richieste all'ordine del giorno.",
  "comitati.seduta.annullaConferma": "Annulla la seduta",
  "comitati.seduta.nonAnnullare": "Non annullare",
  "comitati.seduta.annullata": "Annullata il {when} da {by}: «{reason}»",

  // G11 · correzione e rettifica
  "comitati.correggi.apri": "Correggi la decisione…",
  "comitati.correggi.apriRettifica": "Rettifica la decisione…",
  "comitati.correggi.aiuto":
    "Sostituisci la decisione registrata per errore con quella giusta. Se aveva già fatto avanzare o respingere la richiesta, la richiesta torna in approvazione e riceve l'esito giusto.",
  "comitati.correggi.aiutoRettifica":
    "Il verbale è approvato e non cambia: la rettifica è un atto nuovo, a tua firma come presidente, che rimanda a questa decisione. La richiesta riceve l'esito giusto.",
  "comitati.correggi.ora": "Decisione registrata: {outcome}.",
  "comitati.correggi.esito": "Decisione giusta",
  "comitati.correggi.scegli": "Scegli…",
  "comitati.correggi.perche": "Perché la correggi",
  "comitati.correggi.perchePh": "Per esempio: il comitato aveva rinviato, è stata registrata per errore come approvata",
  "comitati.correggi.conferma": "Correggi la decisione",
  "comitati.correggi.confermaRettifica": "Registra la rettifica",
  "comitati.correggi.lascia": "Lascia com'è",
  "comitati.correggi.rettificata": "rettificata",
  "comitati.correggi.storiaTitolo": "Correzioni della decisione",
  "comitati.correggi.storia.correction": "Corretta da {by} il {when}: era «{from}», ora «{to}». Perché: {reason}",
  "comitati.correggi.storia.rectification":
    "Rettificata dopo il verbale da {by} il {when}: ora «{to}», nel verbale «{from}». Perché: {reason}",

  // G12 · condizioni
  "comitati.condizioni.titolo": "Condizioni",
  "comitati.condizioni.aiuto":
    "Ognuna diventa una voce da seguire, con chi la deve soddisfare e la scadenza. Senza responsabile va a chi ha chiesto l'approvazione.",
  "comitati.condizioni.testo": "Condizione {n}",
  "comitati.condizioni.responsabile": "Chi la soddisfa",
  "comitati.condizioni.chiHaChiesto": "Chi ha chiesto l'approvazione",
  "comitati.condizioni.scadenza": "Entro",
  "comitati.condizioni.aggiungi": "Aggiungi una condizione",
  "comitati.condizioni.togli": "Togli",
  "comitati.condizioni.togliN": "Togli la condizione {n}",
  "comitati.condizioni.unaPerRiga":
    "Una condizione per riga: ognuna diventa una voce da seguire, a carico di chi ha chiesto l'approvazione.",
  "comitati.condizioni.elenco": "Condizioni da soddisfare",
  "comitati.condizioni.conteggio": { one: "{met} di {count} soddisfatta", other: "{met} di {count} soddisfatte" },
  "comitati.condizioni.di": "a carico di {name}",
  "comitati.condizioni.nessuno": "senza responsabile",
  "comitati.condizioni.entro": "entro il {date}",
  "comitati.condizioni.scaduta": "scaduta il {date}",
  "comitati.condizioni.soddisfatta": "soddisfatta da {by} il {when}",
  "comitati.condizioni.segna": "Segna come soddisfatta",
  "comitati.condizioni.nota": "Come è stata soddisfatta (facoltativo)",
  "comitati.condizioni.conferma": "Segna come soddisfatta",
  "comitati.condizioni.lasciaAperta": "Lascia aperta",
  "comitati.condizioni.riapri": "Riapri",
  "comitati.condizioni.cambia": "Cambia responsabile o scadenza",
  "comitati.condizioni.salva": "Salva",
  "comitati.condizioni.lascia": "Lascia com'è",

  // «Da fare»
  "comitati.dafare.titolo": "Condizioni da soddisfare",
  "comitati.dafare.aiuto":
    "Le condizioni poste da chi ha approvato, a tuo carico. Si segnano come soddisfatte dalla richiesta.",
  "comitati.dafare.postaDa": "posta da {name}",
  "comitati.dafare.apri": "Apri la richiesta",

  // Storia della richiesta
  "comitati.storia.riaperta": "ha corretto la decisione «{decision}» dell'approvazione ({stage}), motivo «{reason}»",
  "comitati.storia.condizioneSoddisfatta": "ha segnato come soddisfatta la condizione «{condition}»",
  "comitati.storia.condizioneRiaperta": "ha riaperto la condizione «{condition}»",
  "comitati.storia.sedutaSpostata": "ha spostato la seduta di {body} al {when}",
  "comitati.storia.sedutaAnnullata": "ha annullato la seduta di {body} del {when}, motivo «{reason}»",
  "comitati.storia.decisioneCorretta":
    "ha corretto la decisione di {body} nella seduta del {when}: ora {outcome}, motivo «{reason}»",
  "comitati.storia.decisioneRettificata":
    "ha rettificato dopo il verbale la decisione di {body} nella seduta del {when}: ora {outcome}, motivo «{reason}»",
} satisfies Source;
