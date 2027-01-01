import type { Notification } from "../../../api";
import type { Key } from "../../../i18n/core";

export const str = (v: unknown) => (typeof v === "string" ? v : "");

/**
 * Il cambio di fase visto dal richiedente: tornata da lui (prima fase), approvata (uscita in avanti da
 * una fase di approvazione), conclusa, ferma (annullata o respinta), altrimenti andata avanti.
 */
type PortalPhase = "back" | "approved" | "closed" | "stopped" | "moved";
export function portalPhase(p: Record<string, unknown>): PortalPhase {
  if (p.to_first === true) return "back";
  if (p.approved === true) return "approved";
  if (p.to_category === "done") return "closed";
  if (p.to_category === "cancelled") return "stopped";
  return "moved";
}
export const PORTAL_GROUP: Record<PortalPhase, Key> = {
  back: "notifications.messages.groupBack",
  approved: "notifications.messages.groupApproved",
  closed: "notifications.messages.groupClosed",
  stopped: "notifications.messages.groupStopped",
  moved: "notifications.messages.groupMoved",
};

/** Avvisi dello stesso giorno sullo stesso elemento: una riga di riepilogo con Silenzia, i dettagli ripiegati. */
export type Group = {
  id: string;
  elementId: string | null;
  key: string;
  title: string;
  type: string;
  items: Notification[];
  /** Avanzamenti della stessa ora verso la stessa fase su richieste diverse: una riga sola («15 richieste sono passate in …»). */
  bundle?: { to: string };
};

/**
 * Nel portale gli avanzamenti di tante richieste alla stessa ora (la stessa fase, lo stesso passaggio) sono una riga sola.
 * Gli altri avvisi si raggruppano per richiesta, tranne quelli di firma: restano sempre in chiaro, uno per riga.
 */
export function groupByElement(items: Notification[], portal = false): Group[] {
  const out: Group[] = [];
  const bundles = new Map<string, Group>();
  const perHour = new Map<string, Set<string>>();
  const moveKey = (n: Notification) => `${str(n.payload.to)}|${n.created_at.slice(0, 13)}`;
  // Solo gli avanzamenti semplici: «è tornata da te», le approvazioni e le chiusure restano ognuna per conto suo.
  const isMove = (n: Notification) =>
    portal && n.kind === "phase" && !n.payload.withdrawn && !!n.element_key && portalPhase(n.payload) === "moved";
  if (portal) {
    for (const n of items) {
      if (!isMove(n)) continue;
      const k = moveKey(n);
      if (!perHour.has(k)) perHour.set(k, new Set());
      perHour.get(k)!.add(n.element_key);
    }
  }
  const byKey = new Map<string, Group>();
  for (const n of items) {
    if (isMove(n) && (perHour.get(moveKey(n))?.size ?? 0) > 1) {
      const k = moveKey(n);
      let b = bundles.get(k);
      if (!b) {
        b = {
          id: `bundle-${k}`,
          elementId: null,
          key: "",
          title: "",
          type: "",
          items: [],
          bundle: { to: str(n.payload.to) },
        };
        bundles.set(k, b);
        out.push(b);
      }
      b.items.push(n);
      continue;
    }
    if (n.kind === "approval") {
      // La firma richiesta non finisce in un gruppo: si vede e si apre da sola.
      out.push({ id: `_${n.id}`, elementId: n.element_id, key: "", title: n.title, type: n.type, items: [n] });
      continue;
    }
    const k = n.element_key || `_${n.id}`;
    let g = byKey.get(k);
    if (!g) {
      g = { id: k, elementId: n.element_id, key: n.element_key, title: n.title, type: n.type, items: [] };
      byKey.set(k, g);
      out.push(g);
    }
    g.items.push(n);
  }
  return out;
}
