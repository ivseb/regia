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

export function useLiveUpdates(tenantId: string | undefined) {
  const qc = useQueryClient();
  useEffect(() => {
    if (!tenantId || typeof EventSource === "undefined") return;
    const es = new EventSource("/api/v1/events");
    const live = liveRefresh(qc);
    let timer: number | undefined;
    es.onmessage = () => {
      window.clearTimeout(timer);
      timer = window.setTimeout(live.refresh, 250);
    };
    return () => {
      live.stop();
      window.clearTimeout(timer);
      es.close();
    };
  }, [tenantId, qc]);
}
