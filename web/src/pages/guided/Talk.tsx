import { useEffect, useRef, useState } from "react";
import { useMutation } from "@tanstack/react-query";
import { aiPatience } from "../../api/aiApi";
import { AiMark } from "../../components/AiMark";
import { ErrorNote } from "../../components/ui";
import { useT } from "../../i18n/react";
import { guidedApi, talkErrorKey, type Draft, type TalkFile, type Turn } from "./guidedModel";
import { TalkConsent } from "./TalkConsent";
import { TalkFileButton } from "./TalkFileButton";

type Say = { text?: string; unknown?: boolean; file?: TalkFile };

/** Il racconto: ciò che si è detto, la domanda aperta e la risposta. La richiesta si scrive accanto. */
export function Talk({
  d,
  tenant,
  me,
  entry,
  local,
  first,
  ready: loaded,
  busy,
  setBusy,
  typing,
  refresh,
  update,
  manual,
  finish,
}: {
  d: Draft;
  tenant?: string;
  me?: string;
  entry: string;
  local: boolean;
  /** Il racconto comincia ora, con il consenso già dato nella pagina di partenza. */
  first?: { file?: TalkFile };
  /** Si conosce già il modulo da cui si invierà: prima non si comincia. */
  ready: boolean;
  busy: boolean;
  setBusy: (on: boolean) => void;
  typing: (on: boolean) => void;
  refresh: () => Promise<Draft | undefined>;
  update: (d: Draft) => void;
  manual: () => void;
  finish?: () => void;
}) {
  const t = useT();
  const [text, setText] = useState("");
  const [file, setFile] = useState<TalkFile | undefined>(first?.file);
  const [consent, agree] = useState(!!first);
  const spoke = d.turns.some((x) => x.author_id === me);
  const last = d.turns.at(-1);
  const opening = !d.turns.length;
  const talk = useMutation({
    mutationFn: async (say: Say) => {
      const turn = d.turns.length;
      try {
        return await guidedApi.talk(d.id, { ...say, tenant, turn, consent, entry }, AbortSignal.timeout(aiPatience));
      } catch (error) {
        // La risposta può essere arrivata a Regia anche se il collegamento si è interrotto.
        const now = await refresh();
        if (now?.turns[turn]?.author_id === me) return now!;
        throw error;
      }
    },
    onMutate: () => setBusy(true),
    onSettled: () => setBusy(false),
    onSuccess: (result, say) => {
      // Con una risposta pronta, ciò che si stava scrivendo resta nella casella.
      if (say.unknown || say.text === text.trim()) setText("");
      setFile(undefined);
      update(result);
    },
  });
  const started = useRef(false);
  useEffect(() => {
    if (!first || !loaded || started.current || d.turns.length) return;
    started.current = true;
    talk.mutate({ file: first.file });
  });
  const end = useRef<HTMLDivElement>(null);
  useEffect(() => {
    if (d.turns.length > 1 || talk.isPending) end.current?.scrollIntoView({ block: "nearest" });
  }, [d.turns.length, talk.isPending]);
  const unsent = !talk.isPending && (!!text.trim() || (!!file && !opening));
  useEffect(() => typing(unsent), [unsent, typing]);
  const pending = talk.isPending ? talk.variables : undefined;
  const ready = !!last && !last.question;
  const known = talkErrorKey(talk.error);
  const canSay = !busy && (spoke || consent) && (opening || !!text.trim() || !!file);
  const send = () => talk.mutate(opening ? { file } : { text: text.trim(), file });
  return (
    <div className="gd-talk" data-testid="talk">
      {opening && <p className="gd-said whitespace-pre-wrap">{d.answers.idea}</p>}
      {d.turns.map((x, i) => (
        <Exchange key={x.n} turn={x} asked={d.turns[i - 1]?.question} mine={x.author_id === me} />
      ))}
      <div aria-live="polite" className="gd-talk">
        {pending ? (
          <>
            {!opening && (
              <>
                {last?.question && <p className="text-[13px] text-muted">{last.question}</p>}
                <Said text={pending.text ?? ""} unknown={!!pending.unknown} file={pending.file?.name} />
              </>
            )}
            <p role="status">
              <AiMark busy /> {t("ideaGuide.talk.thinking")}
            </p>
            <p className="text-[13px] text-muted">{t("ideaGuide.talk.leave")}</p>
          </>
        ) : (
          last && <Reply turn={last} />
        )}
      </div>
      {!pending && (
        <>
          {ready && finish && (
            <button type="button" className="btn btn-primary self-start" disabled={busy} onClick={finish}>
              {t("ideaGuide.talk.send")} →
            </button>
          )}
          {ready && !finish && <p>{t("ideaGuide.ownerOnly")}</p>}
          {!!last?.choices.length && (spoke || consent) && (
            <div className="flex flex-wrap gap-2" data-testid="talk-choices">
              {last.choices.map((c) => (
                <button
                  key={c}
                  type="button"
                  className="btn max-w-full text-left whitespace-normal"
                  disabled={busy}
                  onClick={() => talk.mutate({ text: c, file })}
                >
                  {c}
                </button>
              ))}
            </div>
          )}
          {!opening && (
            <textarea
              className="field gd-answer"
              data-testid="talk-answer"
              maxLength={8000}
              aria-label={t(ready ? "ideaGuide.talk.more" : "ideaGuide.talk.answer")}
              placeholder={t(ready ? "ideaGuide.talk.more" : "ideaGuide.talk.answer")}
              value={text}
              disabled={busy}
              onChange={(e) => setText(e.target.value)}
              onKeyDown={(e) => {
                if (e.key === "Enter" && (e.metaKey || e.ctrlKey) && canSay) send();
              }}
            />
          )}
          {!spoke && !(first && opening) && <TalkConsent local={local} on={consent} set={agree} />}
          <div className="flex flex-wrap items-center gap-2">
            {(!ready || !!text.trim() || !!file) && (
              <button
                type="button"
                className={ready ? "btn" : "btn btn-primary"}
                data-testid="talk-send"
                disabled={!canSay}
                onClick={send}
              >
                {t(!opening ? "ideaGuide.talk.go" : talk.error ? "ideaGuide.talk.retry" : "ideaGuide.talk.start")}
              </button>
            )}
            {!!last?.question && (
              <button
                type="button"
                className="btn"
                data-testid="talk-unknown"
                disabled={busy || !(spoke || consent)}
                onClick={() => talk.mutate({ unknown: true, text: text.trim(), file })}
              >
                {t("ideaGuide.talk.unknown")}
              </button>
            )}
            <TalkFileButton file={file} setFile={setFile} disabled={busy} />
          </div>
          {known ? (
            <p role="alert" className="text-flag">
              {t(known)}
            </p>
          ) : (
            <ErrorNote error={talk.error} />
          )}
          <div className="flex flex-wrap gap-x-5">
            {!ready && !opening && finish && (
              <button type="button" className="gd-link" disabled={busy} onClick={finish}>
                {t("ideaGuide.talk.enough")}
              </button>
            )}
            <button type="button" className="gd-link" disabled={busy} onClick={manual}>
              {t("ideaGuide.talk.manual")}
            </button>
          </div>
        </>
      )}
      <div ref={end} />
    </div>
  );
}

