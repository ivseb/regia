import { useState } from "react";
import type { PictureItem } from "../../api/discoveryAssistantApi";
import type { Desk } from "./model";
import { useN, useSaveEntry } from "./notebook";
import { pictureChange, useMessage, useP } from "./picture";
import { questionOf } from "./pictureMessage";
import { SaveError } from "./SaveError";

/** Chiedere a una persona: la domanda si copia per mandarla, e Regia ricorda che si aspetta la risposta. */
export function PictureAsk({
  d,
  item,
  close,
  asked,
}: {
  d: Desk;
  item: PictureItem;
  close: () => void;
  asked: (said: string) => void;
}) {
  const t = useP();
  const tr = useN();
  const save = useSaveEntry(d, () => asked(t("copied")));
  const [who, setWho] = useState(item.who ?? "");
  const [edited, edit] = useState<string>();
  const compose = useMessage(d.view.space.title);
  const text = edited ?? compose(who, [questionOf(item)]);
  return (
    <form
      className="ds-stack"
      onSubmit={(ev) => {
        ev.preventDefault();
        // La copia deve partire dal clic: dopo il salvataggio il browser non la permetterebbe più.
        void navigator.clipboard?.writeText(text.trim()).catch(() => undefined);
        save.mutate(pictureChange("ask", { items: [item.id], who: who.trim(), text: text.trim() }));
      }}
    >
      <label>
        {t("askWho")}
        <input
          className="field"
          required
          autoFocus={!who}
          maxLength={240}
          value={who}
          onChange={(ev) => setWho(ev.target.value)}
        />
      </label>
      <label>
        {t("message")}
        <textarea
          className="field"
          required
          rows={6}
          maxLength={2000}
          value={text}
          onChange={(ev) => edit(ev.target.value)}
        />
      </label>
      <SaveError error={save.error} />
      <div className="ds-flex">
        <button className="btn btn-primary" disabled={save.busy || !who.trim() || !text.trim()}>
          {t("askGo")}
        </button>
        <button type="button" className="btn" onClick={close}>
          {tr("cancel")}
        </button>
      </div>
    </form>
  );
}

/** Che cosa si è chiesto e a chi, mentre si aspetta la risposta. */
export function PictureAsked({ item }: { item: PictureItem }) {
  const t = useP();
  return (
    <div>
      <span className="ds-hold" role="status">
        {t("asked", { who: item.who ?? "" })}
      </span>
      {item.ask && item.ask !== item.text && <p className="dn-sent">{item.ask}</p>}
      <small>{t("askedNext")}</small>
    </div>
  );
}
