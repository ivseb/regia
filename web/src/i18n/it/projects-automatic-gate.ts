// Cancello di fase senza firma: si apre da solo quando i documenti richiesti sono approvati.
import type { Source } from "../types";

export default {
  "projects.autoGate.documents": {
    one: "Si apre da solo quando è approvato:",
    other: "Si apre da solo quando sono approvati:",
  },
  "projects.autoGate.author": "lo scrive {name}",
  "projects.autoGate.previous": "Si apre da solo dopo «{name}», quando sono approvati i documenti richiesti.",
  "projects.autoGate.work":
    "Si apre da solo quando il lavoro della fase è concluso. Qui non ci sono documenti richiesti.",
  "projects.autoGate.check":
    "Qui non ci sono né documenti richiesti né lavoro nel piano. Quando la fase è conclusa, premi «Controlla ora».",
  "projects.autoGate.ready": "Non manca niente: si apre da solo tra poco.",
  "projects.autoGate.wasRejected": "Era stato respinto. Ora non serve più una firma: premi «Controlla ora».",
  "projects.autoGate.checkNow": "Controlla ora",
  "projects.autoGate.opened": "Si è aperto da solo il {date}, senza firma.",
  "projects.autoGate.toggle": "Ferma la fase successiva finché manca qualcosa",
  "projects.autoGate.head": "il cancello si apre da solo",
  "projects.autoGate.headMissing": {
    one: "il cancello si apre da solo: manca un documento",
    other: "il cancello si apre da solo: mancano {count} documenti",
  },
  "projects.autoGate.plan": "si apre da solo",
  "projects.autoGate.held": "Il cancello della fase «{phase}» è ancora chiuso",
  "projects.autoGate.history.documents":
    "Il cancello «{phase}» si è aperto da solo: tutti i documenti richiesti sono approvati",
  "projects.autoGate.history.work": "Il cancello «{phase}» si è aperto da solo: il lavoro della fase è concluso",
  "projects.autoGate.history.check": "ha fatto aprire il cancello «{phase}»: la fase non ha documenti richiesti",
} satisfies Source;
