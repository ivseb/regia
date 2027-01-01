import type { Run } from "./PhaseControls";
import { useMemo, useRef, useState, type PointerEvent as RPointerEvent } from "react";
import { useNavigate } from "@tanstack/react-router";
import { projectsApi, type PlanItem } from "../../api/projectsApi";
import { cascadeFrom, type Span } from "./plan-logic";
import * as cal from "../../lib/calendar";

type Drag = { id: string; mode: "move" | "start" | "end"; orig: Span; milestone: boolean };

type DragOptions = {
  items: PlanItem[];
  base: Map<string, Span>;
  px: number;
  canEdit: boolean;
  busy: boolean;
  run: Run;
};

/** La prima pressione mostra già la cascata. Dopo il rilascio teniamo l'anteprima
 * finché il server non restituisce il piano aggiornato, per evitare uno scatto. */
export function usePlanDrag({ items, base, px, canEdit, busy, run }: DragOptions) {
  const nav = useNavigate();
  const [drag, setDrag] = useState<Drag | null>(null);
  const [delta, setDelta] = useState(0);
  const [pending, setPending] = useState<Map<string, Span> | null>(null);
  // Gli eventi del puntatore possono arrivare prima del prossimo render.
  const dragRef = useRef<{ x0: number; moved: boolean } | null>(null);
  // Date mostrate: quelle salvate, più l'anteprima del trascinamento con la cascata.
  const spans = useMemo(() => {
    if (pending) return pending;
    if (!drag) return base;
    const all = new Map(base);
    const o = drag.orig;
    let next: Span;
    if (drag.mode === "move") {
      const s = cal.nextWorkday(cal.addDays(o.s, delta));
      next = drag.milestone ? { s, e: s } : { s, e: cal.endAfter(s, cal.workdays(o.s, o.e)) };
    } else if (drag.mode === "end") {
      next = { s: o.s, e: Math.max(o.s, cal.addDays(o.e, delta)) };
    } else {
      next = { s: Math.min(o.e, cal.nextWorkday(cal.addDays(o.s, delta))), e: o.e };
    }
    all.set(drag.id, next);
    return cascadeFrom(items, all, drag.id);
  }, [base, drag, delta, pending, items]);

  function onDown(e: RPointerEvent<HTMLDivElement>, it: PlanItem, span: Span, isGhost: boolean) {
    if (!canEdit || busy) return;
    const r = e.currentTarget.getBoundingClientRect();
    const off = e.clientX - r.left;
    const edge = Math.min(10, r.width / 3);
    const mode: Drag["mode"] =
      isGhost || it.kind === "milestone" ? "move" : off < edge ? "start" : off > r.width - edge ? "end" : "move";
    e.currentTarget.setPointerCapture(e.pointerId);
    dragRef.current = { x0: e.clientX, moved: false };
    setDrag({ id: it.id, mode, orig: span, milestone: it.kind === "milestone" });
    setDelta(0);
  }

  function onMove(e: RPointerEvent<HTMLDivElement>) {
    const d = dragRef.current;
    if (!d) return;
    const dx = e.clientX - d.x0;
    if (Math.abs(dx) > 3) d.moved = true;
    setDelta(Math.round(dx / px));
  }

  function onUp(it: PlanItem) {
    const d = dragRef.current;
    dragRef.current = null;
    if (!d) return;
    if (!d.moved) {
      setDrag(null);
      nav({ to: "/e/$key", params: { key: it.key } });
      return;
    }
    if (!drag) return;
    const final = spans.get(drag.id) ?? drag.orig;
    setDrag(null);
    if (it.start && final.s === drag.orig.s && final.e === drag.orig.e) return;
    setPending(spans);
    run(() => projectsApi.schedule(drag.id, cal.fmt(final.s), cal.fmt(final.e))).finally(() => setPending(null));
  }

  function onCancel() {
    dragRef.current = null;
    setDrag(null);
  }

  return { spans, draggingId: drag?.id, onDown, onMove, onUp, onCancel };
}
