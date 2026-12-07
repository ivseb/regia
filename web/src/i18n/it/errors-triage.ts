// Errori e registro del triage delle vulnerabilità (dichiarazioni VEX, internal/modules/devsecops/vulnvex.go).
import type { Source } from "../types";

export default {
  "errors.validation.devsecops.vex_cve": "Identificativo non valido: scrivi la CVE (es. CVE-2024-3094) o l'avviso (GHSA-…).",
  "errors.validation.devsecops.vex_until_past": "La scadenza della dichiarazione deve essere nel futuro.",
  "errors.validation.devsecops.vex_too_long": "Una dichiarazione dura al massimo un anno, poi si rivede.",
  "errors.validation.devsecops.vex_application": "Scegli un'applicazione del catalogo.",
  "errors.validation.devsecops.vex_duplicate": "C'è già una dichiarazione in vigore per questa CVE con lo stesso pacchetto e la stessa applicazione: ritirala prima.",
  "errors.validation.devsecops.vex_revoked": "La dichiarazione è già stata ritirata.",
  "errors.validation.devsecops.vex_security_only": "Una dichiarazione per tutte le applicazioni la scrive solo chi fa sicurezza: scegli un'applicazione del tuo team.",
  "errors.validation.devsecops.vex_not_lead": "Puoi dichiarare solo per le applicazioni del team che guidi; per le altre chiedi a chi fa sicurezza.",
  "errors.validation.devsecops.join_self": "Non puoi riunire un'applicazione con sé stessa.",
  "errors.validation.devsecops.join_third_party": "Si riuniscono solo applicazioni di terze parti.",
  "errors.validation.devsecops.join_confidential": "Le applicazioni da riunire devono avere la stessa riservatezza.",
} satisfies Source;
