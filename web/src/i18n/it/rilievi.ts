// Rilievi inseriti a mano tra le vulnerabilità (pages/vulnerabilities/ManualFinding.tsx).
import type { Source } from "../types";

export default {
  "rilievi.nuovo": "Aggiungi un rilievo",
  "rilievi.titolo": "Aggiungi un rilievo a mano",
  "rilievi.spiega":
    "Per quello che uno scanner non trova: il risultato di un penetration test, di un audit, una segnalazione. Entra nell'elenco con le altre vulnerabilità, con la scadenza e il team dell'applicazione.",
  "rilievi.applicazione": "Applicazione",
  "rilievi.scegli": "Scegli…",
  "rilievi.da_dove": "Da dove viene",
  "rilievi.tipo.pentest": "Penetration test",
  "rilievi.tipo.audit": "Audit",
  "rilievi.tipo.other": "Altra segnalazione",
  "rilievi.cosa": "Che cosa è stato trovato",
  "rilievi.cosa_esempio": "Per esempio: accesso ai dati degli ordini senza autenticazione",
  "rilievi.gravita": "Gravità",
  "rilievi.trovato_il": "Trovato il",
  "rilievi.identificativo": "Identificativo nel rapporto",
  "rilievi.nota_campi":
    "La scadenza parte dalla data in cui è stato trovato: senza data, da oggi. Senza identificativo ne assegna uno Regia.",
  "rilievi.descrizione": "Descrizione e come riprodurlo",
  "rilievi.chi": "Chi lo ha trovato",
  "rilievi.collegamento": "Collegamento al rapporto",
  "rilievi.registra": "Registra il rilievo",
  "rilievi.registrato": "Rilievo {code} registrato: è nell'elenco.",
  "rilievi.inserito_a_mano": "Inserito a mano · {kind}",
  "rilievi.trovato_da": " · trovato da {who}",
  "rilievi.registrato_da": "Registrato da {who}.",
  "rilievi.si_chiude_a_mano": "Nessuna analisi lo chiude da sola: quando è corretto va segnato come risolto.",
  "rilievi.evento": "rilievo inserito a mano",
} satisfies Source;
