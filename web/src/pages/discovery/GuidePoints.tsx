import { useState } from "react";
import type { Desk } from "./model";
import { findPoints, pointsOf } from "./talk";
import { useTalkText } from "./useTalkText";

const shown = 8;

/** I punti di cui si vuole parlare: si vedono sempre, si tolgono e se ne aggiungono altri dalla Discovery aperta. */
export function GuidePoints({ d, value, change }: { d: Desk; value: string[]; change: (ids: string[]) => void }) {
  const t = useTalkText();
  const [finding, find] = useState<string>();
  const all = pointsOf(d);
  const chosen = all.filter((p) => value.includes(p.id));
  if (!all.length) return null;
  const left = findPoints(
    all.filter((p) => !value.includes(p.id)),
    finding ?? "",
  );
  return (
    <div className="ds-stack dn-tight" data-testid="talk-points">
      {!!chosen.length && (
        <>
          <span>{t("points")}</span>
          <ul className="dn-points">
            {chosen.map((p) => (
              <li key={p.id}>
                <span className="dn-clip">{p.text}</span>
                <button
                  type="button"
                  aria-label={t("pointRemove", { text: p.text })}
                  onClick={() => change(value.filter((id) => id !== p.id))}
                >
                  ×
                </button>
              </li>
            ))}
          </ul>
        </>
      )}
      {finding === undefined ? (
        <button type="button" className="ds-link ds-fit" onClick={() => find("")}>
          {t("pointAdd")}
        </button>
      ) : (
        <div className="ds-inset ds-stack dn-tight">
          <label>
            {t("pointFind")}
            <input className="field" type="search" autoFocus value={finding} onChange={(ev) => find(ev.target.value)} />
          </label>
          {left.slice(0, shown).map((p) => (
            <button key={p.id} type="button" className="ds-link ds-fit" onClick={() => change([...value, p.id])}>
              {p.text}
            </button>
          ))}
          {!left.length && <small>{t("pointNone")}</small>}
          <button type="button" className="btn ds-fit" onClick={() => find(undefined)}>
            {t("done")}
          </button>
        </div>
      )}
    </div>
  );
}
