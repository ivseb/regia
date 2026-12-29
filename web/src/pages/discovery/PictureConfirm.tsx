import { useState } from "react";
import { useMe } from "../../shell";
import type { PictureItem } from "../../api/discoveryAssistantApi";
import { AiMark } from "../../components/AiMark";
import type { Desk } from "./model";
import { useSaveEntry } from "./notebook";
import { pictureChange, useP } from "./picture";
import { buttonName } from "./pictureMessage";
import { OwnWords } from "./OwnWords";
import { PictureAsk, PictureAsked } from "./PictureAsk";
import type { Close } from "./PictureBoard";
import { PictureCites } from "./PictureCites";
import { SaveError } from "./SaveError";

/** La risposta di una persona a una deduzione, o ciò che si può farne dopo averla data. */
function Answer({ d, item, close }: { d: Desk; item: PictureItem; close: Close }) {
  const t = useP();
  const answer = useSaveEntry(d, () => close());
  const again = useSaveEntry(d);
  const [asking, ask] = useState(false);
  const me = useMe().data?.display_name;
  if (asking) return <PictureAsk d={d} item={item} close={() => ask(false)} asked={close} />;
  const mark = (value: string) => pictureChange("mark", { items: [item.id], mark: value });
  if (item.mark === "kept" || item.mark === "dropped")
    return (
      <>
        <div className="ds-flex">
          {item.mark === "kept" && (
            <button
              type="button"
              className="btn"
              disabled={again.busy}
              onClick={() => again.mutate(pictureChange("use", { items: [item.id] }))}
            >
              {t("use")}
            </button>
          )}
          <button type="button" className="ds-link" disabled={again.busy} onClick={() => again.mutate(mark(""))}>
            {t("restore")}
          </button>
        </div>
        <SaveError error={again.error} />
      </>
    );
  // Se la risposta la sa qualcun altro, la mossa giusta è chiederla: confermare a caso porterebbe un errore nel documento.
  const who = item.mark !== "asked" && item.who !== me ? (item.who ?? "").trim() : "";
  const name = buttonName(who);
  return (
    <>
      {item.mark !== "asked" && item.ask && (
        <p>
          <strong>{t("toKnow")}</strong> {item.ask}
        </p>
      )}
      <div className="ds-flex">
        {who && (
          <button type="button" className="btn btn-primary" onClick={() => ask(true)}>
            {name ? t("askTo", { who: name }) : t("askSomeone")}
          </button>
        )}
        <button
          type="button"
          className={who ? "btn" : "btn btn-primary"}
          disabled={answer.busy}
          onClick={() => answer.mutate(mark("kept"))}
        >
          {t("keep")}
        </button>
        <button type="button" className="btn" disabled={answer.busy} onClick={() => answer.mutate(mark("dropped"))}>
          {t("drop")}
        </button>
        {item.mark !== "asked" && !who && (
          <button type="button" className="ds-link" onClick={() => ask(true)}>
            {t("askInstead")}
          </button>
        )}
      </div>
      <SaveError error={answer.error} />
    </>
  );
}

/** Una deduzione confermata che i testi nuovi cambiano: la frase resta quella finché una persona non sceglie l'altra. */
function Newer({ d, item, close }: { d: Desk; item: PictureItem; close: Close }) {
  const t = useP();
  const answer = useSaveEntry(d, () => close());
  if (!item.newer) return null;
  const { text, why } = item.newer;
  const keep = (over: { text?: string }) =>
    answer.mutate(pictureChange("mark", { items: [item.id], mark: "kept", ...over }));
  return (
    <div className="ds-inset ds-stack" data-testid="picture-newer">
      <span className="ds-meta">
        <AiMark /> {t("newer")}
      </span>
      <strong>{text}</strong>
      {why && <p>{why}</p>}
      {d.edit && (
        <>
          <p>{t("newerAsk")}</p>
          <div className="ds-flex">
            <button type="button" className="btn btn-primary" disabled={answer.busy} onClick={() => keep({ text })}>
              {t("newerUse")}
            </button>
            <button type="button" className="btn" disabled={answer.busy} onClick={() => keep({})}>
              {t("newerKeep")}
            </button>
          </div>
        </>
      )}
      <SaveError error={answer.error} />
    </div>
  );
}

/** Ciò che nessuno ha detto ma gli indizi fanno capire: sempre dichiarato come deduzione, e una persona dice se è giusto. */
export function PictureConfirm({ d, item, close }: { d: Desk; item: PictureItem; close: Close }) {
  const t = useP();
  const by = { name: item.marked_by ?? "" };
  return (
    <section className="ds-stack" data-testid="picture-insight">
      <span className="ds-meta">
        <AiMark /> {t("insight")}
      </span>
      <h2>{item.text}</h2>
      {item.why && <p>{item.why}</p>}
      {item.mark === "kept" && <span className="ds-ok">{t("kept", by)}</span>}
      {item.mark === "dropped" && <span className="ds-warn">{t("dropped", by)}</span>}
      {item.mark === "done" && <span className="ds-ok">{t("used")}</span>}
      {item.mark === "asked" && <PictureAsked item={item} />}
      <Newer d={d} item={item} close={close} />
      {d.edit && item.mark !== "done" && !item.newer && <Answer d={d} item={item} close={close} />}
      {d.edit && (!item.mark || item.mark === "asked") && <OwnWords d={d} item={item} saved={close} />}
      <h3>{t("clues", { count: item.parts.length })}</h3>
      <ul className="ds-stack dn-tight">
        {item.parts.map((p, i) => (
          <li key={i}>
            {p.text}
            <PictureCites d={d} cites={p.cites} />
          </li>
        ))}
      </ul>
      {item.wrong_if && (
        <p>
          <strong>{t("wrongIf")}</strong> {item.wrong_if}
        </p>
      )}
    </section>
  );
}
