import { useLayoutEffect, useRef, useState, type ReactNode } from "react";
import { useT } from "../i18n/react";

// Solo lo scorrimento orizzontale: passando da una scheda all'altra non si perde il punto nella pagina.
export function centerTab(row: HTMLElement) {
  const active =
    row.querySelector<HTMLElement>('[aria-selected="true"]') ?? row.querySelector<HTMLElement>('[aria-current="page"]');
  if (!active || row.scrollWidth <= row.clientWidth) return;
  const r = row.getBoundingClientRect();
  const a = active.getBoundingClientRect();
  if (a.left < r.left || a.right > r.right) row.scrollLeft += a.left - r.left - Math.max(0, (r.width - a.width) / 2);
}

/** La barra rimane una nav o un tablist. Le frecce sono esterne al gruppo e compaiono solo se serve. */
export function TabRail({ children }: { children: ReactNode }) {
  const t = useT();
  const host = useRef<HTMLDivElement>(null);
  const [edges, setEdges] = useState(0);
  useLayoutEffect(() => {
    const row = host.current?.querySelector<HTMLElement>(":scope > nav, :scope > [role=tablist]");
    if (!row) return;
    const measure = () => {
      const room = row.scrollWidth - row.clientWidth;
      setEdges((row.scrollLeft > 1 ? 1 : 0) | (row.scrollLeft < room - 1 ? 2 : 0));
    };
    const position = () => {
      centerTab(row);
      measure();
    };
    position();
    row.addEventListener("scroll", measure, { passive: true });
    const observer = new ResizeObserver(position);
    observer.observe(row);
    for (const child of row.children) observer.observe(child);
    return () => {
      observer.disconnect();
      row.removeEventListener("scroll", measure);
    };
  }, [children]);
  const move = (dir: number) => {
    const row = host.current?.querySelector<HTMLElement>(":scope > nav, :scope > [role=tablist]");
    if (row) row.scrollBy({ left: dir * Math.max(80, row.clientWidth * 0.75) });
  };
  return (
    <div className="ux-rail" ref={host}>
      {edges !== 0 && (
        <button
          type="button"
          className="ux-step"
          disabled={!(edges & 1)}
          aria-label={t("ux.back")}
          onClick={() => move(-1)}
        >
          ‹
        </button>
      )}
      {children}
      {edges !== 0 && (
        <button
          type="button"
          className="ux-step"
          disabled={!(edges & 2)}
          aria-label={t("ux.forward")}
          onClick={() => move(1)}
        >
          ›
        </button>
      )}
    </div>
  );
}
