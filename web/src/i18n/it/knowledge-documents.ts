// Testi dei gruppi di chiavi «knowledge.documentsEmpty.», «knowledge.newDocument.», «knowledge.base.», «knowledge.templates.».
import type { Source } from "../types";

export default {
  // Documenti
  "knowledge.documentsEmpty.versioneLavoro": "Versione di lavoro v{version}:",

  // 11-13. Documenti
  "knowledge.newDocument.bozza.titolo": "Pagina condivisa",
  "knowledge.newDocument.bozza.testo":
    "La pagina è visibile nello spazio. Per richiedere revisione e firma, attiva il controllo.",
  "knowledge.newDocument.bozza.azione": "Rendilo controllato",
  "knowledge.newDocument.control.servono":
    "Scegli almeno un revisore e un approvatore: senza, «Invia in revisione» resta bloccato.",
  "knowledge.newDocument.nuovo": "Nuovo documento",
  "knowledge.newDocument.spazio": "Spazio",

  // spazi documentali
  "knowledge.base.archivioTitolo": "Archiviazione",
  "knowledge.base.archivioAiuto":
    "Uno spazio archiviato esce dall'elenco dei documenti. Le pagine restano leggibili da chi le vedeva e i link continuano a funzionare. Puoi ripristinarlo quando vuoi.",
  "knowledge.base.archivia": "Archivia lo spazio",
  "knowledge.base.archivioConferma": "Archiviare «{name}»?",
  "knowledge.base.archiviato": "Questo spazio è archiviato: non compare più nell'elenco dei documenti.",
  "knowledge.base.ripristina": "Ripristina lo spazio",
  "knowledge.base.archiviati": { one: "{count} spazio archiviato", other: "{count} spazi archiviati" },
  "knowledge.base.apriImpostazioni": "Impostazioni",

  // modelli di pagina
  "knowledge.templates.revisione": "Revisione periodica",
  "knowledge.templates.revisioneAiuto":
    "Le pagine create con questo modello chiedono una revisione dopo questo periodo.",
  "knowledge.templates.senzaRevisione": "Nessuna revisione periodica",
  "knowledge.templates.ogniMesi": { one: "Revisione ogni mese", other: "Revisione ogni {count} mesi" },
  "knowledge.templates.archiviato": "Archiviato",
  "knowledge.templates.archiviatoAiuto":
    "Un modello archiviato non si usa più per le pagine nuove; quelle già create non cambiano.",
} satisfies Source;
