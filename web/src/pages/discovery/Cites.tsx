import { fmtDate } from "../../i18n/format";
import type { Desk, Source } from "./model";
import { materialOf, useN } from "./notebook";
import { sourceDate, useSourceTitle } from "./SourceLine";
import { useDoc } from "./documentText";
import { numbered } from "./today";

/**
 * Come il documento chiama una fonte: l'area e la data, mai il nome delle persone. Un documento senza area
 * si riconosce dal titolo; di un incontro si dice solo che è un incontro. Due fonti con lo stesso nome portano un numero.
 */
export function useCiteName(d: Desk) {
  const t = useDoc();
  const plain = (s: Source) => {
    const m = materialOf(d, s.id);
    const area = m.area || (m.meeting_id && materialOf(d, m.meeting_id).area);
    const name = area || (s.kind === "document" ? s.title : t(`source.${s.kind}`));
    return t("source.name", { name, date: fmtDate(sourceDate(d, s), { day: "numeric", month: "long" }) });
  };
  const names = numbered(
    d.view.sources.filter((s) => !s.private).map((s) => ({ id: s.id, at: s.at, name: plain(s) })),
    (name, number) => t("source.numbered", { name, number }),
  );
  return (s: Source) => names.get(s.id) ?? plain(s);
}

/** Le fonti comuni citate da un testo, nella versione che si legge oggi. */
export const citedSources = (d: Desk, cites: string[]) =>
  d.view.sources.filter((s) => !s.private && cites.some((c) => c.split(":")[0] === s.id));

export function Cites({ d, cites }: { d: Desk; cites: string[] }) {
  const t = useDoc();
  const name = useCiteName(d);
  const list = citedSources(d, cites);
  if (!list.length) return null;
  return (
    <div className="dn-cites">
      <small>{t("from")}</small>
      {list.map((s) => (
        <button key={s.id} type="button" className="ds-link" onClick={() => d.go("sources", s.id)}>
          {name(s)}
        </button>
      ))}
    </div>
  );
}

export function CitePicker({ d, value, change }: { d: Desk; value: string[]; change: (cites: string[]) => void }) {
  const t = useDoc();
  const tr = useN();
  const title = useSourceTitle(d);
  const shared = d.view.sources.filter((s) => !s.private);
  if (!shared.length) return null;
  const ref = (s: Source) => value.find((c) => c.split(":")[0] === s.id);
  return (
    <details>
      <summary>{t("cites.pick", { count: citedSources(d, value).length })}</summary>
      <div className="dn-scroll">
        {shared.map((s) => (
          <label className="ds-check" key={s.id}>
            <input
              type="checkbox"
              checked={!!ref(s)}
              disabled={!ref(s) && value.length >= 80}
              onChange={(ev) =>
                change(ev.target.checked ? [...value, s.id + ":" + s.version] : value.filter((c) => c !== ref(s)))
              }
            />
            {title(s)} · {tr(`kind.${s.kind}`)} · {fmtDate(sourceDate(d, s))}
          </label>
        ))}
      </div>
    </details>
  );
}
