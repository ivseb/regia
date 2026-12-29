import { useState } from "react";
import type { TalkChange } from "../../api/discoveryAssistantApi";
import type { Desk } from "./model";
import { useSaveEntry } from "./notebook";
import { SaveError } from "./SaveError";
import { changeLabel, dropDraft, talkChange, type Origin } from "./talk";
import { useTalkText } from "./useTalkText";

/** Una modifica proposta: si può lasciare fuori o ritoccare prima di salvarla. */
function Row({
  d,
  change,
  on,
  toggle,
  write,
}: {
  d: Desk;
  change: TalkChange;
  on: boolean;
  toggle: (on: boolean) => void;
  write: (text: string) => void;
}) {
  const t = useTalkText();
  const [text, edit] = useState<string>();
  const label = t(...changeLabel(change, d.view.picture.items));
  return (
    <li className="dn-item ds-stack dn-tight" data-testid="talk-change">
      <label className="ds-check">
        <input type="checkbox" checked={on} onChange={(ev) => toggle(ev.target.checked)} />
        <span>
          <b>{label}</b>
          {change.title && <span className="dn-about">{change.title}</span>}
          {text === undefined && change.text && <span className="dn-new">{change.text}</span>}
        </span>
      </label>
      <div className="dn-under ds-stack dn-tight">
        {change.was && <small>{t("was", { text: change.was })}</small>}
        {text !== undefined ? (
          <>
            <label>
              {t("touchText")}
              <textarea
                className="field"
                autoFocus
                rows={3}
                maxLength={600}
                value={text}
                onChange={(ev) => edit(ev.target.value)}
              />
            </label>
            <button
              type="button"
              className="btn ds-fit"
              disabled={!text.trim()}
              onClick={() => {
                write(text.trim());
                edit(undefined);
              }}
            >
              {t("done")}
            </button>
          </>
        ) : (
          change.text && (
            <button
              type="button"
              className="ds-link ds-fit"
              aria-label={t("touch") + ": " + change.text}
              onClick={() => edit(change.text)}
            >
              {t("touch")}
            </button>
          )
        )}
      </div>
    </li>
  );
}

/** Che cosa cambierebbe nella Discovery: niente vale finché la persona non conferma. */
export function TalkDraft({
  d,
  draft,
  from,
  saved,
  dropped,
  again,
}: {
  d: Desk;
  draft: TalkChange[];
  from: Origin;
  saved: (changes: TalkChange[]) => void;
  dropped: () => void;
  again: () => void;
}) {
  const t = useTalkText();
  const [rows, set] = useState(draft);
  const [off, leave] = useState<number[]>([]);
  const chosen = rows.filter((_, i) => !off.includes(i));
  const save = useSaveEntry(d, () => saved(chosen));
  const drop = useSaveEntry(d, dropped);
  return (
    <div className="ds-focus ds-stack" role="group" aria-label={t("check")} data-testid="talk-draft">
      <strong>{t("check")}</strong>
      <ul className="dn-found">
        {rows.map((x, i) => (
          <Row
            key={i}
            d={d}
            change={x}
            on={!off.includes(i)}
            toggle={(on) => leave((old) => (on ? old.filter((n) => n !== i) : [...old, i]))}
            write={(text) => set((old) => old.map((y, n) => (n === i ? { ...y, text } : y)))}
          />
        ))}
      </ul>
      <SaveError error={save.error ?? drop.error} />
      <div className="ds-flex">
        <button
          type="button"
          className="btn btn-primary"
          disabled={save.busy || !chosen.length}
          onClick={() => save.mutate(talkChange(chosen, from))}
        >
          {t("confirm", { count: Math.max(1, chosen.length) })}
        </button>
        <button type="button" className="btn" onClick={again}>
          {t("again")}
        </button>
        <button type="button" className="ds-link" disabled={save.busy} onClick={() => drop.mutate(dropDraft(from))}>
          {t("drop")}
        </button>
      </div>
    </div>
  );
}
