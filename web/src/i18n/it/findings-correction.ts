// Correggere un rilievo inserito a mano (pages/vulnerabilities/ManualFinding.tsx, CorreggiRilievo).
import type { Source } from "../types";

export default {
  "findings.fix": "Correggi",
  "findings.fix_title": "Correggi il rilievo",
  "findings.fix_explains":
    "Cambia ciò che era sbagliato: titolo, gravità, descrizione, applicazione. Se cambi la gravità o l'applicazione, la scadenza si ricalcola. Resta scritto nella storia chi ha corretto.",
  "findings.fix_test_only": "Il rilievo viene da un test: si sposta solo fra le applicazioni del test.",
  "findings.fix_save": "Salva la correzione",
  "findings.event_corrected": "Rilievo corretto",
} satisfies Source;
