// Frasi della storia sui requisiti. Le azioni in blocco stanno sulla richiesta o sul progetto e contano quanti ne hanno
// toccati.
import type { HistoryEntry } from "./historyText";

export function requirementLine({ h, field, added }: Pick<HistoryEntry, "h" | "field" | "added">): string {
  switch (field) {
    case "bulk_accept":
    case "bulk_ready":
    case "bulk_verify":
      return h(`requirementBulk.${field.slice("bulk_".length)}`, { count: Number(added?.done) || 0 });
    case "ready":
      return h("requirementReady");
    case "criterion":
      return h("requirementCriterion");
  }
  return h("requirementCreated");
}
