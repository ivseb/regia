import { useState } from "react";
import type { PictureItem } from "../../api/discoveryAssistantApi";
import { AiMark } from "../../components/AiMark";
import type { Desk } from "./model";
import { useSaveEntry } from "./notebook";
import { pictureChange, useP } from "./picture";
import { PictureAsk, PictureAsked } from "./PictureAsk";
import type { Close } from "./PictureBoard";
import { PictureCites } from "./PictureCites";
import { SaveError } from "./SaveError";

/** La risposta di una persona a una deduzione, o ciò che si può farne dopo averla data. */
function Answer({ d, item, close }: { d: Desk; item: PictureItem; close: Close }) {
  const t = useP();
  const answer = useSaveEntry(d, () => close());
  const again = useSaveEntry(d);
  const [asking, ask] = useState(false);
  if (asking) return <PictureAsk d={d} item={item} close={() => ask(false)} asked={close} />;
  const mark = (value: string) => pictureChange("mark", { items: [item.id], mark: value });
  if (item.mark === "kept" || item.mark === "dropped")
    return (
      <>
        <div className="ds-flex">
          {item.mark === "kept" && (
            <button
              type="button"
              className="btn"
              disabled={again.busy}
              onClick={() => again.mutate(pictureChange("use", { items: [item.id] }))}
            >
              {t("use")}
            </button>
          )}
          <button type="button" className="ds-link" disabled={again.busy} onClick={() => again.mutate(mark(""))}>
            {t("restore")}
          </button>
        </div>
        <SaveError error={again.error} />
      </>
    );
  return (
    <>
      <div className="ds-flex">
        <button
          type="button"
          className="btn btn-primary"
          disabled={answer.busy}
          onClick={() => answer.mutate(mark("kept"))}
        >
          {t("keep")}
        </button>
        <button type="button" className="btn" disabled={answer.busy} onClick={() => answer.mutate(mark("dropped"))}>
          {t("drop")}
        </button>
        {item.mark !== "asked" && (
          <button type="button" className="ds-link" onClick={() => ask(true)}>
            {t("askInstead")}
          </button>
        )}
      </div>
      <SaveError error={answer.error} />
    </>
  );
}

/** Ciò che nessuno ha detto ma gli indizi fanno capire: sempre dichiarato come deduzione, e una persona dice se è giusto. */
export function PictureConfirm({ d, item, close }: { d: Desk; item: PictureItem; close: Close }) {
  const t = useP();
  const by = { name: item.marked_by ?? "" };
  return (
    <section className="ds-stack" data-testid="picture-insight">
      <span className="ds-meta">
        <AiMark /> {t("insight")}
      </span>
      <h2>{item.text}</h2>
      {item.why && <p>{item.why}</p>}
      {item.mark === "kept" && <span className="ds-ok">{t("kept", by)}</span>}
      {item.mark === "dropped" && <span className="ds-warn">{t("dropped", by)}</span>}
      {item.mark === "done" && <span className="ds-ok">{t("used")}</span>}
      {item.mark === "asked" && <PictureAsked item={item} />}
      {d.edit && item.mark !== "done" && <Answer d={d} item={item} close={close} />}
      <h3>{t("clues", { count: item.parts.length })}</h3>
      <ul className="ds-stack dn-tight">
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
    </section>
  );
}
