// Testi dei gruppi di chiavi «fields.editHint.», «fields.archivedSr.», «fields.remove.», «fields.deletedOption.», «fields.unavailableItem.», «fields.yes.», «fields.no.», «fields.searchKeyOrTitle.» e altre.
import type { Source } from "../types";

export default {
  "fields.editHint": "Modifica",
  "fields.archivedSr": " (archiviata)",
  "fields.remove": "Togli {name}",
  "fields.deletedOption": "opzione eliminata",
  "fields.unavailableItem": "elemento non disponibile",
  "fields.yes": "Sì",
  "fields.no": "No",
  "fields.searchKeyOrTitle": "Cerca per chiave o titolo",
  "fields.keyOrTitle": "Chiave (DEM-12) o titolo",
  "fields.searchGroup": "Cerca nel gruppo {group}",
  "fields.noOptions": "Nessuna opzione configurata.",
  "fields.urlPlaceholder": "https://… e Invio",
  "fields.textPlaceholder": "Scrivi e premi Invio",
  "fields.durationPlaceholder": "es. 2g 3h 30m",
  "fields.amount": "{name}: importo",
  "fields.currency": "{name}: valuta",
  "fields.notEditable": "Tipo non modificabile.",
  "fields.edit": "Modifica",
  "fields.editName": "Modifica {name}: ",
  "fields.save": "Salva",
  "fields.cancel": "Annulla",
  "fields.clear": "Svuota",
  "fields.effetti.title": "Cambiare «{name}» cambia anche altro",
  "fields.effetti.process": "Il processo passa da «{from}» a «{to}».",
  "fields.effetti.phase": "La fase passa da «{from}» a «{to}».",
  "fields.effetti.reviews": {
    one: "Si chiude una valutazione aperta: {names}.",
    other: "Si chiudono {count} valutazioni aperte: {names}.",
  },
  "fields.effetti.documents": {
    one: "Un documento non è più richiesto: {names}.",
    other: "{count} documenti non sono più richiesti: {names}.",
  },
  "fields.effetti.phases": {
    one: "Una fase esce dal piano: {names}.",
    other: "{count} fasi escono dal piano: {names}.",
  },
  "fields.effetti.confirm": "Cambia lo stesso",
  "fields.required": "Obbligatorio",
  "fields.requiredLower": "obbligatorio",
  "fields.requiredFrom": "obbligatorio da {from}",
  "fields.archived": "archiviato",
  "fields.none": "Nessun campo per questo tipo.",
  "fields.showAll": "Mostra tutti i campi ({count})",
  "fields.showLess": "Mostra solo i principali",
  "fields.toFill": "da compilare",

  // Pannello «Campi» vuoto: i dati veri stanno in una scheda.
  "fields.elsewhere.altrove.risk":
    "Il rischio non ha campi aggiuntivi: valutazione sulla matrice, trattamento, piano e titolare stanno nella scheda «{tab}», in «Valuta e tratta».",
  "fields.elsewhere.altrove.incident":
    "L'incidente non ha campi aggiuntivi: impatti, classificazione, notifiche e cronologia stanno nella scheda «{tab}».",
  "fields.elsewhere.altrove.ict_provider":
    "Il fornitore non ha campi aggiuntivi: dati, contratti e applicazioni servite stanno nella scheda «{tab}».",
  "fields.elsewhere.altrove.control":
    "Il controllo non ha campi aggiuntivi: requisiti coperti, efficacia ed evidenze stanno nella scheda «{tab}».",
  "fields.elsewhere.altrove.evidence":
    "L'evidenza non ha campi aggiuntivi: controlli, validità e convalida stanno nella scheda «{tab}».",
  "fields.elsewhere.altrove.bia":
    "La BIA non ha campi aggiuntivi: la griglia degli impatti, RTO e RPO stanno nella scheda «{tab}».",
  "fields.elsewhere.altrove.resilience_test":
    "La prova non ha campi aggiuntivi: scenario, esito e rilievi stanno nella scheda «{tab}».",
  "fields.elsewhere.altrove.open": "Apri «{tab}»",
} satisfies Source;
