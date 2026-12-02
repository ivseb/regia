// Messaggi di validazione delle azioni pronte (internal/api/azioni_pronte*.go).
import type { Source } from "../types";

export default {
  "errors.validation.azione.draft_open": "Il processo ha una bozza non pubblicata: pubblicala o scartala, poi riprova.",
  "errors.validation.azione.no_version": "Il processo non ha ancora una versione pubblicata.",
  "errors.validation.azione.template_draft_open": "Il questionario ha una bozza non pubblicata: pubblicala o scartala, poi riprova.",
  "errors.validation.azione.template_no_version": "Il questionario non ha ancora una versione pubblicata.",
  "errors.validation.azione.domanda_scelte": "Una domanda a scelta ha da 2 a 20 risposte possibili.",
  "errors.validation.azione.domanda_usata": "Non si può togliere: «{label}» dipende da questa domanda. Cambia prima quella.",
  "errors.validation.azione.domanda_ultima": "È l'ultima domanda del questionario: un questionario ne ha almeno una.",
  "errors.validation.azione.bozza_non_valida": "La bozza non si può pubblicare: correggi i problemi elencati.",
  "errors.validation.azione.phase_unknown": "La fase «{phase}» non esiste nel processo.",
  "errors.validation.azione.campo_nessun_passaggio": "Nessun passaggio entra nella fase «{phase}»: il controllo non avrebbe effetto. Scegli un'altra fase.",
  "errors.validation.azione.indietro_stessa": "La fase di partenza e quella di arrivo sono la stessa.",
  "errors.validation.azione.indietro_esiste": "Da «{from}» a «{to}» il passaggio c'è già.",
  "errors.validation.azione.norma_gia": "La norma è già segnata come applicabile a «{app}».",
} satisfies Source;
