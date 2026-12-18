// Comitati: organo preciso in «Chi approva», seduta modificabile
// e annullata con la motivazione, decisioni corrette e rettificate, condizioni come voci.
import type { Source } from "../types";

export default {
  // «Chi approva»
  "committees.organi.ambiguo": "Ci sono più organi di questo tipo ({names}): scegli quale decide.",
  "committees.organi.ambiguoBreve": "più organi: scegli quale",
  "committees.organi.ambiguoAvviso":
    "Questo iter indica un tipo di organo, non un organo preciso, e gli organi di quel tipo sono più d'uno ({names}). Oggi decide il primo in ordine di nome. Apri «Modifica» e scegli quale organo decide.",
  "committees.organi.o": " o ",

  // seduta
  "committees.seduta.modifica": "Modifica",
  "committees.seduta.modificaTitolo": "Data, ora e luogo della seduta",
  "committees.seduta.modificaAiuto":
    "Ordine del giorno e presenze restano come sono. Le richieste all'ordine del giorno segnano lo spostamento nella loro storia.",
  "committees.seduta.salva": "Salva le modifiche",
  "committees.seduta.lascia": "Lascia com'è",
  "committees.seduta.inizia": "Inizia la seduta",
  "committees.seduta.iniziaDomanda":
    "Iniziare la seduta adesso? Da quel momento si registrano presenze e decisioni, e la seduta non torna pianificata.",
  "committees.seduta.iniziaConferma": "Sì, inizia la seduta",
  "committees.seduta.nonOra": "Non ora",
  "committees.seduta.annulla": "Annulla la seduta…",
  "committees.seduta.annullaDomanda":
    "Annullare la seduta? Non si può riaprire: per riunire di nuovo l'organo se ne pianifica un'altra. Le richieste ancora da decidere tornano tra le proposte.",
  "committees.seduta.annullaPerche": "Perché la annulli",
  "committees.seduta.annullaAiuto": "Resta nella seduta e nella storia delle richieste all'ordine del giorno.",
  "committees.seduta.annullaConferma": "Annulla la seduta",
  "committees.seduta.nonAnnullare": "Non annullare",
  "committees.seduta.annullata": "Annullata il {when} da {by}: «{reason}»",

  // correzione e rettifica
  "committees.correggi.apri": "Correggi la decisione…",
  "committees.correggi.apriRettifica": "Rettifica la decisione…",
  "committees.correggi.aiuto":
    "Sostituisci la decisione registrata per errore con quella giusta. Se aveva già fatto avanzare o respingere la richiesta, la richiesta torna in approvazione e riceve l'esito giusto.",
  "committees.correggi.aiutoRettifica":
    "Il verbale è approvato e non cambia: la rettifica è un atto nuovo, a tua firma come presidente, che rimanda a questa decisione. La richiesta riceve l'esito giusto.",
  "committees.correggi.ora": "Decisione registrata: {outcome}.",
  "committees.correggi.esito": "Decisione giusta",
  "committees.correggi.scegli": "Scegli…",
  "committees.correggi.perche": "Perché la correggi",
  "committees.correggi.perchePh":
    "Per esempio: il comitato aveva rinviato, è stata registrata per errore come approvata",
  "committees.correggi.conferma": "Correggi la decisione",
  "committees.correggi.confermaRettifica": "Registra la rettifica",
  "committees.correggi.lascia": "Lascia com'è",
  "committees.correggi.rettificata": "rettificata",
  "committees.correggi.storiaTitolo": "Correzioni della decisione",
  "committees.correggi.storia.correction": "Corretta da {by} il {when}: era «{from}», ora «{to}». Perché: {reason}",
  "committees.correggi.storia.rectification":
    "Rettificata dopo il verbale da {by} il {when}: ora «{to}», nel verbale «{from}». Perché: {reason}",

  // condizioni
  "committees.condizioni.titolo": "Condizioni",
  "committees.condizioni.aiuto":
    "Ognuna diventa una voce da seguire, con chi la deve soddisfare e la scadenza. Senza responsabile va a chi ha chiesto l'approvazione.",
  "committees.condizioni.testo": "Condizione {n}",
  "committees.condizioni.responsabile": "Chi la soddisfa",
  "committees.condizioni.chiHaChiesto": "Chi ha chiesto l'approvazione",
  "committees.condizioni.scadenza": "Entro",
  "committees.condizioni.aggiungi": "Aggiungi una condizione",
  "committees.condizioni.togli": "Togli",
  "committees.condizioni.togliN": "Togli la condizione {n}",
  "committees.condizioni.unaPerRiga":
    "Una condizione per riga: ognuna diventa una voce da seguire, a carico di chi ha chiesto l'approvazione.",
  "committees.condizioni.elenco": "Condizioni da soddisfare",
  "committees.condizioni.conteggio": { one: "{met} di {count} soddisfatta", other: "{met} di {count} soddisfatte" },
  "committees.condizioni.di": "a carico di {name}",
  "committees.condizioni.nessuno": "senza responsabile",
  "committees.condizioni.entro": "entro il {date}",
  "committees.condizioni.scaduta": "scaduta il {date}",
  "committees.condizioni.soddisfatta": "soddisfatta da {by} il {when}",
  "committees.condizioni.segna": "Segna come soddisfatta",
  "committees.condizioni.nota": "Come è stata soddisfatta (facoltativo)",
  "committees.condizioni.conferma": "Segna come soddisfatta",
  "committees.condizioni.lasciaAperta": "Lascia aperta",
  "committees.condizioni.riapri": "Riapri",
  "committees.condizioni.cambia": "Cambia responsabile o scadenza",
  "committees.condizioni.salva": "Salva",
  "committees.condizioni.lascia": "Lascia com'è",

  // «Da fare»
  "committees.dafare.titolo": "Condizioni da soddisfare",
  "committees.dafare.aiuto":
    "Le condizioni poste da chi ha approvato, a tuo carico. Si segnano come soddisfatte dalla richiesta.",
  "committees.dafare.postaDa": "posta da {name}",
  "committees.dafare.apri": "Apri la richiesta",

  // Storia della richiesta
  "committees.storia.riaperta": "ha corretto la decisione «{decision}» dell'approvazione ({stage}), motivo «{reason}»",
  "committees.storia.condizioneSoddisfatta": "ha segnato come soddisfatta la condizione «{condition}»",
  "committees.storia.condizioneRiaperta": "ha riaperto la condizione «{condition}»",
  "committees.storia.sedutaSpostata": "ha spostato la seduta di {body} al {when}",
  "committees.storia.sedutaAnnullata": "ha annullato la seduta di {body} del {when}, motivo «{reason}»",
  "committees.storia.decisioneCorretta":
    "ha corretto la decisione di {body} nella seduta del {when}: ora {outcome}, motivo «{reason}»",
  "committees.storia.decisioneRettificata":
    "ha rettificato dopo il verbale la decisione di {body} nella seduta del {when}: ora {outcome}, motivo «{reason}»",
} satisfies Source;
