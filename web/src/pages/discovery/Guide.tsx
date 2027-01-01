import { useEffect, useEffectEvent, useRef, useState } from "react";
import type { Asked } from "../../api/discoveryAssistantApi";
import { AiMark } from "../../components/AiMark";
import { ErrorNote, Loading, useSingleSubmission } from "../../components/ui";
import { canLookInCode, useA, useAiConsent, useFailure } from "./assistant";
import { ConfirmButton } from "./ConfirmButton";
import { GuideAnswer } from "./GuideAnswer";
import { GuidePoints } from "./GuidePoints";
import { GuideStart, type Scope } from "./GuideStart";
import { LookupForm } from "./LookupForm";
import { send, type Desk } from "./model";
import { useTalkText } from "./useTalkText";
import { TalkDraft } from "./TalkDraft";
import { useGuideTalk } from "./useGuideTalk";

/** La chat di una Discovery: risponde con il materiale raccolto e fa vedere dove l'ha letto. */
export function Guide({
  d,
  item,
  question,
  taken,
  points,
  setPoints,
  front,
  note,
  close,
}: {
  d: Desk;
  /** La domanda scelta nella pagina, da trovare già scritta. */
  question: string;
  taken: () => void;
  /** Le voci di cui la persona ha scelto di parlare, e quelle che ha davanti sullo schermo. */
  points: string[];
  setPoints: (ids: string[]) => void;
  front: string[];
  item?: string;
  note: (text: string) => void;
  close: () => void;
}) {
  const t = useA();
  const tt = useTalkText();
  const failure = useFailure();
  const { id, open, talk, keep, settle, remove, stop } = useGuideTalk(d);
  const [text, write] = useState("");
  const [scope, setScope] = useState<Scope>({ own_notes: false, company: false });
  // Chi ha già detto che i testi possono andare al servizio AI non deve ripeterlo qui.
  const agreed = useAiConsent(d);
  const [consent, allow] = useState(agreed.given);
  const [looking, look] = useState("");
  const box = useRef<HTMLTextAreaElement | null>(null);
  const end = useRef<HTMLDivElement | null>(null);
  const latest = useRef<HTMLDivElement>(null);
  const ask = useSingleSubmission({
    mutationFn: (question: string) => {
      const start = id ? { chat: id } : { ...scope, consent };
      return send<Asked>(d, { action: "ask", text: question, item, items: points, open: front, ...start }, true);
    },
    onSuccess: (r: Asked) => {
      keep(r);
      write("");
    },
  });
  // Solo una nuova domanda scelta sulla pagina avvia l'invio. Un cambio di consenso
  // o l'aggiornamento della chat non deve inviare di nuovo la stessa domanda.
  const receiveQuestion = useEffectEvent((value: string) => {
    write(value);
    if (id || consent) ask.mutate(value);
    taken();
  });
  useEffect(() => {
    if (question) receiveQuestion(question);
  }, [question]);
  // Alla domanda in attesa si lavora anche a pannello chiuso: chi torna la ritrova qui.
  const all = (id && talk.data?.exchanges) || [];
  const waiting = all.find((x) => x.answer.state === "running");
  const failed = all.find((x) => x.answer.state === "failed");
  const exchanges = all.filter((x) => !x.answer.state);
  const last = exchanges.at(-1);
  const busy = ask.isPending || !!waiting;
  // Una risposta lunga si legge dall'inizio: si porta in vista la domanda, non la fine delle fonti.
  useEffect(() => {
    if (busy) end.current?.scrollIntoView({ block: "nearest" });
    else if (last) latest.current?.scrollIntoView({ block: "start" });
  }, [last?.seq, last, busy]);
  const fill = (value: string) => {
    write(value);
    box.current?.focus();
  };
  // Una domanda pronta parte da sola quando il consenso c'è già.
  const quick = (value: string) => {
    fill(value);
    if (id || consent) ask.mutate(value);
  };
  const save = (value: string) => {
    close();
    note(value);
  };
  const draft = last && !last.answer.closed ? (last.answer.draft ?? []) : [];
  const ready = !!text.trim() && !busy && (id ? !!talk.data : consent);
  return (
    <div className="ds ds-guide" data-testid="discovery-chat">
      <div className="ds-line">
        <h3>{(id && talk.data?.chat.title) || d.view.space.title}</h3>
        {id && (
          <button type="button" className="ds-link" onClick={() => open("")}>
            {t("chat.new")}
          </button>
        )}
      </div>
      {!id && (
        <GuideStart
          d={d}
          scope={scope}
          change={setScope}
          consent={consent}
          allow={(v) => {
            allow(v);
            // Vale per tutta la Discovery: chi ha detto di sì qui non se lo sente chiedere di nuovo sulle voci.
            if (v) agreed.give();
          }}
          fill={quick}
          open={open}
        />
      )}
      {id && talk.isPending && <Loading />}
      {id && <ErrorNote error={talk.error} />}
      <div role="log" className="ds-stack">
        {exchanges.map((x) => (
          <div key={x.seq} ref={x === last ? latest : undefined} className="ds-stack ds-exchange">
            <GuideAnswer d={d} x={x} note={save} close={close} />
          </div>
        ))}
        {busy && (
          <>
            <strong>{ask.isPending ? ask.variables : waiting!.question}</strong>
            <div className="ds-flex">
              <span role="status">
                <AiMark busy /> {t("chat.busy")}
              </span>
              <button
                type="button"
                className="btn"
                disabled={!waiting || stop.isPending}
                onClick={() => stop.mutate(waiting!, { onSuccess: () => write(waiting!.question) })}
              >
                {t("chat.stop")}
              </button>
            </div>
          </>
        )}
        {failed && !busy && (
          <>
            <strong>{failed.question}</strong>
            <p role="alert">{failure(failed.answer.error)}</p>
            <button type="button" className="btn ds-fit" onClick={() => quick(failed.question)}>
              {t("retry")}
            </button>
          </>
        )}
        <div ref={end} />
      </div>
      {!busy && !!last && !!draft.length && (
        <TalkDraft
          key={last.seq}
          d={d}
          draft={draft}
          from={{ chat: id, seq: last.seq }}
          saved={(saved) => settle({ closed: true, saved })}
          dropped={() => settle({ closed: true, saved: [] })}
          again={() => box.current?.focus()}
        />
      )}
      {!busy && !!last && (
        <div className="ds-stack dn-tight">
          {last.answer.next.map((x) => (
            <button key={x} type="button" className="ds-link ds-fit" onClick={() => fill(x)}>
              {x}
            </button>
          ))}
          {d.edit && !draft.length && !last.answer.closed && (
            <button type="button" className="ds-link ds-fit" onClick={() => quick(tt("sumText"))}>
              {tt("sum")}
            </button>
          )}
        </div>
      )}
      <ErrorNote error={ask.error ?? stop.error} />
      <form
        className="ds-stack"
        onSubmit={(ev) => {
          ev.preventDefault();
          if (ready) ask.mutate(text.trim());
        }}
      >
        {d.edit && <GuidePoints d={d} value={points} change={setPoints} />}
        <label>
          {d.edit ? tt("question") : t("chat.question")}
          <textarea
            className="field"
            rows={3}
            ref={box}
            value={text}
            maxLength={2000}
            disabled={busy}
            onChange={(ev) => write(ev.target.value)}
            onKeyDown={(ev) => {
              if (ev.key !== "Enter" || ev.shiftKey || ev.nativeEvent.isComposing) return;
              ev.preventDefault();
              ev.currentTarget.form?.requestSubmit();
            }}
          />
        </label>
        <button className="btn btn-primary ds-fit" disabled={!ready}>
          {t("chat.send")}
        </button>
      </form>
      {canLookInCode(d) &&
        (looking ? (
          <LookupForm
            d={d}
            question={looking.trim()}
            close={(sent) => {
              look("");
              if (sent) {
                d.go("sources");
                close();
              }
            }}
          />
        ) : (
          <button type="button" className="ds-link ds-fit" onClick={() => look(text.trim() || last?.question || " ")}>
            {t("chat.code")}
          </button>
        ))}
      {id && !busy && (
        <ConfirmButton
          label={t("chat.delete")}
          question={t("chat.deleteSure")}
          busy={remove.isPending}
          confirm={() => remove.mutate(undefined)}
        />
      )}
      <ErrorNote error={remove.error} />
      <small>{t("chat.private")}</small>
    </div>
  );
}
