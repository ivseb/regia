// Errori delle letture per modulo (internal/engine/lettura_tipo.go, internal/api/portale_letture.go).
import type { Source } from "../types";

export default {
  "errors.element.read_denied.risk": "Questo rischio lo vedi solo in breve: per aprirlo serve il permesso «Vedere i rischi». Chiedilo a chi amministra l'organizzazione.",
  "errors.element.read_denied.incident": "Questo incidente lo vedi solo in breve: per aprirlo serve il permesso «Vedere gli incidenti». Chiedilo a chi amministra l'organizzazione.",
  "errors.element.read_denied.ict_provider": "Di questo fornitore vedi solo il nome: per aprire la scheda e i contratti serve il permesso «Vedere fornitori e contratti». Chiedilo a chi amministra l'organizzazione.",
  "errors.element.read_denied": "Questo elemento lo vedi solo in breve: per aprirlo serve il permesso {perm}. Chiedilo a chi amministra l'organizzazione.",
  "errors.auth.portal_only": "Questa pagina non fa parte del portale.",
} satisfies Source;
