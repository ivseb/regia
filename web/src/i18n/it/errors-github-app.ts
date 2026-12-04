// Errori della GitHub App con un clic (internal/modules/devsecops/connectors/github/manifest.go).
import type { Source } from "../types";

export default {
  "errors.github_app.state": "La richiesta di creazione della App è scaduta o non è tua: ricomincia da Regia.",
  "errors.github_app.installation": "L'installazione non appartiene a nessuna App creata da Regia in questa organizzazione.",
  "errors.github_app.conversion": "GitHub non ha consegnato la App: riprova la creazione.",
} satisfies Source;
