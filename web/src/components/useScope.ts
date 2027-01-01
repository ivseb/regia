import { useMemo, useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { scopeApi, type ScopePlan } from "../api/scopeApi";
import { pathVisible } from "../modules";
import { readsWholeOrg } from "../lib/orgReach";
import { useMe } from "../shell";

const empty: ScopePlan[] = [];
export const planLabel = (p: ScopePlan) => [p.name, p.version, p.team, p.environment].filter(Boolean).join(" · ");
export function useScope() {
  const me = useMe().data;
  const q = useQuery({
    queryKey: ["scope", me?.active_tenant?.member_id],
    // I piani di rilascio seguono le applicazioni di tutta l'organizzazione: come la voce «Rilasci» del
    // menu, li legge chi legge l'organizzazione.
    enabled: !!me?.active_tenant && pathVisible(me, "/releases") && readsWholeOrg(me),
    queryFn: scopeApi.board,
    staleTime: 20000,
    retry: false,
  });
  const plans = q.data?.plans ?? empty;
  const index = useMemo(() => {
    const m = new Map<string, ScopePlan[]>();
    for (const p of plans) for (const k of p.keys) m.set(k, [...(m.get(k) ?? []), p]);
    return m;
  }, [plans]);
  return {
    plans,
    index,
    error: q.error,
    manage: q.data?.manage,
    write: q.data?.manage || me?.active_tenant?.permissions.includes("element.write"),
  };
}
export function useScopeEdit(done?: () => void) {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: scopeApi.update,
    onSuccess: async () => {
      await Promise.all(
        ["scope", "release", "releases", "pannelli", "certification"].map((k) =>
          qc.invalidateQueries({ queryKey: [k] }),
        ),
      );
      done?.();
    },
  });
}
export function usePlanFilter() {
  const { plans, index } = useScope();
  const [chosen, set] = useState("");
  const filter = chosen === "-" || plans.some((p) => p.id === chosen) ? chosen : "";
  const accepts = useMemo(
    () => (key: string) =>
      !filter || (filter === "-" ? !index.has(key) : !!index.get(key)?.some((p) => p.id === filter)),
    [filter, index],
  );
  return { filter, set, accepts, index };
}
