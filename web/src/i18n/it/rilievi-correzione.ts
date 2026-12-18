// Correggere un rilievo inserito a mano (pages/vulnerabilities/ManualFinding.tsx, CorreggiRilievo).
import type { Source } from "../types";

export default {
  "rilievi.correggi": "Correggi",
  "rilievi.correggi_titolo": "Correggi il rilievo",
  "rilievi.correggi_spiega":
    "Cambia ciò che era sbagliato: titolo, gravità, descrizione, applicazione. Se cambi la gravità o l'applicazione, la scadenza si ricalcola. Resta scritto nella storia chi ha corretto.",
  "rilievi.correggi_solo_test": "Il rilievo viene da un test: si sposta solo fra le applicazioni del test.",
  "rilievi.correggi_salva": "Salva la correzione",
  "rilievi.evento_corretto": "Rilievo corretto",
} satisfies Source;
