import { useMemo } from "react";
import { useQuery } from "@tanstack/react-query";
import { featureOn, cveOnly, MODULE_TYPES, moduleOn, pathVisible, type ModuleKey } from "./modules";
import { type Me } from "./api";
import { useTypeNames } from "./api/typesApi";
import { freeText } from "./views/freeText";
import { testingApi } from "./api/testingApi";
import { panelsApi } from "./api/panelsApi";

// Tipi cercati dalla palette, nell'ordine in cui compaiono i gruppi dei risultati.
export const ALL_TYPES = [
  ...new Set([
    "business_request",
    "impact",
    "epic",
    "story",
    "task",
    "bug",
    "application",
    "logical_asset",
    "page",
    "capability",
    "risk",
    "incident",
    "ict_provider",
    "control",
    "evidence",
    ...Object.values(MODULE_TYPES).flat(),
  ]),
];

/** La query di una ricerca libera: i tipi da guardare e le parole scritte. */
export function paletteQuery(text: string, types: string[] = ALL_TYPES): string | null {
  const words = freeText(text);
  return types.length && words ? `tipo: ${types.join(", ")} ${words}` : null;
}

export function useSearchTypes(me?: Me) {
  const tn = useTypeNames();
  // La ricerca non guarda nei moduli spenti del tenant.
  // I tipi creati dall'organizzazione (Configurazione → Tipi) si cercano come gli altri.
  const custom = tn.items.filter((t) => !t.is_system && !ALL_TYPES.includes(t.key)).map((t) => t.key);
  const customKey = custom.join(",");
  const types = useMemo(
    () =>
      [...ALL_TYPES, ...customKey.split(",").filter(Boolean)].filter((t) => {
        if (cveOnly(me))
          return (
            (t === "change" && featureOn(me, "changes")) || (t === "security_test" && featureOn(me, "security_tests"))
          );
        const owner = (Object.keys(MODULE_TYPES) as ModuleKey[]).find((k) => MODULE_TYPES[k].includes(t));
        return !owner || moduleOn(me, owner);
      }),
    [me, customKey],
  );
  return types;
}

export function useRelatedResults(me: Me | undefined, text: string, scope = "") {
  const org = me?.active_tenant;
  const canRead = org?.permissions.some((p) => p === "*" || p === "element.read");
  const q = text.trim();
  const enabled = !!canRead && q.length >= 2;
  const cycles = useQuery({
    queryKey: ["global-cycles", org?.member_id, q],
    queryFn: () => testingApi.cycles({ q }),
    enabled: enabled && (!scope || scope === "cycles") && pathVisible(me, "/test/cycles"),
    staleTime: 30_000,
    retry: false,
  });
  // Un solo quadro per tutti i termini, riusato durante la digitazione.
  const releases = useQuery({
    queryKey: ["global-releases", org?.member_id],
    queryFn: () => panelsApi.rilasci(),
    enabled: enabled && (!scope || scope === "releases") && pathVisible(me, "/releases"),
    staleTime: 60_000,
    retry: false,
  });
  const groups = useMemo(() => {
    const words = q.toLocaleLowerCase().split(/\s+/);
    return releases.isEnabled
      ? (releases.data?.groups.filter((g) => {
          const match = [
            g.key,
            g.title,
            g.change,
            g.request?.key,
            g.request?.title,
            ...g.components.flatMap((c) => [c.application_ref, c.application, c.service, c.to]),
            ...g.expected.flatMap((e) => [e.name, e.version, e.application_ref]),
          ]
            .join(" ")
            .toLocaleLowerCase();
          return words.every((w) => match.includes(w));
        }) ?? [])
      : [];
  }, [q, releases.data, releases.isEnabled]);
  return {
    groups,
    cycles: cycles.isEnabled ? (cycles.data?.items ?? []) : [],
    loading: cycles.isFetching || releases.isFetching,
    error: (cycles.isEnabled && cycles.error) || (releases.isEnabled && releases.error),
  };
}
