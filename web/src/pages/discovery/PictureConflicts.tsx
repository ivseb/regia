import { useState } from "react";
import type { PictureItem } from "../../api/discoveryAssistantApi";
import type { Desk } from "./model";
import { useN, useSaveEntry } from "./notebook";
import { pictureChange, useP } from "./picture";
import { ofKind } from "./pictureItems";
import { PictureAsk, PictureAsked } from "./PictureAsk";
import { PictureCites } from "./PictureCites";
import { PictureList } from "./PictureList";
import { SaveError } from "./SaveError";

function Decide({ d, item, close }: { d: Desk; item: PictureItem; close: () => void }) {
  const t = useP();
  const tr = useN();
  const save = useSaveEntry(d);
  const [side, setSide] = useState<number>();
  const [text, setText] = useState("");
  const other = item.parts.length;
  return (
    <form
      className="ds-inset ds-stack"
      onSubmit={(ev) => {
        ev.preventDefault();
        const choice = side === other ? { text: text.trim() } : { side };
        save.mutate(pictureChange("decide", { items: [item.id], ...choice }), { onSuccess: close });
      }}
    >
      <fieldset>
        <legend>
          <strong>{t("decideWhich")}</strong>
        </legend>
        {[...item.parts.map((p) => p.text), t("other")].map((label, i) => (
          <label className="ds-check" key={i}>
            <input type="radio" name={"side-" + item.id} checked={side === i} onChange={() => setSide(i)} />
            {label}
          </label>
        ))}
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
          {tr("save")}
        </button>
        <button type="button" className="btn" onClick={close}>
          {tr("cancel")}
        </button>
      </div>
    </form>
  );
}

function Conflict({ d, item }: { d: Desk; item: PictureItem }) {
  const t = useP();
  const [doing, act] = useState<"decide" | "ask">();
  const close = () => act(undefined);
  return (
    <li className="dn-item ds-stack" data-testid="picture-conflict">
      <h3>{item.text}</h3>
      <div className="dn-choices">
        {item.parts.map((p, i) => (
          <div className="ds-stack dn-tight" key={i}>
            {p.who && <strong>{p.who}</strong>}
            <span>{p.text}</span>
            <PictureCites d={d} cites={p.cites} />
          </div>
        ))}
      </div>
      {item.mark === "asked" && <PictureAsked item={item} />}
      {item.mark === "done" ? (
        <div className="ds-flex">
          <span className="ds-ok">{t("decided")}</span>
          <button type="button" className="ds-link" onClick={() => d.go("document")}>
            {t("openDocument")}
          </button>
        </div>
      ) : (
        d.edit &&
        !doing && (
          <div className="ds-flex">
            <button
              type="button"
              className="btn"
              aria-label={t("decide") + ": " + item.text}
              onClick={() => act("decide")}
            >
              {t("decide")}
            </button>
            {item.mark !== "asked" && (
              <button
                type="button"
                className="ds-link"
                aria-label={t("ask") + ": " + item.text}
                onClick={() => act("ask")}
              >
                {t("ask")}
              </button>
            )}
          </div>
        )
      )}
      {doing === "decide" && <Decide d={d} item={item} close={close} />}
      {doing === "ask" && <PictureAsk d={d} item={item} close={close} />}
    </li>
  );
}

/** Le cose su cui il materiale dice cose diverse, dalla più importante. */
export function PictureConflicts({ d }: { d: Desk }) {
  const t = useP();
  const items = ofKind(d.view.picture.items, "conflict").filter((x) => x.mark !== "dropped");
  return (
    <PictureList title={t("conflicts")} items={items} first={3}>
      {(x) => <Conflict key={x.id} d={d} item={x} />}
    </PictureList>
  );
}
