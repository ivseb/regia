import { useState } from "react";
import { Select } from "../../components/select";
import type { Suggestion } from "../../api/discoveryAssistantApi";
import { useA, verdictChange } from "./assistant";
import type { Desk } from "./model";
import { useN, useSaveEntry } from "./notebook";
import { SaveError } from "./SaveError";
import { plain } from "./today";

/** La scelta di aprire una cosa da capire nuova, col titolo proposto. */
const FRESH = "new";

function TopicPick({
  d,
  item,
  value,
  change,
}: {
  d: Desk;
  item: Suggestion;
  value: string;
  change: (v: string) => void;
}) {
  const t = useN();
  const tr = useA();
  return (
    <Select className="field" aria-label={t("topic.pick")} value={value} onChange={(ev) => change(ev.target.value)}>
      {!value && <option value="">{t("topic.none")}</option>}
      {item.new_topic && <option value={FRESH}>{tr("finding.newTopic", { title: item.new_topic })}</option>}
      {d.view.topics.map((x) => (
        <option key={x.id} value={x.id}>
          {x.title}
        </option>
      ))}
    </Select>
  );
}

/** Una cosa trovata in una fonte: si conferma, si corregge o si scarta, e si può sempre tornare indietro. */
export function Finding({ d, item, show }: { d: Desk; item: Suggestion; show?: (quote: string) => void }) {
  const t = useA();
  const tr = useN();
  const save = useSaveEntry(d);
  const known = d.view.topics.some((x) => x.id === item.topic_id);
  const [picked, pick] = useState<string>();
  const [text, write] = useState<string>();
  const topic = picked ?? (known ? item.topic_id : item.new_topic ? FRESH : "");
  const question = item.kind === "question";
  const decide = (state: Suggestion["state"]) =>
    save.mutate(
      verdictChange({
        id: item.id,
        rev: item.rev,
        state,
        ...(state === "accepted" && {
          text: text?.trim() || item.text,
          topic_id: topic === FRESH ? "" : topic,
          new_topic: topic === FRESH ? item.new_topic : "",
        }),
      }),
      { onSuccess: () => write(undefined) },
    );
  const under = topic === FRESH ? item.new_topic : (d.view.topics.find((x) => x.id === topic)?.title ?? "");
  const target = d.view.topics.find((x) => x.id === item.topic_id);
  const label = item.kind === "lead" && item.lead_kind ? tr(`lead.kind.${item.lead_kind}`) : t(`kind.${item.kind}`);
  return (
    <li className="dn-lead ds-stack dn-tight" data-testid="discovery-finding">
      <small>
        {[label, item.state !== "new" && t(`finding.${item.state}`, { name: item.name })].filter(Boolean).join(" · ")}
      </small>
      {text === undefined ? (
        <strong className={item.state === "discarded" ? "dn-dead" : undefined}>{item.text}</strong>
      ) : (
        <textarea
          className="field"
          aria-label={t("finding.text")}
          rows={2}
          maxLength={question ? 160 : 600}
          value={text}
          onChange={(ev) => write(ev.target.value)}
        />
      )}
      {item.why && <p>{item.why}</p>}
      {item.quote && (
        <blockquote className="dn-quote">
          {t("quoted", { text: plain(item.quote) })}{" "}
          {show && (
            <button type="button" className="ds-link" onClick={() => show(item.quote)}>
              {item.moment ? t("finding.moment", { moment: item.moment.replace(/^00:0?/, "") }) : t("finding.inText")}
            </button>
          )}
        </blockquote>
      )}
      {item.state === "new" && d.edit && (
        <div className="ds-flex dn-filters">
          {!question &&
            (text === undefined && topic ? (
              <small>{t("finding.under", { title: under })}</small>
            ) : (
              <TopicPick d={d} item={item} value={topic} change={pick} />
            ))}
          <button
            type="button"
            className="btn"
            disabled={save.busy || (!question && !topic) || text?.trim() === ""}
            aria-label={t(question ? "finding.ask" : "finding.right") + ": " + item.text}
            onClick={() => decide("accepted")}
          >
            {t(question ? "finding.ask" : "finding.right")}
          </button>
          <button
            type="button"
            className="btn"
            disabled={save.busy}
            aria-label={t("finding.wrong") + ": " + item.text}
            onClick={() => decide("discarded")}
          >
            {t("finding.wrong")}
          </button>
          <button
            type="button"
            className="ds-link"
            aria-label={(text === undefined ? t("finding.fix") : tr("cancel")) + ": " + item.text}
            onClick={() => write(text === undefined ? item.text : undefined)}
          >
            {text === undefined ? t("finding.fix") : tr("cancel")}
          </button>
        </div>
      )}
      {item.state !== "new" && (
        <div className="ds-flex">
          {item.state === "accepted" && target && (
            <button type="button" className="ds-link" onClick={() => d.go("home", target.id)}>
              {target.title}
            </button>
          )}
          {d.edit && (
            <button
              type="button"
              className="ds-link"
              disabled={save.busy}
              aria-label={t(item.state === "accepted" ? "finding.undo" : "finding.retake") + ": " + item.text}
              onClick={() => decide("new")}
            >
              {t(item.state === "accepted" ? "finding.undo" : "finding.retake")}
            </button>
          )}
        </div>
      )}
      <SaveError error={save.error} />
    </li>
  );
}
