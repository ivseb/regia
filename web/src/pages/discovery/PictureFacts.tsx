import { useState } from "react";
import type { PictureItem } from "../../api/discoveryAssistantApi";
import type { Desk } from "./model";
import { useN, useSaveEntry } from "./notebook";
import { pictureChange, useP } from "./picture";
import type { Entry } from "./pictureItems";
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
        <span>
          {item.new && !item.mark && <b>{t("new")} · </b>}
          {item.text}
        </span>
        {item.mark === "done" ? (
          <small className="dn-side">{t("used")}</small>
        ) : (
          d.edit &&
          item.kind === "known" && (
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
      {item.kind === "insight" && <small>{t("deduced")}</small>}
      <PictureCites d={d} cites={[...item.cites, ...item.parts.flatMap((p) => p.cites)]} />
      <SaveError error={save.error} />
    </li>
  );
}

/** Ciò che si sa su un argomento: si corregge qui e si porta nel documento tutto insieme. */
export function PictureFacts({ d, entry }: { d: Desk; entry: Entry }) {
  const t = useP();
  const save = useSaveEntry(d);
  const left = entry.items.filter((x) => x.mark !== "done").map((x) => x.id);
  const name = entry.title || t("otherArea");
  return (
    <section className="ds-stack">
      <h2>{name}</h2>
      <ul className="dn-found">
        {entry.items.map((x) => (
          <Fact key={x.id} d={d} item={x} />
        ))}
      </ul>
      {d.edit && !!left.length && (
        <button
          type="button"
          className="btn ds-fit"
          disabled={save.busy}
          aria-label={t("use") + ": " + name}
          onClick={() => save.mutate(pictureChange("use", { items: left }))}
        >
          {t("use")}
        </button>
      )}
      <SaveError error={save.error} />
    </section>
  );
}
