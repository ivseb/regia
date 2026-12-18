// Modello di partenza «Persona sola / home lab» (area «configurazione»): scheda del modello in «Inizia da qui».
// Le chiavi iniziano con «settings.»: vedi docs/sviluppo/testi-e-lingue.md.
import type { Source } from "../types";

export default {
  "settings.avvio.modello.persona_sola.nome": "Persona sola / home lab",
  "settings.avvio.modello.persona_sola.testo":
    "Per lavorare da soli: attività, bug e idee su una board kanban, con un flusso semplice (Da fare, In corso, Fatto). Accende lavoro, DevSecOps, Knowledge e architettura; spegne domanda e conformità.",
  "settings.avvio.kind.field": "Campi",
  "settings.avvio.kind.team": "Team",
  "settings.avvio.kind.board": "Board",
  "settings.persona.chiave": "Chiave della board",
  "settings.persona.chiaveAiuto":
    "Lettere maiuscole e cifre, inizia con una lettera (per esempio HL). Fa parte del codice di ogni elemento, come HL-1.",
  "settings.persona.team": "Nome del team",
  "settings.persona.teamAiuto":
    "Il team che lavora sulla board: tu sei il referente e l'unico membro, gli altri si aggiungono dopo.",
  "settings.persona.teamPredefinito": "Home lab",
  "settings.persona.spento": "spento",
  "settings.persona.archiviato": "archiviato",
  "settings.persona.fattoVaiBoard": "Apri la board",
  "settings.persona.nota":
    "Story, epic e sprint si archiviano solo se non hanno elementi. Il flusso nuovo si pubblica come nuova versione del processo di ciascun tipo: niente si cancella.",
} satisfies Source;
