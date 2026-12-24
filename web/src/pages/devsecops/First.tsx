// I primi di un elenco lungo, con il pulsante che mostra gli altri.
import { useState, type ReactNode } from "react";
import { tr } from "../../i18n/core";

export function useFirst<T>(items: readonly T[], first: number): { items: readonly T[]; more: ReactNode } {
  const [all, setAll] = useState(false);
  const rest = items.length - first;
  if (all || rest <= 0) return { items, more: null };
  return {
    items: items.slice(0, first),
    more: (
      <button type="button" className="btn btn-quiet self-start" onClick={() => setAll(true)}>
        {tr("panels.rel.more", { count: rest })}
      </button>
    ),
  };
}
