// I primi di un elenco lungo, con il pulsante che ne mostra altri: al più STEP per volta, perché centinaia di righe aperte
// insieme rallentano la pagina.
import { useState, type ReactNode } from "react";
import { tr } from "../../i18n/core";

const STEP = 50;

export function useFirst<T>(items: readonly T[], first: number): { items: readonly T[]; more: ReactNode } {
  const [extra, setExtra] = useState(0);
  const shown = first + extra;
  const rest = items.length - shown;
  if (rest <= 0) return { items, more: null };
  return {
    items: items.slice(0, shown),
    more: (
      <button type="button" className="btn btn-quiet self-start" onClick={() => setExtra(extra + STEP)}>
        {rest > STEP ? tr("panels.rel.moreOf", { count: STEP, total: rest }) : tr("panels.rel.more", { count: rest })}
      </button>
    ),
  };
}
