// Comitati: organo preciso in «Chi approva», seduta modificabile
// e annullata con la motivazione, decisioni corrette e rettificate, condizioni come voci.
import type { Source } from "../types";

export default {
  // «Chi approva»
  "committees.organi.ambiguous": "Ci sono più organi di questo tipo ({names}): scegli quale decide.",
  "committees.organi.ambiguousShort": "più organi: scegli quale",
  "committees.organi.ambiguousWarning":
    "Questo iter indica un tipo di organo, non un organo preciso, e gli organi di quel tipo sono più d'uno ({names}). Oggi decide il primo in ordine di nome. Apri «Modifica» e scegli quale organo decide.",
  "committees.organi.o": " o ",

  // seduta
  "committees.seduta.modifica": "Modifica",
  "committees.seduta.editTitle": "Data, ora e luogo della seduta",
  "committees.seduta.editHelp":
    "Ordine del giorno e presenze restano come sono. Le richieste all'ordine del giorno segnano lo spostamento nella loro storia.",
  "committees.seduta.salva": "Salva le modifiche",
  "committees.seduta.leave": "Lascia com'è",
  "committees.seduta.start": "Inizia la seduta",
  "committees.seduta.startQuestion":
    "Iniziare la seduta adesso? Da quel momento si registrano presenze e decisioni, e la seduta non torna pianificata.",
  "committees.seduta.startConfirm": "Sì, inizia la seduta",
  "committees.seduta.nonOra": "Non ora",
  "committees.seduta.annulla": "Annulla la seduta…",
  "committees.seduta.cancelQuestion":
    "Annullare la seduta? Non si può riaprire: per riunire di nuovo l'organo se ne pianifica un'altra. Le richieste ancora da decidere tornano tra le proposte.",
  "committees.seduta.cancelWhy": "Perché la annulli",
  "committees.seduta.cancelHelp": "Resta nella seduta e nella storia delle richieste all'ordine del giorno.",
  "committees.seduta.cancelConfirm": "Annulla la seduta",
  "committees.seduta.doNotCancel": "Non annullare",
  "committees.seduta.annullata": "Annullata il {when} da {by}: «{reason}»",

  // correzione e rettifica
  "committees.fix.open": "Correggi la decisione…",
  "committees.fix.openAmendment": "Rettifica la decisione…",
  "committees.fix.aiuto":
    "Sostituisci la decisione registrata per errore con quella giusta. Se aveva già fatto avanzare o respingere la richiesta, la richiesta torna in approvazione e riceve l'esito giusto.",
  "committees.fix.helpAmendment":
    "Il verbale è approvato e non cambia: la rettifica è un atto nuovo, a tua firma come presidente, che rimanda a questa decisione. La richiesta riceve l'esito giusto.",
  "committees.fix.ora": "Decisione registrata: {outcome}.",
  "committees.fix.esito": "Decisione giusta",
  "committees.fix.choose": "Scegli…",
  "committees.fix.why": "Perché la correggi",
  "committees.fix.whyPlaceholder":
    "Per esempio: il comitato aveva rinviato, è stata registrata per errore come approvata",
  "committees.fix.conferma": "Correggi la decisione",
  "committees.fix.confirmAmendment": "Registra la rettifica",
  "committees.fix.leave": "Lascia com'è",
  "committees.fix.amended": "rettificata",
  "committees.fix.historyTitle": "Correzioni della decisione",
  "committees.fix.storia.correction": "Corretta da {by} il {when}: era «{from}», ora «{to}». Perché: {reason}",
  "committees.fix.storia.rectification":
    "Rettificata dopo il verbale da {by} il {when}: ora «{to}», nel verbale «{from}». Perché: {reason}",

  // condizioni
  "committees.conditions.titolo": "Condizioni",
  "committees.conditions.aiuto":
    "Ognuna diventa una voce da seguire, con chi la deve soddisfare e la scadenza. Senza responsabile va a chi ha chiesto l'approvazione.",
  "committees.conditions.testo": "Condizione {n}",
  "committees.conditions.responsabile": "Chi la soddisfa",
  "committees.conditions.whoRequested": "Chi ha chiesto l'approvazione",
  "committees.conditions.scadenza": "Entro",
  "committees.conditions.add": "Aggiungi una condizione",
  "committees.conditions.drop": "Togli",
  "committees.conditions.dropN": "Togli la condizione {n}",
  "committees.conditions.onePerLine":
    "Una condizione per riga: ognuna diventa una voce da seguire, a carico di chi ha chiesto l'approvazione.",
  "committees.conditions.elenco": "Condizioni da soddisfare",
  "committees.conditions.count": { one: "{met} di {count} soddisfatta", other: "{met} di {count} soddisfatte" },
  "committees.conditions.di": "a carico di {name}",
  "committees.conditions.nessuno": "senza responsabile",
  "committees.conditions.within": "entro il {date}",
  "committees.conditions.scaduta": "scaduta il {date}",
  "committees.conditions.satisfied": "soddisfatta da {by} il {when}",
  "committees.conditions.mark": "Segna come soddisfatta",
  "committees.conditions.nota": "Come è stata soddisfatta (facoltativo)",
  "committees.conditions.conferma": "Segna come soddisfatta",
  "committees.conditions.leaveOpen": "Lascia aperta",
  "committees.conditions.riapri": "Riapri",
  "committees.conditions.cambia": "Cambia responsabile o scadenza",
  "committees.conditions.salva": "Salva",
  "committees.conditions.leave": "Lascia com'è",

  // «Da fare»
  "committees.dafare.titolo": "Condizioni da soddisfare",
  "committees.dafare.aiuto":
    "Le condizioni poste da chi ha approvato, a tuo carico. Si segnano come soddisfatte dalla richiesta.",
  "committees.dafare.postedBy": "posta da {name}",
  "committees.dafare.open": "Apri la richiesta",

  // Storia della richiesta
  "committees.storia.reopened": "ha corretto la decisione «{decision}» dell'approvazione ({stage}), motivo «{reason}»",
  "committees.storia.conditionMet": "ha segnato come soddisfatta la condizione «{condition}»",
  "committees.storia.conditionReopened": "ha riaperto la condizione «{condition}»",
  "committees.storia.meetingMoved": "ha spostato la seduta di {body} al {when}",
  "committees.storia.meetingCancelled": "ha annullato la seduta di {body} del {when}, motivo «{reason}»",
  "committees.storia.decisionCorrected":
    "ha corretto la decisione di {body} nella seduta del {when}: ora {outcome}, motivo «{reason}»",
  "committees.storia.decisionAmended":
    "ha rettificato dopo il verbale la decisione di {body} nella seduta del {when}: ora {outcome}, motivo «{reason}»",
} satisfies Source;
