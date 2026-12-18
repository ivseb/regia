// Test di sicurezza: dati del test completi, applicazione dei rilievi, responsabile e scadenza delle voci della
// preparazione (pages/security/SecurityTest.tsx).
import type { Source } from "../types";

export default {
  "security.edit.noProject": "Nessun progetto",
  "security.edit.searchProject": "Cerca il progetto",
  "security.edit.needApp": "Serve almeno un'applicazione da provare.",
  "security.edit.versionOf": "Versione provata di {name}",
  "security.edit.newApp": "applicazione nuova",
  "security.findings.application": "Applicazione",
  "security.findings.chooseApp": "Scegli l'applicazione",
  "security.findings.needApp": "Il test prova più applicazioni: scegli a quale si riferisce ogni rilievo.",
  "security.checklist.edit": "Modifica",
  "security.checklist.editAria": "Modifica responsabile e scadenza di «{item}»",
  "security.checklist.responsible": "Responsabile",
  "security.checklist.nobody": "Nessuno",
  "security.checklist.dueLabel": "Entro il",
  "security.checklist.saveItem": "Salva",
  "security.checklist.cancel": "Annulla",
  "security.checklist.remove": "Togli la voce",
  "security.checklist.removeTitle": "Togliere la voce «{item}»?",
  "security.checklist.removeText": "La voce sparisce dalla preparazione di questo test.",
  "security.checklist.removeDone": "La voce è già spuntata: togliendola si perde chi l'ha fatta e quando.",
  "security.checklist.removeYes": "Sì, togli la voce",
  "security.checklist.removeNo": "Tienila",
} satisfies Source;
