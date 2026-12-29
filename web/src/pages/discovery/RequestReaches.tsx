import { useState } from "react";
import type { Desk } from "./model";
import { useR } from "./reach";
import { reachesToSend, withVerdict } from "./reachPath";

/** Le ricerche su «dove tocca» che possono accompagnare la richiesta: di partenza va la prima. */
export function useReaches(d: Desk) {
  const list = reachesToSend(d.view.lookups).slice(0, 3);
  const [chosen, choose] = useState(list.slice(0, 1).map((l) => l.id));
  return { list, chosen, choose };
}

export function RequestReaches({ list, chosen, choose }: ReturnType<typeof useReaches>) {
  const r = useR();
  if (!list.length) return null;
  return (
    <div>
      {list.map((l) => (
        <label key={l.id} className="ds-check">
          <input
            type="checkbox"
            checked={chosen.includes(l.id)}
            onChange={(ev) => choose(ev.target.checked ? [...chosen, l.id] : chosen.filter((id) => id !== l.id))}
          />
          {r("send", { count: withVerdict(l.result.reach!.apps, "change").length, question: l.question })}
        </label>
      ))}
      <small>{r("sendHint")}</small>
    </div>
  );
}
