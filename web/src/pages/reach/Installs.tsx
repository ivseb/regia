// Le installazioni di un gruppo: una sola si legge subito, tante si aprono e si possono lasciare fuori una per una.
import { environmentName } from "../../components/environments";
import { useT } from "../../i18n/react";
import type { Undescribed } from "../../api/reachApi";

export function Installs({
  items,
  left,
  onToggle,
}: {
  items: Undescribed[];
  left: Set<string>;
  onToggle?: (id: string) => void;
}) {
  const t = useT();
  const line = (i: Undescribed) => (
    <span className="min-w-0 [overflow-wrap:anywhere]">
      {i.application || i.service}
      {i.application && i.service !== i.application && <span className="text-muted"> · {i.service}</span>}
      <span className="text-muted"> · {environmentName(i.environment)}</span>
      {i.url && <span className="text-muted"> · {i.url}</span>}
    </span>
  );
  if (items.length === 1) return line(items[0]);
  return (
    <details>
      <summary className="cursor-pointer text-accent">{t("reach.c.see")}</summary>
      <ul className="m-0 flex max-h-72 list-none flex-col gap-1 overflow-y-auto p-0 pt-2">
        {items.map((i) => (
          <li key={i.id}>
            {onToggle ? (
              <label className="flex items-baseline gap-2">
                <input type="checkbox" checked={!left.has(i.id)} onChange={() => onToggle(i.id)} />
                {line(i)}
              </label>
            ) : (
              line(i)
            )}
          </li>
        ))}
      </ul>
    </details>
  );
}
