import { useEffect } from "react";
import { isCancelledError, useQueryClient, type Query, type QueryClient } from "@tanstack/react-query";

const sharedData = (q: Query) => q.queryKey[0] !== "me";

// Le notifiche di altri utenti possono arrivare più spesso di quanto duri
// una lettura, per esempio l'anteprima di Discovery. Riavviarla a ogni evento
// lascerebbe la schermata ferma. Accodiamo un solo aggiornamento per lettura.
export function liveRefresh(client: QueryClient) {
  const waiting = new WeakSet<Promise<unknown>>();
  let stopped = false;

  function refresh() {
    if (stopped) return;
    for (const query of client.getQueryCache().findAll({ fetchStatus: "fetching", predicate: sharedData })) {
      const current = query.promise;
      if (!current || waiting.has(current)) continue;
      waiting.add(current);
      const followUp = () => {
        // Un cambio di organizzazione o una nuova lettura supera l'evento in attesa.
        if (stopped || (query.promise && query.promise !== current)) return;
        void client.invalidateQueries(
          { queryKey: query.queryKey, exact: true, predicate: (q) => q === query },
          { cancelRefetch: false },
        );
      };
      void current.then(followUp, (error: unknown) => {
        if (!isCancelledError(error)) followUp();
      });
    }
    void client.invalidateQueries({ predicate: sharedData }, { cancelRefetch: false });
  }
  return {
    refresh,
    stop: () => {
      stopped = true;
    },
  };
}

// Un evento arriva per ogni modifica di chiunque nell'organizzazione e fa rileggere tutta la pagina aperta. Il primo
// si segue subito; i successivi si raccolgono, perché con molte persone al lavoro la pagina non si rilegga di continuo.
const SETTLE = 250;
const GAP = 3000;

export function paced(run: () => void) {
  let timer: ReturnType<typeof setTimeout> | undefined;
  let last = -Infinity;
  return {
    event() {
      if (timer !== undefined) return;
      const wait = Math.max(SETTLE, last + GAP - Date.now());
      timer = setTimeout(() => {
        timer = undefined;
        last = Date.now();
        run();
      }, wait);
    },
    stop() {
      clearTimeout(timer);
      timer = undefined;
    },
  };
}

export function useLiveUpdates(tenantId: string | undefined) {
  const qc = useQueryClient();
  useEffect(() => {
    if (!tenantId || typeof EventSource === "undefined") return;
    const es = new EventSource("/api/v1/events");
    const live = liveRefresh(qc);
    const pace = paced(live.refresh);
    es.onmessage = pace.event;
    return () => {
      live.stop();
      pace.stop();
      es.close();
    };
  }, [tenantId, qc]);
}
