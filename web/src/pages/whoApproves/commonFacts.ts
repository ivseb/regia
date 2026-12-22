// Dati comuni ai tipi coinvolti da una politica senza tipo unico (budget, trasferimenti) e conteggio dal vivo
// della condizione sull'insieme di quei tipi: il costruttore di condizioni li usa al posto dei dati di un tipo.
import { useCallback } from "react";
import { useQuery } from "@tanstack/react-query";
import type { FactInfo } from "../../api";
import { homeApi, type CondCount } from "../../api/configHubApi";
import { returnApi } from "../../api/sendbackApi";

export function useCommonFacts(types: string[]): {
  facts: FactInfo[];
  count: (condition: string) => Promise<CondCount>;
} {
  const key = types.join(",");
  const r = useQuery({
    queryKey: ["cond-common-facts", key],
    queryFn: () => returnApi.commonFacts(types),
    enabled: types.length > 0,
    staleTime: 60_000,
  });
  const count = useCallback(
    async (condition: string): Promise<CondCount> => {
      const parts = await Promise.all(types.map((t) => homeApi.count(condition, t)));
      const bad = parts.find((p) => !p.ok);
      if (bad) return bad;
      return {
        ok: true,
        matched: parts.reduce((a, p) => a + p.matched, 0),
        total: parts.reduce((a, p) => a + p.total, 0),
        truncated: parts.some((p) => p.truncated),
        items: parts.flatMap((p) => p.items).slice(0, 5),
      };
    },
    // eslint-disable-next-line react-hooks/exhaustive-deps
    [key],
  );
  return { facts: r.data?.facts ?? [], count };
}
