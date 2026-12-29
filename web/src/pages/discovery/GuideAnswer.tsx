import { useState } from "react";
import type { ChatCite, Exchange } from "../../api/discoveryAssistantApi";
import { useA } from "./assistant";
import { DiscoveryText } from "./DiscoveryText";
import type { Desk } from "./model";
import { leadChange, topicChange, useSaveEntry } from "./notebook";
import { SaveError } from "./SaveError";
import { plain } from "./today";
import { changeLabel } from "./talk";
import { useTalkText } from "./useTalkText";
import { TopicSelect } from "./TopicSelect";

/** Il testo di una risposta senza i numeri delle citazioni, per riusarlo altrove. */
export const plainAnswer = (text: string) => text.replace(/\s*\[\d+(?:\s*,\s*\d+)*\]/g, "").trim();

function Cite({ d, cite, close }: { d: Desk; cite: ChatCite; close: () => void }) {
  const open =
    cite.source_id && d.view.sources.some((s) => s.id === cite.source_id)
      ? () => d.go("sources", cite.source_id)
      : cite.kind === "topic"
        ? () => d.go("home", cite.ref)
        : cite.kind === "picture"
          ? () => d.go("home")
          : undefined;
  const t = useA();
  const label = `[${cite.number}] ${cite.label}`;
  return (
    <li>
      {open ? (
        <button
          type="button"
          className="ds-link"
          onClick={() => {
            open();
            close();
          }}
        >
          {label}
        </button>
      ) : (
        <span>{label}</span>
      )}
      {cite.quote && <blockquote className="dn-quote">{t("quoted", { text: plain(cite.quote) })}</blockquote>}
    </li>
  );
}

/** Che cosa fare di una risposta: nota, ipotesi o frase in quello che si sa. */
function Reuse({ d, x, note }: { d: Desk; x: Exchange; note: (text: string) => void }) {
  const t = useA();
  const save = useSaveEntry(d);
  const [picked, pick] = useState("");
  const [done, finish] = useState("");
  const topic = d.view.topics.find((y) => y.id === picked);
  const text = plainAnswer(x.answer.text);
  const cites = x.answer.cites
    .filter((c) => d.view.sources.some((s) => s.id === c.source_id && !s.private))
    .map((c) => c.source_id + ":" + c.version);
  const store = (change: Parameters<typeof save.mutate>[0]) =>
    save.mutate(change, { onSuccess: () => finish(topic!.title) });
  return (
    <details>
      <summary>{t("chat.use")}</summary>
      <div className="ds-stack">
        <button type="button" className="ds-link ds-fit" onClick={() => note(text)}>
          {t("chat.note")}
        </button>
        <TopicSelect d={d} value={picked} change={pick} />
        {topic && (
          <div className="ds-flex">
            <button
              type="button"
              className="ds-link"
              disabled={save.busy}
              onClick={() =>
                store(
                  topicChange({
                    ...topic,
                    known: [topic.known, text].filter(Boolean).join("\n"),
                    cites: [...new Set([...topic.cites, ...cites])].slice(0, 80),
                  }),
                )
              }
            >
              {t("chat.known")}
            </button>
            <button
              type="button"
              className="ds-link"
              disabled={save.busy}
              onClick={() =>
                store(
                  leadChange({
                    topic_id: topic.id,
                    kind: "idea",
                    title: text.split("\n")[0].slice(0, 240),
                    note: text.length > 240 ? text : "",
                  }),
                )
              }
            >
              {t("chat.idea")}
            </button>
          </div>
        )}
        {done && <small role="status">{t("chat.used", { title: done })}</small>}
        <SaveError error={save.error} />
      </div>
    </details>
  );
}

/** Una risposta con i punti in cui è stato letto ciò che dice. */
export function GuideAnswer({
  d,
  x,
  note,
  close,
}: {
  d: Desk;
  x: Exchange;
  note: (text: string) => void;
  close: () => void;
}) {
  const t = useA();
  const tt = useTalkText();
  const { answer } = x;
  const partly = answer.read.filter((r) => !r.whole).length;
  return (
    <div className="ds-stack">
      <strong>{x.question}</strong>
      {!!answer.about?.length && (
        <small>
          {tt("about")} {answer.about.map((y) => y.text).join(" · ")}
        </small>
      )}
      <div className="ds-inset ds-stack">
        {answer.text && <DiscoveryText text={answer.text} />}
        {!!answer.cites.length && (
          <ul className="dn-found">
            {answer.cites.map((c) => (
              <Cite key={c.number + (c.quote ?? "")} d={d} cite={c} close={close} />
            ))}
          </ul>
        )}
        {!!answer.read.length && (
          <details>
            <summary>{t("chat.read", { count: answer.read.length })}</summary>
            {answer.read.map((r, i) => (
              <small key={i}>{r.whole ? r.label : t("chat.readPart", { title: r.label })}</small>
            ))}
          </details>
        )}
        {(!!answer.skipped || !!partly) && <small>{t("chat.skipped", { count: answer.skipped + partly })}</small>}
        {d.edit && answer.text && !answer.saved?.length && <Reuse d={d} x={x} note={note} />}
      </div>
      {answer.closed && (
        <div className="ds-stack dn-tight" data-testid="talk-saved">
          {answer.saved?.length ? (
            <details>
              <summary className="ds-ok">{tt("savedShort", { count: answer.saved.length })}</summary>
              <ul className="dn-found">
                {answer.saved.map((c, i) => (
                  <li key={i}>
                    <b>{tt(...changeLabel(c, d.view.picture.items))}</b> {c.text || c.title}
                  </li>
                ))}
              </ul>
            </details>
          ) : (
            <small>{tt("dropped")}</small>
          )}
        </div>
      )}
    </div>
  );
}
