import { euro } from "../../components/ui";
import { lookup, type Key } from "../../i18n/core";
import type { CorrectionValue } from "../../lib/correction";
import { correctionValue } from "../../lib/correctionValue";
import { historyLabel, named, words, type HistoryEntry, type HistoryTranslator } from "./historyText";

export function fieldLine({ t, h, field, added, removed }: HistoryEntry, fieldNames: Record<string, string>): string {
  // Titolo e valutazione del tempo sono salvati come testo, gli altri campi come oggetti.
  const addedS: unknown = added;
  const removedS: unknown = removed;
  if (field === "estimate_over")
    return t("requestData.historyOver", {
      estimate: euro(Number(added?.estimate_cents) || 0),
      excess: euro(Number(added?.excess_cents) || 0),
      reason: String(added?.reason ?? ""),
    });
  if (field === "correction") return correctionLine(t, "correction.history", added, removed);
  if (field === "demand" && Array.isArray(added?.changes) && added.changes.length > 0)
    return demandLine(t, added.changes as DataChange[], String(added.reason ?? ""));
  if (field === "demand" && added?.reason) return t("requestData.history", { reason: String(added.reason) });

  switch (field) {
    case "demand":
      return h("field.demand");
    case "impact":
      return h("field.impact");
    case "application":
      return h("field.application");
    case "title":
      return typeof addedS === "string" ? h("field.titleTo", { title: addedS }) : h("field.title");
    case "body":
      return h("field.body");
    case "time_rating": {
      const to = typeof addedS === "string" ? (named(`time.${addedS}`) ?? addedS) : null;
      const was = typeof removedS === "string" ? (named(`time.${removedS}`) ?? removedS) : null;
      if (to && was) return h("field.ratingToWas", { to, was });
      if (to) return h("field.ratingTo", { to });
      if (was) return h("field.ratingWas", { was });
      return h("field.rating");
    }
  }
  if (!field) return h("field.unknown");
  if (field.startsWith("fields.")) {
    const key = field.slice(7);
    return h("field.custom", { name: fieldNames[key] ?? words(key) });
  }
  const label = historyLabel(`fieldlabel.${field}`);
  return label !== undefined
    ? h("field.other", { what: label })
    : h("field.custom", { name: fieldNames[field] ?? words(field) });
}

/** Un dato bloccato corretto: da che valore a che valore, e perché. */
function correctionLine(
  t: HistoryTranslator,
  key: "correction.history" | "correction.historyAdmin",
  added: Record<string, unknown> | null,
  removed: unknown,
): string {
  const kind = String(added?.kind ?? "");
  return t(key, {
    name: String(added?.name ?? ""),
    from: correctionValue(kind, removed as CorrectionValue),
    to: correctionValue(kind, { value: added?.value, label: added?.label as string | undefined }),
    reason: String(added?.reason ?? ""),
  });
}

type DataChange = { key: string; kind: string; from: CorrectionValue; to: CorrectionValue };

/** I dati della richiesta cambiati, uno per uno, con il motivo se c'è. */
function demandLine(t: HistoryTranslator, changes: DataChange[], reason: string): string {
  const line = changes
    .map((c) =>
      t("correction.historyChange", {
        name: t(`correction.data.${c.key}` as Key),
        from: correctionValue(c.kind, c.from),
        to: correctionValue(c.kind, c.to),
      }),
    )
    .join("; ");
  return reason ? `${line}. ${t("correction.historyReason", { reason })}` : line;
}

/** Un'azione d'ufficio di chi amministra: cosa ha fatto, al posto di chi, e perché. */
export function byAdminLine(
  t: HistoryTranslator,
  action: string | null,
  added: Record<string, unknown> | null,
): string {
  if ((action ?? "").startsWith("field.locked.") && added?.before && added?.name)
    return correctionLine(t, "correction.historyAdmin", added, added.before);
  const a = (action ?? "").startsWith("field.locked.") ? "field.locked" : (action ?? "");
  const what = lookup(`byAdmin.azione.${a}`) ?? t("byAdmin.azione.generic");
  const who = typeof added?.in_place_of === "string" ? added.in_place_of : "";
  const line = who
    ? t("byAdmin.history.line", { action: what, who })
    : t("byAdmin.history.lineNoWho", { action: what });
  return typeof added?.reason === "string" && added.reason
    ? t("byAdmin.history.reason", { line, reason: added.reason })
    : line;
}
