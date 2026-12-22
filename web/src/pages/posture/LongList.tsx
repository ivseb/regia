// Un elenco che può avere centinaia di applicazioni: le prime voci, un campo per trovarne una e il resto a richiesta.
import { useState, type ReactNode } from "react";
import { useT } from "../../i18n/react";
import { matches } from "../../lib/posture";

const FIRST = 10;
const STEP = 50;

export function LongList<T>({
  items,
  name,
  render,
  className = "",
}: {
  items: T[];
  /** Il testo in cui si cerca. */
  name: (x: T) => string;
  /** Una voce, già dentro il suo <li>. */
  render: (x: T) => ReactNode;
  className?: string;
}) {
  const t = useT();
  const [text, setText] = useState("");
  const [limit, setLimit] = useState(FIRST);
  const found = items.filter((x) => matches(name(x), text));
  return (
    <div className="flex min-w-0 flex-col">
      {items.length > FIRST && (
        <label className="flex max-w-sm flex-col gap-1 pb-3">
          <span className="label">{t("posture.l.find")}</span>
          <input type="search" className="field" value={text} onChange={(e) => setText(e.target.value)} />
        </label>
      )}
      <ul className={`m-0 list-none p-0 ${className}`}>{found.slice(0, limit).map(render)}</ul>
      {items.length > FIRST && (
        <div className="flex flex-wrap items-center gap-3 pt-3 text-muted" aria-live="polite">
          <span>
            {found.length === 0
              ? t("posture.l.none")
              : t("posture.l.shown", { shown: Math.min(limit, found.length), total: found.length })}
          </span>
          {found.length > limit && (
            <button type="button" className="btn" onClick={() => setLimit(limit + STEP)}>
              {t("posture.l.more")}
            </button>
          )}
        </div>
      )}
    </div>
  );
}
