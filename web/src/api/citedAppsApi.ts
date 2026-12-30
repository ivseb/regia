// Le applicazioni citate dal documento da cui la richiesta è nata (internal/api/demand/cited_apps.go). Si leggono con
// l'analisi della richiesta.
import { call, q } from "../http";

export type CitedApp = {
  id: string;
  name: string;
  effect: "new" | "change" | "same" | "unsure";
  note: string;
  /** In Architettura c'è. Chiave e team mancano se chi legge non può vedere l'applicazione. */
  registered: boolean;
  application_id?: string;
  application_key?: string;
  team?: string;
};

export const citedAppsApi = {
  link: (id: string, application_id: string) =>
    call<void>("PATCH", `/demand/cited-applications/${q(id)}`, { application_id }),
  drop: (id: string) => call<void>("DELETE", `/demand/cited-applications/${q(id)}`),
};
