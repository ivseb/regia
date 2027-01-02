import type { useT } from "../../i18n/react";

/** I numeri di un import di conti, in una riga. */
export function countsText(t: ReturnType<typeof useT>, c: Record<string, number>): string {
  return t("access.accounts.counts", {
    added: c.added ?? 0,
    removed: c.removed ?? 0,
    changed: c.changed ?? 0,
    unmatched: c.unmatched ?? 0,
    verified: c.verified ?? 0,
  });
}
