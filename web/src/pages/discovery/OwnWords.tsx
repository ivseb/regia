import { useEffect, useRef, useState } from "react";
import type { PictureItem, TalkChange } from "../../api/discoveryAssistantApi";
import { AiMark } from "../../components/AiMark";
import { ErrorNote } from "../../components/ui";
import { AskAi } from "./AskAi";
import { useA, useFailure } from "./assistant";
import { DiscoveryText } from "./DiscoveryText";
import type { Desk } from "./model";
import { useN, useSaveEntry } from "./notebook";
import { SaveError } from "./SaveError";
import { dropDraft, plainAnswerTo, replyState, talkChange } from "./talk";
import { TalkDraft } from "./TalkDraft";
import { useReply } from "./useReply";
import { useTalkText } from "./useTalkText";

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
  const failure = useFailure();
  const { text, write, reply, from, ask, stop } = useReply(d, item);
  const [more, addMore] = useState<number>();
  const box = useRef<HTMLTextAreaElement>(null);
  const plain = useSaveEntry(d, () => {
    write("");
    saved(t("saved"));
  });
  const drop = useSaveEntry(d);
  const state = reply && replyState(reply);
  const answer = reply?.exchange.answer;
  const draft = state === "ready" ? (answer?.draft ?? []) : [];
  const left = state === "left";
  // Chi ha appena salvato, se la voce resta aperta, continua a scrivere da qui.
  const justSaved = useRef(false);
  useEffect(() => {
    if (left && justSaved.current) box.current?.focus();
    justSaved.current = false;
  }, [left]);
  const settle = (changes: TalkChange[]) => {
    if (changes.some((c) => c.on === item.id)) saved(t("saved"));
    else justSaved.current = true;
  };
  const ai = d.view.ai;
  if (ask.isPending || state === "running")
    return (
      <div className="ds-stack dn-own" data-testid="own-words">
        <small>{t("said", { text: ask.isPending ? ask.variables : reply!.exchange.question })}</small>
        <div className="ds-flex">
          <span role="status">
            <AiMark busy /> {t("reading")}
          </span>
          <button
            type="button"
            className="btn"
            disabled={ask.isPending || stop.isPending}
            onClick={() => stop.mutate(undefined)}
          >
            {a("chat.stop")}
          </button>
        </div>
        <small>{t("goOn")}</small>
        <ErrorNote error={stop.error} />
      </div>
    );
  const writing = !draft.length || more === reply?.exchange.seq;
  // Dopo un errore il testo si ritrova scritto, da rimandare o da salvare così com'è.
  const said = text || (state === "failed" ? reply!.exchange.question : "");
  const ready = !!said.trim();
  const open = state === "ready" && !draft.length;
  return (
    <div className="ds-stack dn-own" data-testid="own-words">
      {reply && state !== "failed" && <small>{t("said", { text: reply.exchange.question })}</small>}
      {state !== "failed" && answer?.text && <DiscoveryText text={answer.text} />}
      {open && !answer?.text && <p>{t("nothing")}</p>}
      {from && !!draft.length && (
        <TalkDraft
          key={from.chat + from.seq}
          d={d}
          draft={draft}
          from={from}
          saved={settle}
          dropped={() => addMore(undefined)}
          again={() => {
            addMore(from.seq);
            requestAnimationFrame(() => box.current?.focus());
          }}
        />
      )}
      {left && (
        <span className="ds-ok" role="status">
          {t("stillOpen")}
        </span>
      )}
      {state === "failed" && <p role="alert">{failure(answer?.error)}</p>}
      {writing && (
        <>
          <label>
            {t(reply && state !== "failed" ? "more" : !ai && item.kind === "insight" ? "right" : "own")}
            <textarea
              className="field"
              ref={box}
              rows={3}
              autoFocus={!!cancel}
              maxLength={ai ? 2000 : 600}
              value={said}
              onChange={(ev) => write(ev.target.value)}
            />
          </label>
          {!reply && <small>{t(ai ? "ownHint" : "ownPlainHint")}</small>}
          <ErrorNote error={ask.error} />
          <SaveError error={plain.error ?? drop.error} />
          <div className="ds-flex">
            {ai && <AskAi d={d} label={t("read")} disabled={!ready} run={() => ask.mutate(said.trim())} />}
            {(!ai || !!ask.error || state === "failed") && (
              <button
                type="button"
                className="btn"
                disabled={!ready || plain.busy || said.trim().length > 600}
                onClick={() => plain.mutate(talkChange([plainAnswerTo(item, said.trim())]))}
              >
                {t("asIs")}
              </button>
            )}
            {!reply && d.talk && !cancel && (
              <button type="button" className="ds-link" onClick={() => d.talk?.([item.id])}>
                {t("talk")}
              </button>
            )}
            {from && (open || state === "failed") && (
              <button
                type="button"
                className="ds-link"
                disabled={drop.busy}
                onClick={() => {
                  write("");
                  drop.mutate(dropDraft(from));
                }}
              >
                {t("drop")}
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
