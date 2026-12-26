import { useState } from "react";
import type { Tidy } from "../../api/discoveryAssistantApi";
import type { Topic } from "../../api/discoveryNotebookApi";
import { ErrorNote, useSingleSubmission } from "../../components/ui";
import { AskAi } from "./AskAi";
import { useA } from "./assistant";
import { send, type Desk } from "./model";
import { decisionChange, topicChange, useN, useSaveEntry } from "./notebook";
import { SaveError } from "./SaveError";

function Extras({ d, topic, tidy }: { d: Desk; topic: Topic; tidy: Tidy }) {
  const t = useA();
  const save = useSaveEntry(d);
  const known = (title: string) => d.view.topics.some((x) => x.title === title.slice(0, 160));
  const asked = (question: string) => d.view.decisions.some((x) => x.question === question.slice(0, 240));
  return (
    <>
      {!!tidy.conflicts.length && (
        <section className="ds-stack dn-tight">
          <h3>{t("tidy.conflicts")}</h3>
          {tidy.conflicts.map((c, i) => (
            <div key={i} className="dn-do">
              <div>
                <strong>{c.question}</strong>
                {c.sides.map((s, j) => (
                  <small key={j}>{[s.who, s.text].filter(Boolean).join(": ")}</small>
                ))}
              </div>
              {asked(c.question) ? (
                <span className="ds-ok">{t("tidy.done")}</span>
              ) : (
                <button
                  type="button"
                  className="btn"
                  disabled={save.busy}
                  aria-label={t("tidy.decide") + ": " + c.question}
                  onClick={() =>
                    save.mutate(
                      decisionChange({
                        topic_id: topic.id,
                        question: c.question.slice(0, 240),
                        options: c.sides.map((s) => ({ text: s.text, who: s.who, cites: s.cites ?? [] })),
                        rev: 0,
                      }),
                    )
                  }
                >
                  {t("tidy.decide")}
                </button>
              )}
            </div>
          ))}
        </section>
      )}
      {!!tidy.missing.length && (
        <section className="ds-stack dn-tight">
          <h3>{t("tidy.missing")}</h3>
          {tidy.missing.map((m, i) => (
            <div key={i} className="dn-do">
              <span>{m}</span>
              {known(m) ? (
                <span className="ds-ok">{t("tidy.done")}</span>
              ) : (
                <button
                  type="button"
                  className="btn"
                  disabled={save.busy}
                  aria-label={t("tidy.topic") + ": " + m}
                  onClick={() => save.mutate(topicChange({ title: m.slice(0, 160) }))}
                >
                  {t("tidy.topic")}
                </button>
              )}
            </div>
          ))}
        </section>
      )}
      <SaveError error={save.error} />
    </>
  );
}

/** «Rimetti in ordine»: una proposta accanto al testo di adesso, con ciò che non torna e ciò che manca. */
export function TidyPanel({ d, topic }: { d: Desk; topic: Topic }) {
  const t = useA();
  const tr = useN();
  const save = useSaveEntry(d);
  const [found, set] = useState<Tidy>();
  const [text, write] = useState("");
  const [kept, keep] = useState(false);
  const ask = useSingleSubmission({
    mutationFn: () => send<Tidy>(d, { action: "tidy", consent: true, item: topic.id }, true),
    onSuccess: (r: Tidy) => {
      set(r);
      write(r.known);
      keep(false);
    },
  });
  if (!found)
    return (
      <>
        <AskAi
          d={d}
          label={t("tidy")}
          working={ask.isPending ? t("tidy.busy") : undefined}
          run={() => ask.mutate(undefined)}
        />
        <ErrorNote error={ask.error} />
      </>
    );
  return (
    <div className="ds-inset ds-stack" data-testid="discovery-tidy">
      {!kept && (
        <>
          <div className="ds-pair">
            <div className="ds-stack dn-tight">
              <h3>{t("tidy.now")}</h3>
              <div className="ds-read">{topic.known || tr("known.empty")}</div>
            </div>
            <label>
              {t("tidy.proposal")}
              <textarea
                className="field"
                rows={Math.min(28, Math.max(10, Math.ceil(text.length / 42)))}
                maxLength={32000}
                value={text}
                onChange={(ev) => write(ev.target.value)}
              />
            </label>
          </div>
          <SaveError error={save.error} />
          <div className="ds-flex">
            <button
              type="button"
              className="btn btn-primary"
              disabled={save.busy || !text.trim()}
              onClick={() =>
                save.mutate(topicChange({ ...topic, known: text.trim(), rev: found.rev }), {
                  onSuccess: () => keep(true),
                })
              }
            >
              {t("tidy.use")}
            </button>
            <button type="button" className="btn" onClick={() => keep(true)}>
              {t("tidy.leave")}
            </button>
          </div>
        </>
      )}
      <Extras d={d} topic={topic} tidy={found} />
      {kept && (
        <button type="button" className="ds-link ds-fit" onClick={() => set(undefined)}>
          {tr("close")}
        </button>
      )}
    </div>
  );
}
