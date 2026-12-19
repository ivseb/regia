// Testi dei gruppi di chiavi «substitutes.scope.».
import type { Source } from "../types";

export default {
  // 2. Sostituti nella scheda di un'altra persona
  "substitutes.scope.scopeOther":
    "Decide al posto di {name} i passi di approvazione che aspettano {name}: richieste, budget, timesheet e gli altri. Non presiede le sedute e non vota al posto di {name} negli organi: per quelli cambia il ruolo in «Organi e sedute».",
  "substitutes.scope.all.label": "Tutti gli incarichi",
  "substitutes.scope.all.hint":
    "Oltre alle approvazioni, per il periodo ha gli incarichi dati a te di persona, sugli elementi e sull'organizzazione: vede e fa ciò che vedi e fai tu con quegli incarichi. Mai i poteri d'amministratore né la gestione degli accessi.",
  "substitutes.scope.all.hintOther":
    "Oltre alle approvazioni, per il periodo ha gli incarichi dati a {name} di persona, sugli elementi e sull'organizzazione. Mai i poteri d'amministratore né la gestione degli accessi.",
} satisfies Source;
