import { useState } from "react";
import type { PictureItem } from "../../api/discoveryAssistantApi";
import type { Desk } from "./model";
import { useSaveEntry } from "./notebook";
import { pictureChange, useP } from "./picture";
import { PictureAsked } from "./PictureAsk";
import type { Close } from "./PictureBoard";
import { PictureCites } from "./PictureCites";
import type { Entry } from "./pictureItems";
import { composeMessage, firstName, questionOf, toggleQuestion } from "./pictureMessage";
import { SaveError } from "./SaveError";

/** Una domanda del messaggio: si può lasciare fuori per ora, o dire che non serve. */
function Question({
  d,
  item,
  on,
  toggle,
  dropped,
}: {
  d: Desk;
  item: PictureItem;
  on: boolean;
  toggle: (on: boolean) => void;
  dropped: () => void;
}) {
  const t = useP();
  const save = useSaveEntry(d, dropped);
  return (
    <li className="ds-stack dn-tight" data-testid="picture-gap">
      <label className="ds-check">
        <input type="checkbox" checked={on} onChange={(ev) => toggle(ev.target.checked)} />
        <span>
          {item.new && <b>{t("new")} · </b>}
          {questionOf(item)}
        </span>
      </label>
      <div className="ds-flex dn-under">
        <PictureCites d={d} cites={item.cites} />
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
      <SaveError error={save.error} />
    </li>
  );
}

/** Tutte le domande per una persona in un messaggio solo, pronto da ritoccare e copiare. */
function Message({ d, entry, close }: { d: Desk; entry: Entry; close: Close }) {
  const t = useP();
  const save = useSaveEntry(d, () => close(t("copied")));
  const [who, setWho] = useState(entry.title);
  const [edited, edit] = useState<string>();
  // Domande senza un nome non sono per forza per la stessa persona: si parte dalla prima.
  const [off, setOff] = useState(() => (entry.title ? [] : entry.items.slice(1).map((x) => x.id)));
  const chosen = entry.items.filter((x) => !off.includes(x.id));
  const name = firstName(who);
  const text =
    edited ??
    composeMessage(
      name ? t("hello", { name }) : t("helloAll"),
      t("intro", { title: d.view.space.title }),
      chosen.map(questionOf),
      t("thanks"),
    );
  const toggle = (x: PictureItem, on: boolean) => {
    setOff((old) => (on ? old.filter((id) => id !== x.id) : [...old, x.id]));
    if (edited !== undefined) edit(toggleQuestion(edited, questionOf(x), on));
  };
  return (
    <form
      className="ds-stack"
      onSubmit={(ev) => {
        ev.preventDefault();
        // La copia deve partire dal clic: dopo il salvataggio il browser non la permetterebbe più.
        void navigator.clipboard?.writeText(text.trim()).catch(() => undefined);
        save.mutate(pictureChange("ask", { items: chosen.map((x) => x.id), who: who.trim(), text: text.trim() }));
      }}
    >
      <label>
        {t("askWho")}
        <input className="field" required maxLength={240} value={who} onChange={(ev) => setWho(ev.target.value)} />
      </label>
      <label>
        {t("message")}
        <textarea
          className="field"
          required
          rows={Math.min(12, chosen.length + 5)}
          maxLength={4000}
          value={text}
          onChange={(ev) => edit(ev.target.value)}
        />
      </label>
      <SaveError error={save.error} />
      <button className="btn btn-primary ds-fit" disabled={save.busy || !who.trim() || !text.trim() || !chosen.length}>
        {t("askGo")}
      </button>
      <h3>{t("inMessage")}</h3>
      <ul className="dn-found ds-stack">
        {entry.items.map((x) => (
          <Question
            key={x.id}
            d={d}
            item={x}
            on={!off.includes(x.id)}
            toggle={(on) => toggle(x, on)}
            dropped={() => (entry.items.length > 1 ? toggle(x, false) : close())}
          />
        ))}
      </ul>
    </form>
  );
}

/** Le domande già mandate o messe da parte, o tutte quando chi guarda può solo leggere. */
function Listed({ d, entry }: { d: Desk; entry: Entry }) {
  const t = useP();
  const save = useSaveEntry(d);
  const [first] = entry.items;
  return (
    <>
      {first.mark === "asked" && <PictureAsked item={{ ...first, ask: undefined }} />}
      <ul className="ds-stack dn-tight">
        {entry.items.map((x) => (
          <li key={x.id} data-testid="picture-gap">
            {questionOf(x)}
            <PictureCites d={d} cites={x.cites} />
          </li>
        ))}
      </ul>
      {first.mark === "dropped" && d.edit && (
        <button
          type="button"
          className="ds-link ds-fit"
          disabled={save.busy}
          onClick={() => save.mutate(pictureChange("mark", { items: [first.id], mark: "" }))}
        >
          {t("restore")}
        </button>
      )}
      <SaveError error={save.error} />
    </>
  );
}

/** Che cosa manca, raccolto per chi può saperlo. */
export function PicturePerson({ d, entry, close }: { d: Desk; entry: Entry; close: Close }) {
  const t = useP();
  const dropped = entry.items[0].mark === "dropped";
  return (
    <section className="ds-stack" data-testid="picture-person">
      <h2>{dropped ? t("hide") : entry.title || t("nobody")}</h2>
      {d.edit && !entry.done ? <Message d={d} entry={entry} close={close} /> : <Listed d={d} entry={entry} />}
    </section>
  );
}
