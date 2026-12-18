// Più organizzazioni: che cosa aspetta la persona nelle altre (selettore, C31) e «questo è nell'organizzazione X:
// vai» quando si apre l'indirizzo di un elemento che sta in un'altra (C30). Il server guarda solo le
// organizzazioni di cui la persona è membro (internal/api/org_da_fare.go, org_dove.go).
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useRouterState } from "@tanstack/react-router";
import type { ReactNode } from "react";
import { ApiError, api, call, type Me } from "./api";
import { useT } from "./i18n/react";
import { ErrorNote } from "./ui";

type DaFareAltrove = { items: { tenant_id: string; total: number }[] };
type Dove = { items: { tenant_id: string; name: string }[] };

/**
 * Le cose da fare nelle altre organizzazioni, per tenant_id. Si chiedono solo quando la persona si avvicina al
 * selettore (`wanted`), non a ogni pagina. Vuoto con una sola organizzazione.
 */
export function useDaFareAltrove(me: Me, wanted: boolean): Map<string, number> {
  const several = me.tenants.length > 1 && !!me.active_tenant && wanted;
  const q = useQuery({
    queryKey: ["da-fare-altrove", me.active_tenant?.tenant_id],
    queryFn: () => call<DaFareAltrove>("GET", "/me/da-fare-altrove"),
    enabled: several,
    staleTime: 60_000,
  });
  return new Map((q.data?.items ?? []).map((x) => [x.tenant_id, x.total]));
}

/** La chiave di un elemento in un indirizzo («/e/REQ-12», «/progetti/PRJ-3/piano»), se c'è. */
export function chiaveNelPercorso(path: string): string | null {
  const m = /(?:^|\/)([A-Za-z][A-Za-z0-9_]*-\d+)(?:\/|$)/.exec(path);
  return m ? m[1].toUpperCase() : null;
}

/**
 * Se la chiave esiste in un'altra organizzazione della persona, dice dov'è e offre di andarci.
 * Non mostra nulla se non c'è (o se la persona ha una sola organizzazione).
 */
export function AltraOrganizzazione({ me, refKey }: { me: Me; refKey?: string }) {
  const t = useT();
  const qc = useQueryClient();
  const path = useRouterState({ select: (s) => s.location.pathname });
  const key = refKey ?? chiaveNelPercorso(path);
  const q = useQuery({
    queryKey: ["dove", me.active_tenant?.tenant_id, key?.toUpperCase()],
    queryFn: () => call<Dove>("GET", `/me/dove?key=${encodeURIComponent(key!)}`),
    enabled: !!key && me.tenants.length > 1,
    staleTime: 60_000,
  });
  const go = useMutation({
    mutationFn: api.switchTenant,
    onSuccess: (m) => {
      qc.setQueryData(["me"], m);
      qc.resetQueries({ predicate: (x) => !(x.queryKey.length === 1 && x.queryKey[0] === "me") });
    },
  });
  const where = q.data?.items ?? [];
  if (where.length === 0) return null;
  return (
    <div
      className="flex max-w-[60ch] flex-col gap-2 px-4 py-4 md:px-7"
      data-testid="altra-organizzazione"
      role="status"
    >
      {where.map((o) => (
        <div key={o.tenant_id} className="flex flex-col gap-2">
          <p className="m-0">{t("organizzazioni.altrove", { key: key ?? "", name: o.name })}</p>
          <div>
            <button
              type="button"
              className="btn btn-primary touch-44"
              disabled={go.isPending}
              onClick={() => go.mutate(o.tenant_id)}
            >
              {t("organizzazioni.vaiA", { name: o.name })}
            </button>
          </div>
        </div>
      ))}
      <ErrorNote error={go.error} />
    </div>
  );
}

/**
 * La scheda di un elemento: se la chiave non esiste qui ma sta in un'altra organizzazione della persona,
 * al posto di «non trovato» dice dov'è. Condivide la richiesta della scheda (stessa chiave), quindi non
 * costa nulla finché l'elemento si trova.
 */
export function ElementoOAltrove({ refKey, children }: { refKey: string; children: ReactNode }) {
  const me = useQuery({ queryKey: ["me"], queryFn: api.me });
  const detail = useQuery({ queryKey: ["element", refKey], queryFn: () => api.element(refKey) });
  const mancante = detail.error instanceof ApiError && detail.error.status === 404;
  const dove = useQuery({
    queryKey: ["dove", me.data?.active_tenant?.tenant_id, refKey.toUpperCase()],
    queryFn: () => call<Dove>("GET", `/me/dove?key=${encodeURIComponent(refKey)}`),
    enabled: mancante && (me.data?.tenants.length ?? 0) > 1,
    staleTime: 60_000,
  });
  if (mancante && me.data && (dove.data?.items.length ?? 0) > 0)
    return <AltraOrganizzazione me={me.data} refKey={refKey} />;
  return <>{children}</>;
}
