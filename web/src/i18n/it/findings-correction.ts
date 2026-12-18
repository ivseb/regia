// Correggere un rilievo inserito a mano (pages/vulnerabilities/ManualFinding.tsx, CorreggiRilievo).
import type { Source } from "../types";

export default {
  "findings.correggi": "Correggi",
  "findings.correggi_titolo": "Correggi il rilievo",
  "findings.correggi_spiega":
    "Cambia ciò che era sbagliato: titolo, gravità, descrizione, applicazione. Se cambi la gravità o l'applicazione, la scadenza si ricalcola. Resta scritto nella storia chi ha corretto.",
  "findings.correggi_solo_test": "Il rilievo viene da un test: si sposta solo fra le applicazioni del test.",
  "findings.correggi_salva": "Salva la correzione",
  "findings.evento_corretto": "Rilievo corretto",
} satisfies Source;
