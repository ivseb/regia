// DevSecOps per-environment views: the "You are looking at" selector (web/src/ambienti.tsx).
import type { Source } from "../types";

export default {
  "ambienti.stai_guardando": "You are looking at",
  "ambienti.tutti": "All environments",
  "ambienti.produzione_nome": "{name} (production)",
  "ambienti.palette": "DevSecOps: applications by environment",
  "ambienti.origine.titolo": "Origin",
  "ambienti.origine.tutte": "All",
  "ambienti.origine.internal": "Built by us",
  "ambienti.origine.third_party": "Third-party",
  "ambienti.origine.third_party_etichetta": "Third-party",
  "ambienti.origine.etichetta_title": "Third-party software that we run but did not build",
  "ambienti.origine.terze_riga": "In third-party software: {open} to fix ({critical} critical, {high} high)",
  "ambienti.origine.mostra": "Show",
} satisfies Source;
