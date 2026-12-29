import { useState } from "react";
import type { PictureItem } from "../../api/discoveryAssistantApi";
import type { Desk } from "./model";
import { useSaveEntry } from "./notebook";
import { pictureChange, useMessage, useP } from "./picture";
import { OwnWords } from "./OwnWords";
import { PictureAsked } from "./PictureAsk";
import type { Close } from "./PictureBoard";
import { PictureCites } from "./PictureCites";
import type { Entry } from "./pictureItems";
import { questionOf, toggleQuestion } from "./pictureMessage";
import { SaveError } from "./SaveError";
import { hasReply, talkChange } from "./talk";
import { useTalkText } from "./useTalkText";

/** Chi conosce già la risposta la scrive qui, senza mandare la domanda a nessuno. */
function Know({ item, open, set }: { item: PictureItem; open: boolean; set: (open: boolean) => void }) {
  const t = useTalkText();
  if (open) return null;
  return (
    <button type="button" className="ds-link" aria-label={t("know") + ": " + item.text} onClick={() => set(true)}>
      {t("know")}
    </button>
  );
}

/** Una domanda del messaggio: si può lasciare fuori per ora, o dire che non serve. */
function Question({
  d,
  item,
  on,
  toggle,
  dropped,
  saved,
}: {
  d: Desk;
  item: PictureItem;
  on: boolean;
  toggle: (on: boolean) => void;
  dropped: () => void;
  saved: (said: string) => void;
}) {
  const t = useP();
  const tt = useTalkText();
  const save = useSaveEntry(d, dropped);
  // Una risposta a cui l'AI lavora, o che aspetta una conferma, si ritrova già aperta.
  const [asked, know] = useState<boolean>();
  const knowing = asked ?? hasReply(d.view.replies, item.id);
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
        <Know item={item} open={knowing} set={know} />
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
      {item.by && <small className="dn-under">{tt("by", { name: item.by })}</small>}
      {knowing && <OwnWords d={d} item={item} saved={saved} cancel={() => know(false)} />}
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
  const compose = useMessage(d.view.space.title);
  const text = edited ?? compose(who, chosen.map(questionOf));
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
            saved={close}
          />
        ))}
      </ul>
    </form>
  );
}

/** Le domande già mandate o messe da parte, o tutte quando chi guarda può solo leggere. */
function Listed({ d, entry, close }: { d: Desk; entry: Entry; close: Close }) {
  const t = useP();
  const save = useSaveEntry(d);
  const [asked, know] = useState<string>();
  const knowing = asked ?? entry.items.find((x) => hasReply(d.view.replies, x.id))?.id;
  const [first] = entry.items;
  return (
    <>
      {first.mark === "asked" && <PictureAsked item={{ ...first, ask: undefined }} />}
      <ul className="ds-stack dn-tight">
        {entry.items.map((x) => (
          <li key={x.id} data-testid="picture-gap">
            {questionOf(x)}
            <PictureCites d={d} cites={x.cites} />
            {d.edit && x.mark === "asked" && <Know item={x} open={knowing === x.id} set={() => know(x.id)} />}
            {knowing === x.id && <OwnWords d={d} item={x} saved={close} cancel={() => know("")} />}
          </li>
        ))}
      </ul>
      {first.mark === "dropped" && d.edit && (
        <button
          type="button"
          className="ds-link ds-fit"
          disabled={save.busy}
          onClick={() =>
            // Una domanda scritta da una persona esiste solo nel suo segno: toglierlo la farebbe sparire.
            save.mutate(
              first.by
                ? talkChange([{ do: "ask", on: first.id }])
                : pictureChange("mark", { items: [first.id], mark: "" }),
            )
          }
        >
          {t("restore")}
        </button>
      )}
      <SaveError error={save.error} />
    </>
  );
}

/** Una domanda che ha avuto risposta: si può rifare, se la risposta non basta più. */
function Answered({ d, item }: { d: Desk; item: PictureItem }) {
  const t = useTalkText();
  const save = useSaveEntry(d);
  return (
    <section className="ds-stack" data-testid="picture-answered">
      <h2>{item.text}</h2>
      <p>
        <strong>{item.said ? t("answeredBy", { who: item.said }) : t("answered")}</strong> {item.answer}
      </p>
      <small>{t("by", { name: item.marked_by ?? "" })}</small>
      <PictureCites d={d} cites={item.cites} />
      {d.edit && (
        <button
          type="button"
          className="ds-link ds-fit"
          disabled={save.busy}
          onClick={() => save.mutate(talkChange([{ do: "ask", on: item.id }]))}
        >
          {t("reopen")}
        </button>
      )}
      <SaveError error={save.error} />
    </section>
  );
}

/** Che cosa manca, raccolto per chi può saperlo. */
export function PicturePerson({ d, entry, close }: { d: Desk; entry: Entry; close: Close }) {
  const t = useP();
  const dropped = entry.items[0].mark === "dropped";
  if (entry.items[0].mark === "done") return <Answered d={d} item={entry.items[0]} />;
  return (
    <section className="ds-stack" data-testid="picture-person">
      <h2>{dropped ? t("hide") : entry.title || t("nobody")}</h2>
      {d.edit && !entry.done ? (
        <Message d={d} entry={entry} close={close} />
      ) : (
        <Listed d={d} entry={entry} close={close} />
      )}
    </section>
  );
}
