// Responsabili della configurazione (internal/api/config_owners.go,
// docs/sviluppo/responsabili-configurazione.md): chiamate e query. Tipi e regole pure sono in
// responsabiliModel.ts (rilette qui sotto).
import { useQuery } from "@tanstack/react-query";
import { call } from "./api";
import type { ConfigArea, ConfigObject, ConfigOwner } from "./responsabiliModel";

export * from "./responsabiliModel";

const q = encodeURIComponent;

export const responsabiliApi = {
  owners: (f: { area?: string; kind?: string; key?: string } = {}) => {
    const p = new URLSearchParams();
    for (const [k, v] of Object.entries(f)) if (v) p.set(k, v);
    const s = p.toString();
    return call<{ items: ConfigOwner[] }>("GET", `/config-owners${s ? `?${s}` : ""}`);
  },
  objects: (area?: string) =>
    call<{ items: ConfigObject[] }>("GET", `/config-owners/objects${area ? `?area=${q(area)}` : ""}`),
  add: (b: { area: string; kind: string; key: string; group_id?: string; member_id?: string }) =>
    call<ConfigOwner>("POST", "/config-owners", b),
  remove: (id: string) => call<void>("DELETE", `/config-owners/${q(id)}`),
};

/** I responsabili di un'area (di tutti i suoi oggetti e dell'area intera), per «Lo gestisce». */
export function useConfigOwners(area: ConfigArea, enabled = true) {
  return useQuery({
    queryKey: ["config-owners", area],
    queryFn: () => responsabiliApi.owners({ area }),
    enabled,
    staleTime: 30_000,
  });
}
