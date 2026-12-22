import type { Lookup } from "../../api/discoveryAssistantApi";
import { useA } from "./assistant";
import { Outcome } from "./Lookups";
import type { Desk, Source } from "./model";
import { materialChange, materialOf, topicChange, useSaveEntry } from "./notebook";
import { SaveError } from "./SaveError";
import { TopicSelect } from "./TopicSelect";

/** La risposta trovata nel codice, con le righe che la provano e ciò che resta da chiarire. */
export function LookupPage({ d, source, lookup }: { d: Desk; source: Source; lookup: Lookup }) {
  const t = useA();
  const save = useSaveEntry(d);
  const { answer, evidence, unsure } = lookup.result;
  const material = materialOf(d, source.id);
  const topic = d.view.topics.find((x) => x.id === material.topic_id);
  const ref = source.id + ":" + source.version;
  const added = !!topic?.cites.some((c) => c.split(":")[0] === source.id);
  return (
    <div className="ds-stack" data-testid="discovery-lookup-answer">
      <Outcome value={lookup.outcome} />
      <div className="ds-read dn-text">{answer}</div>
      {d.edit && (
        <>
          <TopicSelect
            d={d}
            value={material.topic_id}
            change={(topic_id) => save.mutate(materialChange({ ...material, topic_id }))}
          />
          {topic &&
            (added ? (
              <span className="ds-ok ds-fit">{t("code.added", { title: topic.title })}</span>
            ) : (
              <button
                type="button"
                className="btn btn-primary ds-fit"
                disabled={save.busy}
                onClick={() =>
                  save.mutate(
                    topicChange({
                      ...topic,
                      known: [topic.known, answer].filter(Boolean).join("\n"),
                      cites: [...topic.cites, ref],
                    }),
                  )
                }
              >
                {t("code.add")}
              </button>
            ))}
          <SaveError error={save.error} />
        </>
      )}
      {!!evidence.length && (
        <section className="ds-stack">
          <h3>{t("code.evidence")}</h3>
          <ul>
            {evidence.map((x, i) => (
              <li key={i}>
                {x.shows}{" "}
                <a href={x.url} target="_blank" rel="noreferrer" className="ds-link">
                  {x.file}:{x.line}
                </a>
              </li>
            ))}
          </ul>
        </section>
      )}
      {!!unsure.length && (
        <section className="ds-stack">
          <h3>{t("code.unsure")}</h3>
          <ul>
            {unsure.map((x, i) => (
              <li key={i}>{x}</li>
            ))}
          </ul>
        </section>
      )}
      <small>
        {lookup.targets
          .map((x) =>
            t(x.partial ? "code.targetPartial" : "code.target", { name: x.name, commit: x.commit.slice(0, 8) }),
          )
          .join(" · ")}
        {lookup.production && " · " + t("code.inProduction")}
      </small>
    </div>
  );
}
