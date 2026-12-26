import { useState } from "react";
import type { PictureItem } from "../../api/discoveryAssistantApi";
import { AiMark } from "../../components/AiMark";
import type { Desk } from "./model";
import { useSaveEntry } from "./notebook";
import { pictureChange, useP } from "./picture";
import { ofKind } from "./pictureItems";
import { PictureAsk, PictureAsked } from "./PictureAsk";
import { PictureCites } from "./PictureCites";
import { PictureList } from "./PictureList";
import { SaveError } from "./SaveError";

function Insight({ d, item }: { d: Desk; item: PictureItem }) {
  const t = useP();
  const save = useSaveEntry(d);
  const [asking, ask] = useState(false);
  const mark = (value: string) => save.mutate(pictureChange("mark", { items: [item.id], mark: value }));
  if (item.mark === "dropped")
    return (
      <li className="dn-item ds-stack dn-tight" data-testid="picture-insight">
        <s className="dn-dead">{item.text}</s>
        <div className="ds-flex">
          <small>{t("dropped", { name: item.marked_by ?? "" })}</small>
          {d.edit && (
            <button
              type="button"
              className="ds-link"
              disabled={save.busy}
              aria-label={t("restore") + ": " + item.text}
              onClick={() => mark("")}
            >
              {t("restore")}
            </button>
          )}
        </div>
        <SaveError error={save.error} />
      </li>
    );
  return (
    <li className="ds-inset ds-stack" data-testid="picture-insight">
      <span className="ds-meta">
        <AiMark /> {t("insight")}
      </span>
      <h3>{item.text}</h3>
      {item.why && <p>{item.why}</p>}
      <details>
        <summary>{t("clues", { count: item.parts.length })}</summary>
        <ul className="ds-stack">
          {item.parts.map((p, i) => (
            <li key={i}>
              {p.text}
              <PictureCites d={d} cites={p.cites} />
            </li>
          ))}
        </ul>
        {item.wrong_if && (
          <p>
            <strong>{t("wrongIf")}</strong> {item.wrong_if}
          </p>
        )}
      </details>
      {item.mark === "kept" && <span className="ds-ok">{t("kept", { name: item.marked_by ?? "" })}</span>}
      {item.mark === "done" && <span className="ds-ok">{t("used")}</span>}
      {item.mark === "asked" && <PictureAsked item={item} />}
      {d.edit && !asking && item.mark !== "done" && (
        <div className="ds-flex">
          {item.mark === "kept" ? (
            <button
              type="button"
              className="btn"
              disabled={save.busy}
              aria-label={t("use") + ": " + item.text}
              onClick={() => save.mutate(pictureChange("use", { items: [item.id] }))}
            >
              {t("use")}
            </button>
          ) : (
            <button
              type="button"
              className="btn"
              disabled={save.busy}
              aria-label={t("keep") + ": " + item.text}
              onClick={() => mark("kept")}
            >
              {t("keep")}
            </button>
          )}
          <button
            type="button"
            className="btn"
            disabled={save.busy}
            aria-label={t("drop") + ": " + item.text}
            onClick={() => mark("dropped")}
          >
            {t("drop")}
          </button>
          {item.mark !== "asked" && (
            <button
              type="button"
              className="ds-link"
              aria-label={t("ask") + ": " + item.text}
              onClick={() => ask(true)}
            >
              {t("ask")}
            </button>
          )}
        </div>
      )}
      {asking && <PictureAsk d={d} item={item} close={() => ask(false)} />}
      <SaveError error={save.error} />
    </li>
  );
}

/** Ciò che nessuno ha detto ma gli indizi fanno capire: sempre dichiarato come deduzione, e una persona dice se ha senso. */
export function PictureInsights({ d }: { d: Desk }) {
  const t = useP();
  return (
    <PictureList title={t("insights")} items={ofKind(d.view.picture.items, "insight")} first={2}>
      {(x) => <Insight key={x.id} d={d} item={x} />}
    </PictureList>
  );
}
