// Rilievi inseriti a mano tra le vulnerabilità (pages/vulnerabilities/ManualFinding.tsx).
import type { Source } from "../types";

export default {
  "findings.nuovo": "Aggiungi un rilievo",
  "findings.titolo": "Aggiungi un rilievo a mano",
  "findings.spiega":
    "Per quello che uno scanner non trova: il risultato di un penetration test, di un audit, una segnalazione. Entra nell'elenco con le altre vulnerabilità, con la scadenza e il team dell'applicazione.",
  "findings.applicazione": "Applicazione",
  "findings.scegli": "Scegli…",
  "findings.da_dove": "Da dove viene",
  "findings.tipo.pentest": "Penetration test",
  "findings.tipo.audit": "Audit",
  "findings.tipo.other": "Altra segnalazione",
  "findings.cosa": "Che cosa è stato trovato",
  "findings.cosa_esempio": "Per esempio: accesso ai dati degli ordini senza autenticazione",
  "findings.gravita": "Gravità",
  "findings.trovato_il": "Trovato il",
  "findings.identificativo": "Identificativo nel rapporto",
  "findings.nota_campi":
    "La scadenza parte dalla data in cui è stato trovato: senza data, da oggi. Senza identificativo ne assegna uno Regia.",
  "findings.descrizione": "Descrizione e come riprodurlo",
  "findings.chi": "Chi lo ha trovato",
  "findings.collegamento": "Collegamento al rapporto",
  "findings.registra": "Registra il rilievo",
  "findings.registrato": "Rilievo {code} registrato: è nell'elenco.",
  "findings.inserito_a_mano": "Inserito a mano · {kind}",
  "findings.trovato_da": " · trovato da {who}",
  "findings.registrato_da": "Registrato da {who}.",
  "findings.si_chiude_a_mano": "Nessuna analisi lo chiude da sola: quando è corretto va segnato come risolto.",
  "findings.evento": "rilievo inserito a mano",
} satisfies Source;
