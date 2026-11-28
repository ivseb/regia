// Errori della gestione dei test (docs/sviluppo/test-management.md).
import type { Source } from "../types";

export default {
  "errors.validation.testing.not_ready": "La gestione dei test non è ancora preparata in questa organizzazione.",
  "errors.validation.testing.space_kind": "I casi di test stanno negli spazi di lavoro.",
  "errors.validation.testing.folder_name": "Il nome della cartella non può contenere «/».",
  "errors.validation.testing.folder_exists": "C'è già una cartella con questo nome qui.",
  "errors.validation.testing.folder_parent": "Cartella non valida: deve stare nello stesso spazio e non dentro sé stessa.",
  "errors.validation.testing.folder_depth": "Troppi livelli di cartelle.",
  "errors.validation.testing.folder_not_empty": "La cartella contiene casi o sottocartelle: spostali prima.",
  "errors.validation.testing.step_action": "Ogni passo ha un'azione.",
  "errors.validation.testing.too_many_steps": "Al massimo 200 passi.",
  "errors.validation.testing.kind": "Tipo di caso non valido.",
  "errors.validation.testing.application": "Applicazione inesistente.",
  "errors.validation.testing.automation_exists": "C'è già un caso con questo identificativo per l'applicazione.",
  "errors.validation.testing.version_conflict": "Qualcuno ha cambiato i passi nel frattempo: ricarica e riprova.",
  "errors.validation.testing.imported": "Il caso viene da ALM e si legge soltanto.",
  "errors.validation.testing.cover_target": "Un caso verifica una story, un'epic, un bug o un requisito, non un altro caso.",
} satisfies Source;
