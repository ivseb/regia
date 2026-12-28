import { useState } from "react";
import type { PictureItem } from "../../api/discoveryAssistantApi";
import type { Desk } from "./model";
import { useN, useSaveEntry } from "./notebook";
import { pictureChange, useP } from "./picture";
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
  const [text, setText] = useState(item.ask || item.text);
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
        {t("askText")}
        <textarea
          className="field"
          required
          rows={3}
          maxLength={2000}
          value={text}
          onChange={(ev) => setText(ev.target.value)}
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
      {item.ask && item.ask !== item.text && <small>«{item.ask}»</small>}
      <small>{t("askedNext")}</small>
    </div>
  );
}
