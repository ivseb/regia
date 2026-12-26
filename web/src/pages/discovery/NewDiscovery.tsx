import { useState } from "react";
import type { Change } from "./model";
import { useD } from "./model";

/** Prima il problema, con parole proprie; il titolo serve solo a ritrovarla nell'elenco. */
export function NewDiscovery({
  busy,
  save,
  close,
}: {
  busy: boolean;
  save: (ch: Change) => void;
  /** Assente quando è la prima: non c'è un elenco a cui tornare. */
  close?: () => void;
}) {
  const t = useD();
  const [title, setTitle] = useState("");
  const [text, setText] = useState("");
  return (
    <form
      className="ds-card ds-stack"
      onSubmit={(ev) => {
        ev.preventDefault();
        save({ action: "create", title: title.trim(), text: text.trim() });
      }}
    >
      <h2>{t("new")}</h2>
      <label>
        {t("goal")}
        <textarea
          className="field"
          rows={3}
          maxLength={2400}
          required
          placeholder={t("goalPlaceholder")}
          value={text}
          onChange={(ev) => setText(ev.target.value)}
        />
      </label>
      <label>
        {t("title")}
        <input
          className="field"
          maxLength={160}
          required
          placeholder={t("titlePlaceholder")}
          value={title}
          onChange={(ev) => setTitle(ev.target.value)}
        />
      </label>
      <small>{t("onlyYou")}</small>
      <div className="ds-flex">
        <button className="btn btn-primary" disabled={busy || !title.trim() || !text.trim()}>
          {t("create")}
        </button>
        {close && (
          <button type="button" className="btn" onClick={close}>
            {t("cancel")}
          </button>
        )}
      </div>
    </form>
  );
}
