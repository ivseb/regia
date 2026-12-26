import { useState, type ReactNode } from "react";
import type { PictureItem } from "../../api/discoveryAssistantApi";
import { useP } from "./picture";

/** Una parte del quadro: le prime voci, le altre a richiesta. Chi decide deve poterla leggere in due minuti. */
export function PictureList({
  title,
  items,
  first,
  children,
}: {
  title: string;
  items: PictureItem[];
  first: number;
  children: (item: PictureItem) => ReactNode;
}) {
  const t = useP();
  const [all, show] = useState(false);
  if (!items.length) return null;
  // Nascondere una voce sola costa un clic e non accorcia niente.
  const cut = !all && items.length > first + 1;
  return (
    <section className="ds-stack">
      <h2>{title}</h2>
      <ul className="dn-found ds-stack">{(cut ? items.slice(0, first) : items).map(children)}</ul>
      {cut && (
        <button
          type="button"
          className="btn ds-fit"
          aria-label={t("more", { count: items.length - first }) + ": " + title}
          onClick={() => show(true)}
        >
          {t("more", { count: items.length - first })}
        </button>
      )}
    </section>
  );
}
