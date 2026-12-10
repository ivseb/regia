import type { Source } from "../types";

// Il gate nei rilasci: «Bloccato dal gate» e «Andato avanti senza il via libera pieno» (K12, L31).
export default {
  "rilasci.gate.bloccato": "Bloccato dal gate di produzione: perché",
  "rilasci.gate.in": "in {env}",
  "rilasci.gate.modo": "gate in modalità «{mode}»",
  "rilasci.gate.chiediOverride": "Chiedi un override nel pannello del gate",
  "rilasci.gate.apriPannello": "Apri il pannello del gate",
  "rilasci.gate.apriRegola": "Le regole del gate di {env}",
  "rilasci.gate.avanti": "Andato avanti senza il via libera pieno del gate",
  "rilasci.gate.qualcuno": "qualcuno",
  "rilasci.gate.il": "il {when}",
  "rilasci.gate.chi.override": "un override chiesto da {by} e approvato da {approvato} {when}.",
  "rilasci.gate.chi.motivo": "Motivo: «{reason}»",
  "rilasci.gate.chi.warn": "il gate di {env} è in avviso: segnala ma non blocca. Lo ha deciso la configurazione del gate, nessuno ha dovuto accettare.",
  "rilasci.gate.chi.ignored": "il gate aveva detto no e la pipeline ha installato lo stesso {when}. Nessun override approvato.",
  "rilasci.gate.chi.noDecision": "la pipeline ha installato in {env} senza chiedere il gate: nessuno ha deciso di andare avanti.",
  "rilasci.gate.tag": "bloccato dal gate",
  "rilasci.gate.sintesi": { zero: "Nessuna regola non soddisfatta.", one: "{count} regola non soddisfatta.", other: "{count} regole non soddisfatte." },
  "rilasci.gate.tuttiMotivi": "Tutti i motivi ({count})",
  "rilasci.gate.menoMotivi": "Mostra meno motivi",
} satisfies Source;
