// Test di sicurezza: dati del test completi, applicazione dei rilievi, responsabile e scadenza delle voci della
// preparazione (pages/sicurezza/TestSicurezza.tsx).
import type { Source } from "../types";

export default {
  "sicurezza.edit.noProject": "Nessun progetto",
  "sicurezza.edit.searchProject": "Cerca il progetto",
  "sicurezza.edit.needApp": "Serve almeno un'applicazione da provare.",
  "sicurezza.edit.versionOf": "Versione provata di {name}",
  "sicurezza.edit.newApp": "applicazione nuova",
  "sicurezza.findings.application": "Applicazione",
  "sicurezza.findings.chooseApp": "Scegli l'applicazione",
  "sicurezza.findings.needApp": "Il test prova più applicazioni: scegli a quale si riferisce ogni rilievo.",
  "sicurezza.checklist.edit": "Modifica",
  "sicurezza.checklist.editAria": "Modifica responsabile e scadenza di «{item}»",
  "sicurezza.checklist.responsible": "Responsabile",
  "sicurezza.checklist.nobody": "Nessuno",
  "sicurezza.checklist.dueLabel": "Entro il",
  "sicurezza.checklist.saveItem": "Salva",
  "sicurezza.checklist.cancel": "Annulla",
  "sicurezza.checklist.remove": "Togli la voce",
  "sicurezza.checklist.removeTitle": "Togliere la voce «{item}»?",
  "sicurezza.checklist.removeText": "La voce sparisce dalla preparazione di questo test.",
  "sicurezza.checklist.removeDone": "La voce è già spuntata: togliendola si perde chi l'ha fatta e quando.",
  "sicurezza.checklist.removeYes": "Sì, togli la voce",
  "sicurezza.checklist.removeNo": "Tienila",
} satisfies Source;
