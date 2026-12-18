// Parti del progetto ferme a un cancello di fase: l'avviso nella testata del progetto, per chi coordina.
import type { Source } from "../types";

export default {
  "progetti.ferme.quiet": {
    one: "Una parte aspetta il cancello della fase «{phase}», già in approvazione.",
    other: "{count} parti aspettano il cancello della fase «{phase}», già in approvazione.",
  },
  "progetti.ferme.accepted": {
    one: "Una è già stata accettata dalla sua area.",
    other: "{count} sono già state accettate dalle loro aree.",
  },
  "progetti.ferme.plan": "Apri il piano",
} satisfies Source;
