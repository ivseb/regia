import { useState } from "react";
import type { PictureCite } from "../../api/discoveryAssistantApi";
import type { Desk } from "./model";
import { useP } from "./picture";
import { useSourceTitle } from "./SourceLine";
import { plain } from "./today";

/** Da dove viene una frase: il nome della fonte, e con un clic le parole esatte. */
export function PictureCites({ d, cites }: { d: Desk; cites: PictureCite[] }) {
  const t = useP();
  const title = useSourceTitle(d);
  const [open, show] = useState<number>();
  // Due passaggi della stessa fonte stanno sotto lo stesso nome.
  const sources = d.view.sources
    .map((s) => ({ source: s, quotes: cites.filter((c) => c.source_id === s.id) }))
    .filter((x) => x.quotes.length);
  if (!sources.length) return null;
  const shown = open === undefined ? undefined : sources[open];
  return (
    <div className="ds-stack dn-tight">
      <div className="dn-cites">
        <small>{t("from")}</small>
        {sources.map(({ source }, i) => (
          <button
            key={source.id}
            type="button"
            className="ds-link"
            aria-expanded={open === i}
            onClick={() => show(open === i ? undefined : i)}
          >
            {title(source)}
          </button>
        ))}
      </div>
      {shown && (
        <div className="ds-inset ds-stack dn-tight" data-testid="picture-quote">
          {shown.quotes.map((c) => (
            <blockquote className="dn-quote" key={c.quote}>
              «{plain(c.quote.replace(/^\[[\d:.]+\]\s*/, ""))}»
              {c.moment && <small>{t("moment", { at: c.moment })}</small>}
            </blockquote>
          ))}
          <button type="button" className="ds-link ds-fit" onClick={() => d.go("sources", shown.source.id)}>
            {t("openSource")}
          </button>
        </div>
      )}
    </div>
  );
}
