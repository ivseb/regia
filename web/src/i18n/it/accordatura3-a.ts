// Accordatura 3-A: ritocchi d'uso della pagina Vulnerabilità (pages/Vulnerabilities.tsx, pages/vulnerabilita/):
// azioni nel dettaglio, cruscotto richiudibile con richiami, spiegazioni del triage.
import type { Source } from "../types";

export default {
  // Cruscotto richiudibile.
  "accordatura3.vulnerabilita.cruscotto.mostra": "Mostra il cruscotto",
  "accordatura3.vulnerabilita.cruscotto.nascondi": "Nascondi il cruscotto",
  "accordatura3.vulnerabilita.cruscotto.titolo": "Cruscotto",
  "accordatura3.vulnerabilita.cruscotto.richiami": "Da guardare",
  "accordatura3.vulnerabilita.cruscotto.senza_triage": { one: "{count} senza triage", other: "{count} senza triage" },
  "accordatura3.vulnerabilita.cruscotto.da_firmare": { one: "{count} correzione da firmare", other: "{count} correzioni da firmare" },
  "accordatura3.vulnerabilita.cruscotto.override": { one: "{count} override da togliere", other: "{count} override da togliere" },

  // Dettaglio di una vulnerabilità.
  "accordatura3.vulnerabilita.dettaglio.azioni": "Azioni su questa vulnerabilità",
  "accordatura3.vulnerabilita.dettaglio.strato_immagine": "immagine",
  "accordatura3.vulnerabilita.dettaglio.strato_applicazione": "applicazione",

  // Triage.
  "accordatura3.vulnerabilita.triage.manca": "Per dichiarare manca: {cosa}.",
  "accordatura3.vulnerabilita.triage.manca_status": "la risposta",
  "accordatura3.vulnerabilita.triage.manca_scope": "l'applicazione",
  "accordatura3.vulnerabilita.triage.manca_justification": "il motivo",
  "accordatura3.vulnerabilita.triage.manca_note": "«come lo sai»",
  "accordatura3.vulnerabilita.triage.manca_until": "una data valida",
  "accordatura3.vulnerabilita.triage.non_puoi": "La dichiarazione la scrive chi fa sicurezza, oppure il referente del team per le proprie applicazioni.",

  // Scheda delle eccezioni.
  "accordatura3.vulnerabilita.vista.eccezioni_triage": "Eccezioni e triage",
} satisfies Source;
