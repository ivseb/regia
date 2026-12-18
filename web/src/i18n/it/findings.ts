// Rilievi inseriti a mano tra le vulnerabilità (pages/vulnerabilities/ManualFinding.tsx).
import type { Source } from "../types";

export default {
  "findings.nuovo": "Aggiungi un rilievo",
  "findings.titolo": "Aggiungi un rilievo a mano",
  "findings.spiega":
    "Per quello che uno scanner non trova: il risultato di un penetration test, di un audit, una segnalazione. Entra nell'elenco con le altre vulnerabilità, con la scadenza e il team dell'applicazione.",
  "findings.applicazione": "Applicazione",
  "findings.choose": "Scegli…",
  "findings.da_dove": "Da dove viene",
  "findings.tipo.pentest": "Penetration test",
  "findings.tipo.audit": "Audit",
  "findings.tipo.other": "Altra segnalazione",
  "findings.cosa": "Che cosa è stato trovato",
  "findings.what_example": "Per esempio: accesso ai dati degli ordini senza autenticazione",
  "findings.gravita": "Gravità",
  "findings.found_on": "Trovato il",
  "findings.identifier": "Identificativo nel rapporto",
  "findings.note_fields":
    "La scadenza parte dalla data in cui è stato trovato: senza data, da oggi. Senza identificativo ne assegna uno Regia.",
  "findings.descrizione": "Descrizione e come riprodurlo",
  "findings.chi": "Chi lo ha trovato",
  "findings.collegamento": "Collegamento al rapporto",
  "findings.registra": "Registra il rilievo",
  "findings.recorded": "Rilievo {code} registrato: è nell'elenco.",
  "findings.entered_manually": "Inserito a mano · {kind}",
  "findings.found_by": " · trovato da {who}",
  "findings.recorded_by": "Registrato da {who}.",
  "findings.closes_manually": "Nessuna analisi lo chiude da sola: quando è corretto va segnato come risolto.",
  "findings.evento": "rilievo inserito a mano",
} satisfies Source;
