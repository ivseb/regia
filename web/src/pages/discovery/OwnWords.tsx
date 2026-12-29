import { useEffect, useRef, useState } from "react";
import type { Asked, PictureItem, TalkChange } from "../../api/discoveryAssistantApi";
import { AiMark } from "../../components/AiMark";
import { ErrorNote, useSingleSubmission } from "../../components/ui";
import { AskAi } from "./AskAi";
import { useA } from "./assistant";
import { DiscoveryText } from "./DiscoveryText";
import { send, type Desk } from "./model";
import { useN, useSaveEntry } from "./notebook";
import { SaveError } from "./SaveError";
import { plainAnswerTo, talkChange } from "./talk";
import { useTalkText } from "./useTalkText";
import { TalkDraft } from "./TalkDraft";

/**
 * Rispondere a una voce con parole proprie. L'AI ne ricava le modifiche e la persona conferma; senza AI, o se non
 * risponde, quello che è scritto si salva così com'è.
 */
export function OwnWords({
  d,
  item,
  saved,
  cancel,
}: {
  d: Desk;
  item: PictureItem;
  saved: (said: string) => void;
  cancel?: () => void;
}) {
  const t = useTalkText();
  const a = useA();
  const tr = useN();
  const [text, write] = useState("");
  const [asked, keep] = useState<Asked>();
  const [writing, again] = useState(true);
  const [left, leave] = useState(false);
  const box = useRef<HTMLTextAreaElement>(null);
  const abort = useRef<AbortController | null>(null);
  useEffect(() => () => abort.current?.abort(), []);
  const plain = useSaveEntry(d, () => saved(t("saved")));
  const read = useSingleSubmission({
    mutationFn: () => {
      abort.current = new AbortController();
      const more = asked && { chat: asked.chat.id };
      const ask = { action: "ask", text: text.trim(), items: [item.id], reply: true, consent: true, ...more };
      return send<Asked>(d, ask, true, abort.current.signal);
    },
    onSuccess: (r: Asked) => {
      keep(r);
      leave(false);
      write("");
      again(!r.exchange.answer.draft?.length);
    },
  });
  const answer = asked?.exchange.answer;
  const draft = left ? [] : (answer?.draft ?? []);
  const reset = () => {
    keep(undefined);
    again(true);
  };
  const addMore = () => {
    again(true);
    requestAnimationFrame(() => box.current?.focus());
  };
  // Ciò che si è salvato può non chiudere questa voce: allora si resta qui, perché manca ancora qualcosa. La bozza va
  // tolta in ogni caso: la stessa scheda può restare aperta e la bozza salvata non si può salvare di nuovo.
  const settle = (changes: TalkChange[]) => {
    if (changes.some((c) => c.on === item.id)) {
      reset();
      saved(t("saved"));
    } else {
      leave(true);
      addMore();
    }
  };
  const ai = d.view.ai;
  const ready = !!text.trim() && !read.isPending;
  if (read.isPending)
    return (
      <div className="ds-flex" data-testid="own-words">
        <span role="status">
          <AiMark busy /> {t("reading")}
        </span>
        <button type="button" className="btn" onClick={() => abort.current?.abort()}>
          {a("chat.stop")}
        </button>
      </div>
    );
  const stopped = read.error instanceof DOMException && read.error.name === "AbortError";
  return (
    <div className="ds-stack dn-own" data-testid="own-words">
      {asked && <small>{t("said", { text: asked.exchange.question })}</small>}
      {answer?.text && <DiscoveryText text={answer.text} />}
      {answer && !answer.text && !answer.draft?.length && <p>{t("nothing")}</p>}
      {asked && !!draft.length && (
        <TalkDraft
          key={asked.exchange.seq}
          d={d}
          draft={draft}
          from={{ chat: asked.chat.id, seq: asked.exchange.seq }}
          saved={settle}
          dropped={reset}
          again={addMore}
        />
      )}
      {left && (
        <span className="ds-ok" role="status">
          {t("stillOpen")}
        </span>
      )}
      {writing && (
        <>
          <label>
            {t(asked ? "more" : !ai && item.kind === "insight" ? "right" : "own")}
            <textarea
              className="field"
              ref={box}
              rows={3}
              autoFocus={!!cancel}
              maxLength={ai ? 2000 : 600}
              value={text}
              onChange={(ev) => write(ev.target.value)}
            />
          </label>
          {!asked && <small>{t(ai ? "ownHint" : "ownPlainHint")}</small>}
          {!stopped && <ErrorNote error={read.error} />}
          <SaveError error={plain.error} />
          <div className="ds-flex">
            {ai && <AskAi d={d} label={t("read")} disabled={!ready} run={() => read.mutate(undefined)} />}
            {(!ai || (!!read.error && !stopped)) && (
              <button
                type="button"
                className="btn"
                disabled={!ready || plain.busy || text.trim().length > 600}
                onClick={() => plain.mutate(talkChange([plainAnswerTo(item, text.trim())]))}
              >
                {t("asIs")}
              </button>
            )}
            {!asked && d.talk && !cancel && (
              <button type="button" className="ds-link" onClick={() => d.talk?.([item.id])}>
                {t("talk")}
              </button>
            )}
            {cancel && (
              <button type="button" className="ds-link" onClick={cancel}>
                {tr("cancel")}
              </button>
            )}
          </div>
        </>
      )}
    </div>
  );
}
