import { useEffect, useRef, useState } from "react";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import { discoveryAssistantApi, type Chat, type Exchange } from "../../api/discoveryAssistantApi";
import { AiMark } from "../../components/AiMark";
import { ErrorNote, Loading, useSingleSubmission } from "../../components/ui";
import { readDraft, writeDraft } from "../../lib/formDraft";
import { canLookInCode, useA, useAiConsent } from "./assistant";
import { ConfirmButton } from "./ConfirmButton";
import { GuideAnswer } from "./GuideAnswer";
import { GuideStart, type Scope } from "./GuideStart";
import { LookupForm } from "./LookupForm";
import { send, type Desk } from "./model";

type Asked = { chat: Chat; exchange: Exchange };
type Talk = { chat: Chat; exchanges: Exchange[] };

/** La conversazione aperta resta nella sessione del browser, così si ritrova cambiando pagina. */
function useTalk(d: Desk) {
  const cache = useQueryClient();
  const root = ["discovery", d.tenant, d.member, d.view.space.id];
  const draft = ["discovery", d.member, d.view.space.id, "chat"].join(":");
  const [id, setId] = useState(() => readDraft<string>(draft) ?? "");
  const open = (chat: string) => {
    writeDraft(draft, chat || null);
    setId(chat);
  };
  const key = (chat: string) => [...root, "chat", chat];
  const talk = useQuery({
    queryKey: key(id),
    enabled: !!id,
    queryFn: ({ signal }) => discoveryAssistantApi.chat(d.view.space.id, id, signal),
    retry: false,
  });
  const keep = (r: Asked) => {
    cache.setQueryData<Talk>(key(r.chat.id), (old) => ({
      chat: r.chat,
      exchanges: [...(old?.exchanges ?? []), r.exchange],
    }));
    open(r.chat.id);
    void cache.invalidateQueries({ queryKey: [...root, "chats"] });
  };
  const remove = useSingleSubmission({
    mutationFn: () => discoveryAssistantApi.deleteChat(d.view.space.id, id),
    onSuccess: () => {
      open("");
      void cache.invalidateQueries({ queryKey: [...root, "chats"] });
    },
  });
  return { id, open, talk, keep, remove };
}

/** La chat di una Discovery: risponde con il materiale raccolto e fa vedere dove l'ha letto. */
export function Guide({
  d,
  item,
  question,
  taken,
  note,
  close,
}: {
  d: Desk;
  /** La domanda scelta nella pagina, da trovare già scritta. */
  question: string;
  taken: () => void;
  item?: string;
  note: (text: string) => void;
  close: () => void;
}) {
  const t = useA();
  const { id, open, talk, keep, remove } = useTalk(d);
  const [text, write] = useState("");
  const [scope, setScope] = useState<Scope>({ own_notes: false, company: false });
  // Chi ha già detto che i testi possono andare al servizio AI non deve ripeterlo qui.
  const agreed = useAiConsent(d);
  const [consent, allow] = useState(agreed.given);
  const [looking, look] = useState("");
  const box = useRef<HTMLTextAreaElement | null>(null);
  const end = useRef<HTMLDivElement | null>(null);
  const latest = useRef<HTMLDivElement>(null);
  const abort = useRef<AbortController | null>(null);
  const ask = useSingleSubmission({
    mutationFn: (question: string) => {
      abort.current = new AbortController();
      const start = id ? { chat: id } : { ...scope, consent };
      return send<Asked>(d, { action: "ask", text: question, item, ...start }, true, abort.current.signal);
    },
    onSuccess: (r: Asked) => {
      keep(r);
      write("");
    },
  });
  useEffect(() => {
    if (!question) return;
    write(question);
    if (id || consent) ask.mutate(question);
    taken();
  }, [question, id, consent, ask, taken]);
  const exchanges = (id && talk.data?.exchanges) || [];
  const last = exchanges.at(-1);
  useEffect(() => () => abort.current?.abort(), []);
  // Una risposta lunga si legge dall'inizio: si porta in vista la domanda, non la fine delle fonti.
  useEffect(() => {
    if (ask.isPending) end.current?.scrollIntoView({ block: "nearest" });
    else if (last) latest.current?.scrollIntoView({ block: "start" });
  }, [last, ask.isPending]);
  const fill = (value: string) => {
    write(value);
    box.current?.focus();
  };
  // Una domanda pronta parte da sola quando il consenso c'è già.
  const quick = (value: string) => {
    fill(value);
    if (consent) ask.mutate(value);
  };
  const save = (value: string) => {
    close();
    note(value);
  };
  const stopped = ask.error instanceof DOMException && ask.error.name === "AbortError";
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
        <GuideStart d={d} scope={scope} change={setScope} consent={consent} allow={allow} fill={quick} open={open} />
      )}
      {id && talk.isPending && <Loading />}
      {id && <ErrorNote error={talk.error} />}
      <div role="log" className="ds-stack">
        {exchanges.map((x) => (
          <div key={x.seq} ref={x === last ? latest : undefined} className="ds-stack ds-exchange">
            <GuideAnswer d={d} x={x} note={save} close={close} />
          </div>
        ))}
        {ask.isPending && (
          <>
            <strong>{ask.variables}</strong>
            <div className="ds-flex">
              <span role="status">
                <AiMark busy /> {t("chat.busy")}
              </span>
              <button type="button" className="btn" onClick={() => abort.current?.abort()}>
                {t("chat.stop")}
              </button>
            </div>
          </>
        )}
        <div ref={end} />
      </div>
      {!ask.isPending && !!last?.answer.next.length && (
        <div className="ds-stack dn-tight">
          {last.answer.next.map((x) => (
            <button key={x} type="button" className="ds-link ds-fit" onClick={() => fill(x)}>
              {x}
            </button>
          ))}
        </div>
      )}
      {!stopped && <ErrorNote error={ask.error} />}
      <form
        className="ds-stack"
        onSubmit={(ev) => {
          ev.preventDefault();
          if (text.trim() && (id || consent)) ask.mutate(text.trim());
        }}
      >
        <label>
          {t("chat.question")}
          <textarea
            className="field"
            rows={3}
            ref={box}
            value={text}
            maxLength={2000}
            disabled={ask.isPending}
            onChange={(ev) => write(ev.target.value)}
          />
        </label>
        <button
          className="btn btn-primary ds-fit"
          disabled={ask.isPending || !text.trim() || (!id && !consent) || (!!id && !talk.data)}
        >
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
      {id && !ask.isPending && (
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
