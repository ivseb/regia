// «Quattro occhi» (internal/api/quattro_occhi.go, docs/sviluppo/quattro-occhi.md): chiamate e query.
// Tipi e funzioni pure sono in quattroOcchiModel.ts (rilette qui sotto).
import { useQuery } from "@tanstack/react-query";
import { call } from "./api";
import type { Proposal, SensitiveSettings } from "./quattroOcchiModel";

export * from "./quattroOcchiModel";

const q = encodeURIComponent;

export const quattroOcchiApi = {
  list: (f: { status?: string; kind?: string; key?: string; mine?: boolean; todo?: boolean } = {}) => {
    const p = new URLSearchParams();
    if (f.status) p.set("status", f.status);
    if (f.kind) p.set("kind", f.kind);
    if (f.key) p.set("key", f.key);
    if (f.mine) p.set("mine", "1");
    if (f.todo) p.set("todo", "1");
    const s = p.toString();
    return call<{ items: Proposal[] }>("GET", `/config-proposals${s ? `?${s}` : ""}`);
  },
  get: (id: string) => call<Proposal>("GET", `/config-proposals/${q(id)}`),
  approve: (id: string) => call<Proposal>("POST", `/config-proposals/${q(id)}/approve`),
  reject: (id: string, note: string) => call<Proposal>("POST", `/config-proposals/${q(id)}/reject`, { note }),
  withdraw: (id: string) => call<Proposal>("POST", `/config-proposals/${q(id)}/withdraw`),
  sensitive: () => call<SensitiveSettings>("GET", "/config-sensitive"),
  saveSensitive: (kinds: string[]) => call<SensitiveSettings>("PUT", "/config-sensitive", { kinds }),
};

/** Le proposte in attesa su un oggetto (o su una voce): per la riga «C'è una modifica in attesa». */
export function usePendingProposals(kind: string, key = "", enabled = true) {
  return useQuery({
    queryKey: ["config-proposals", "pending", kind, key],
    queryFn: () => quattroOcchiApi.list({ kind, key }),
    enabled,
    staleTime: 15_000,
  });
}
