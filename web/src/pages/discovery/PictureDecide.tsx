import { useState } from "react";
import type { PictureItem } from "../../api/discoveryAssistantApi";
import type { Desk } from "./model";
import { useSaveEntry } from "./notebook";
import { pictureChange, useP } from "./picture";
import { PictureAsk, PictureAsked } from "./PictureAsk";
import type { Close } from "./PictureBoard";
import { PictureCites } from "./PictureCites";
import { SaveError } from "./SaveError";

function Sides({ d, item, side, pick }: { d: Desk; item: PictureItem; side?: number; pick?: (i: number) => void }) {
  return item.parts.map((p, i) => {
    const said = (
      <span>
        {p.who && <strong>{p.who}</strong>}
        {p.text}
      </span>
    );
    return (
      <div className="dn-side-of" key={i}>
        {pick ? (
          <label className="ds-check">
            <input type="radio" name={"side-" + item.id} checked={side === i} onChange={() => pick(i)} />
            {said}
          </label>
        ) : (
          said
        )}
        <PictureCites d={d} cites={p.cites} />
      </div>
    );
  });
}

function Choose({ d, item, close }: { d: Desk; item: PictureItem; close: Close }) {
  const t = useP();
  const save = useSaveEntry(d, () => close(t("decided")));
  const [side, setSide] = useState<number>();
  const [text, setText] = useState("");
  const [asking, ask] = useState(false);
  if (asking) return <PictureAsk d={d} item={item} close={() => ask(false)} asked={close} />;
  const other = item.parts.length;
  return (
    <form
      className="ds-stack"
      onSubmit={(ev) => {
        ev.preventDefault();
        const choice = side === other ? { text: text.trim() } : { side };
        save.mutate(pictureChange("decide", { items: [item.id], ...choice }));
      }}
    >
      <fieldset className="ds-stack">
        <legend>
          <strong>{t("decideWhich")}</strong>
        </legend>
        <Sides d={d} item={item} side={side} pick={setSide} />
        <label className="ds-check">
          <input type="radio" name={"side-" + item.id} checked={side === other} onChange={() => setSide(other)} />
          {t("other")}
        </label>
      </fieldset>
      {side === other && (
        <label>
          {t("otherText")}
          <textarea
            className="field"
            autoFocus
            rows={2}
            maxLength={600}
            value={text}
            onChange={(ev) => setText(ev.target.value)}
          />
        </label>
      )}
      <SaveError error={save.error} />
      <div className="ds-flex">
        <button
          className="btn btn-primary"
          disabled={save.busy || side === undefined || (side === other && !text.trim())}
        >
          {t("decide")}
        </button>
        {item.mark !== "asked" && (
          <button type="button" className="btn" onClick={() => ask(true)}>
            {t("askInstead")}
          </button>
        )}
      </div>
    </form>
  );
}

/** Una cosa su cui il materiale dice cose diverse: chi dice che cosa, e che cosa si è deciso. */
export function PictureDecide({ d, item, close }: { d: Desk; item: PictureItem; close: Close }) {
  const t = useP();
  return (
    <section className="ds-stack" data-testid="picture-conflict">
      <h2>{item.text}</h2>
      {item.mark === "asked" && <PictureAsked item={item} />}
      {d.edit && item.mark !== "done" ? (
        <Choose d={d} item={item} close={close} />
      ) : (
        <div className="ds-stack">
          <Sides d={d} item={item} />
        </div>
      )}
      {item.mark === "done" && (
        <div className="ds-flex">
          <span className="ds-ok">{t("decided")}</span>
          <button type="button" className="ds-link" onClick={() => d.go("document")}>
            {t("openDocument")}
          </button>
        </div>
      )}
    </section>
  );
}
