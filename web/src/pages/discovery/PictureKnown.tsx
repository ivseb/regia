import { useState } from "react";
import type { PictureItem } from "../../api/discoveryAssistantApi";
import type { Desk } from "./model";
import { useN, useSaveEntry } from "./notebook";
import { pictureChange, useP } from "./picture";
import { byArea, ofKind } from "./pictureItems";
import { PictureCites } from "./PictureCites";
import { SaveError } from "./SaveError";

function Fact({ d, item }: { d: Desk; item: PictureItem }) {
  const t = useP();
  const tr = useN();
  const save = useSaveEntry(d);
  const [text, setText] = useState<string>();
  if (text !== undefined)
    return (
      <li className="dn-item">
        <form
          className="ds-stack"
          onSubmit={(ev) => {
            ev.preventDefault();
            save.mutate(pictureChange("mark", { items: [item.id], mark: "fixed", text: text.trim() }), {
              onSuccess: () => setText(undefined),
            });
          }}
        >
          <label>
            {t("fixText")}
            <textarea
              className="field"
              autoFocus
              rows={3}
              maxLength={600}
              value={text}
              onChange={(ev) => setText(ev.target.value)}
            />
          </label>
          <SaveError error={save.error} />
          <div className="ds-flex">
            <button className="btn btn-primary" disabled={save.busy || !text.trim()}>
              {tr("save")}
            </button>
            <button type="button" className="btn" onClick={() => setText(undefined)}>
              {tr("cancel")}
            </button>
          </div>
        </form>
      </li>
    );
  return (
    <li className="dn-item ds-stack dn-tight" data-testid="picture-fact">
      <div className="dn-do dn-plain">
        <span>{item.text}</span>
        {item.mark === "done" ? (
          <small className="dn-side">{t("used")}</small>
        ) : (
          d.edit && (
            <button
              type="button"
              className="ds-link"
              aria-label={t("fix") + ": " + item.text}
              onClick={() => setText(item.text)}
            >
              {t("fix")}
            </button>
          )
        )}
      </div>
      {item.mark === "fixed" && (
        <div className="ds-flex">
          <small>{t("fixed", { name: item.marked_by ?? "" })}</small>
          {d.edit && (
            <button
              type="button"
              className="ds-link"
              disabled={save.busy}
              onClick={() => save.mutate(pictureChange("mark", { items: [item.id], mark: "" }))}
            >
              {t("unfix")}
            </button>
          )}
        </div>
      )}
      <PictureCites d={d} cites={item.cites} />
      <SaveError error={save.error} />
    </li>
  );
}

function Area({ d, area, items }: { d: Desk; area: string; items: PictureItem[] }) {
  const t = useP();
  const save = useSaveEntry(d);
  const left = items.filter((x) => x.mark !== "done").map((x) => x.id);
  const name = area || t("otherArea");
  return (
    <details className="dn-item">
      <summary>
        {name} <small>{t("facts", { count: items.length })}</small>
      </summary>
      <ul className="dn-found">
        {items.map((x) => (
          <Fact key={x.id} d={d} item={x} />
        ))}
      </ul>
      {d.edit && !!left.length && (
        <button
          type="button"
          className="btn"
          disabled={save.busy}
          aria-label={t("use") + ": " + name}
          onClick={() => save.mutate(pictureChange("use", { items: left }))}
        >
          {t("use")}
        </button>
      )}
      <SaveError error={save.error} />
    </details>
  );
}

/** Ciò che il materiale dice, raccolto per argomento: si corregge qui e si porta nel documento un argomento alla volta. */
export function PictureKnown({ d }: { d: Desk }) {
  const t = useP();
  const areas = byArea(ofKind(d.view.picture.items, "known").filter((x) => x.mark !== "dropped"));
  if (!areas.length) return null;
  return (
    <section className="ds-stack">
      <h2>{t("known")}</h2>
      <div>
        {areas.map((x) => (
          <Area key={x.area} d={d} {...x} />
        ))}
      </div>
    </section>
  );
}
