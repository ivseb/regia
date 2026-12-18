// Testi dei gruppi di chiavi «transitions.back.».
import type { Source } from "../types";

export default {
  "transitions.back.phase": "Torna in «{phase}»: chi l'aveva mandata la corregge e la rimanda.",
  "transitions.back.phaseWork": "Torna in «{phase}»: si riprende da lì.",
  "transitions.back.resume": "Riprende da «{phase}»: la fase di prima non si perde.",
  "transitions.back.pause": "Si ferma in «{phase}» senza perdere la fase: si riprende quando serve.",
  "transitions.back.reject": "La chiude: non si farà.",
  "transitions.back.close": "La chiude senza portarla a termine.",
  "transitions.back.phaseM": "Torna in «{phase}»: chi l'aveva mandato lo corregge e lo rimanda.",
  "transitions.back.rejectM": "Lo chiude: non si farà.",
  "transitions.back.closeM": "Lo chiude senza portarlo a termine.",
  "transitions.back.withdraw": "La chiude su richiesta di chi l'ha chiesta: non si farà.",
  "transitions.back.withdrawM": "Lo chiude su richiesta di chi l'ha chiesto: non si farà.",
} satisfies Source;