function Exchange({ turn, asked, mine }: { turn: Turn; asked?: string; mine: boolean }) {
  return (
    <>
      {asked && <p className="text-[13px] text-muted">{asked}</p>}
      <Said text={turn.said} unknown={turn.unknown} file={turn.file} author={mine ? undefined : turn.author} />
    </>
  );
}

function Said({ text, unknown, file, author }: { text: string; unknown: boolean; file?: string; author?: string }) {
  const t = useT();
  const from = file && t("ideaGuide.talk.fromFile", { name: file });
  return (
    <div className="gd-said">
      {author && <b className="block text-[12px] text-muted">{author}</b>}
      {unknown && <span className="block">{t("ideaGuide.talk.unknown")}</span>}
      {text && text !== from && <span className="whitespace-pre-wrap">{text}</span>}
      {from && <span className="block text-[13px] text-muted">{from}</span>}
    </div>
  );
}

/** Che cosa ha capito Regia, il messaggio da mandare a chi potrebbe sapere e la prossima domanda. */
function Reply({ turn }: { turn: Turn }) {
  const t = useT();
  const [copied, setCopied] = useState<boolean>();
  return (
    <>
      {turn.reply && <p>{turn.reply}</p>}
      {turn.ask_text && (
        <div className="gd-box" data-testid="talk-ask">
          <p>
            {t("ideaGuide.talk.askWho")} <b>{turn.ask_who}</b>
          </p>
          <p className="my-2 whitespace-pre-wrap">{turn.ask_text}</p>
          <button
            type="button"
            className="btn"
            onClick={() =>
              navigator.clipboard.writeText(turn.ask_text!).then(
                () => setCopied(true),
                () => setCopied(false),
              )
            }
          >
            {t(copied ? "ideaGuide.copied" : "ideaGuide.talk.copyAsk")}
          </button>
          {copied === false && <p role="status">{t("ideaGuide.talk.copyByHand")}</p>}
        </div>
      )}
      <h2 data-testid="talk-question">{turn.question || t("ideaGuide.talk.done")}</h2>
      {!turn.question && <p className="text-muted">{t("ideaGuide.talk.doneHelp")}</p>}
    </>
  );
}
