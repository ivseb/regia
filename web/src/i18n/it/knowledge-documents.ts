// Testi dei gruppi di chiavi «knowledge.documentsEmpty.», «knowledge.newDocument.», «knowledge.base.», «knowledge.templates.».
import type { Source } from "../types";

export default {
  // Documenti
  "knowledge.documentsEmpty.workingVersion": "Versione di lavoro v{version}:",

  // 11-13. Documenti
  "knowledge.newDocument.bozza.titolo": "Pagina condivisa",
  "knowledge.newDocument.bozza.testo":
    "La pagina è visibile nello spazio. Per richiedere revisione e firma, attiva il controllo.",
  "knowledge.newDocument.bozza.azione": "Rendilo controllato",
  "knowledge.newDocument.control.needed":
    "Scegli almeno un revisore e un approvatore: senza, «Invia in revisione» resta bloccato.",
  "knowledge.newDocument.nuovo": "Nuovo documento",
  "knowledge.newDocument.spazio": "Spazio",

  // spazi documentali
  "knowledge.base.archiveHeading": "Archiviazione",
  "knowledge.base.archiveHelp":
    "Uno spazio archiviato esce dall'elenco dei documenti. Le pagine restano leggibili da chi le vedeva e i link continuano a funzionare. Puoi ripristinarlo quando vuoi.",
  "knowledge.base.archive": "Archivia lo spazio",
  "knowledge.base.archiveConfirm": "Archiviare «{name}»?",
  "knowledge.base.archiviato": "Questo spazio è archiviato: non compare più nell'elenco dei documenti.",
  "knowledge.base.ripristina": "Ripristina lo spazio",
  "knowledge.base.archived_pl": { one: "{count} spazio archiviato", other: "{count} spazi archiviati" },
  "knowledge.base.openSettings": "Impostazioni",

  // modelli di pagina
  "knowledge.templates.revisione": "Revisione periodica",
  "knowledge.templates.reviewHelp": "Le pagine create con questo modello chiedono una revisione dopo questo periodo.",
  "knowledge.templates.noReview": "Nessuna revisione periodica",
  "knowledge.templates.everyMonths": { one: "Revisione ogni mese", other: "Revisione ogni {count} mesi" },
  "knowledge.templates.archiviato": "Archiviato",
  "knowledge.templates.archivedHelp":
    "Un modello archiviato non si usa più per le pagine nuove; quelle già create non cambiano.",
} satisfies Source;
