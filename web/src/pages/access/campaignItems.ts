// Filtri e azioni in blocco sulle voci di una campagna di revisione: logica pura, provata in
// web/test/campaignItems.test.ts.
import type { Item, ItemFilter } from "../../api/accessApi.ts";
import type { CampaignSearch } from "../../routeSearch.ts";

/** In una campagna aperta si parte dalle voci da decidere; «all» nell'indirizzo toglie il filtro. */
export function itemFilter(s: CampaignSearch, open: boolean): ItemFilter {
  const decision = s.decision ?? (open ? "pending" : "");
  return {
    q: s.q,
    decision: decision === "all" ? "" : decision,
    outcome: s.applied,
    reviewer: s.reviewer,
  };
}

/** La decisione come va scritta nell'indirizzo: quella di partenza non si scrive. */
export function decisionParam(value: string, open: boolean): CampaignSearch["decision"] {
  if (value === (open ? "pending" : "")) return undefined;
  return (value || "all") as CampaignSearch["decision"];
}

/**
 * Le azioni in blocco valgono solo sulle voci in vista: una voce scelta e poi nascosta da un filtro
 * resta fuori, perché nessuno conferma o revoca un accesso che non sta guardando.
 */
export function bulkOf(list: readonly Item[], selected: readonly string[]) {
  const items = list.filter((i) => selected.includes(i.id));
  const idsOf = (outcomes: Item["outcome"][]) => items.filter((i) => outcomes.includes(i.outcome)).map((i) => i.id);
  return {
    ids: items.map((i) => i.id),
    canKeep: items.length > 0 && items.every((i) => i.can_decide),
    toApply: idsOf(["to_apply", "failed"]),
    outside: idsOf(["idp_todo", "app_requested"]),
  };
}
