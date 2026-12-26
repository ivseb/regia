import { useState } from "react";
import type { PictureItem } from "../../api/discoveryAssistantApi";
import type { Desk } from "./model";
import { useSaveEntry } from "./notebook";
import { pictureChange, useP } from "./picture";
import { ofKind } from "./pictureItems";
import { PictureAsk, PictureAsked } from "./PictureAsk";
import { PictureCites } from "./PictureCites";
import { PictureList } from "./PictureList";
import { SaveError } from "./SaveError";

function Gap({ d, item }: { d: Desk; item: PictureItem }) {
  const t = useP();
  const save = useSaveEntry(d);
  const [asking, ask] = useState(false);
  return (
    <li className="dn-item ds-stack dn-tight" data-testid="picture-gap">
      <strong>{item.text}</strong>
      {item.mark === "asked" ? (
        <PictureAsked item={item} />
      ) : (
        item.who && <small>{t("gapWho", { who: item.who })}</small>
      )}
      <PictureCites d={d} cites={item.cites} />
      {d.edit && !asking && item.mark !== "asked" && (
        <div className="ds-flex">
          <button type="button" className="btn" aria-label={t("ask") + ": " + item.text} onClick={() => ask(true)}>
            {t("ask")}
          </button>
          <button
            type="button"
            className="ds-link"
            disabled={save.busy}
            aria-label={t("hide") + ": " + item.text}
            onClick={() => save.mutate(pictureChange("mark", { items: [item.id], mark: "dropped" }))}
          >
            {t("hide")}
          </button>
        </div>
      )}
      {asking && <PictureAsk d={d} item={item} close={() => ask(false)} />}
      <SaveError error={save.error} />
    </li>
  );
}

/** Le domande senza risposta, con chi potrebbe saperla. */
export function PictureGaps({ d }: { d: Desk }) {
  const t = useP();
  const items = ofKind(d.view.picture.items, "gap").filter((x) => x.mark !== "dropped");
  return (
    <PictureList title={t("gaps")} items={items} first={3}>
      {(x) => <Gap key={x.id} d={d} item={x} />}
    </PictureList>
  );
}
