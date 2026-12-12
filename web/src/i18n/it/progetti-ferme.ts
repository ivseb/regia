// Parti del progetto ferme a un cancello di fase: l'avviso nella testata del progetto, per chi coordina.
import type { Source } from "../types";

export default {
  "progetti.ferme.title": {
    one: "Una parte è ferma: aspetta il cancello della fase «{phase}»",
    other: "{count} parti sono ferme: aspettano il cancello della fase «{phase}»",
  },
  "progetti.ferme.open": "L'approvazione del cancello non è ancora stata chiesta: finché non è approvato, le parti delle fasi che seguono non possono partire.",
  "progetti.ferme.quiet": {
    one: "Una parte aspetta il cancello della fase «{phase}», già in approvazione.",
    other: "{count} parti aspettano il cancello della fase «{phase}», già in approvazione.",
  },
  "progetti.ferme.rejected": "L'approvazione del cancello è stata respinta: finché non è approvato, le parti delle fasi che seguono non possono partire.",
  "progetti.ferme.accepted": { one: "Una è già stata accettata dalla sua area.", other: "{count} sono già state accettate dalle loro aree." },
  "progetti.ferme.ask": "Chiedi l'approvazione del cancello",
  "progetti.ferme.plan": "Apri il piano",
} satisfies Source;
