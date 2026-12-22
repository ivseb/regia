import type { Decision, Option } from "../../api/discoveryNotebookApi";
import { CitePicker } from "./Cites";
import { useDoc } from "./documentText";
import { EntryConflict } from "./EntryConflict";
import type { Desk } from "./model";
import { decisionChange, useEntryDraft, useN, useSaveEntry } from "./notebook";
import { SaveError } from "./SaveError";

const blank: Option = { text: "", who: "", cites: [] };

/** Una scelta da fare: la domanda e le idee fra cui decidere, con le aree che le chiedono. */
export function DecisionForm({
  d,
  topic,
  decision,
  close,
}: {
  d: Desk;
  topic: string;
  decision?: Decision;
  close: () => void;
}) {
  const t = useDoc();
  const tr = useN();
  const save = useSaveEntry(d);
  const saved = { question: decision?.question ?? "", options: decision?.options ?? [blank, blank] };
  const draft = useEntryDraft(
    ["discovery", d.member, "decision", decision?.id ?? "new-" + topic].join(":"),
    saved,
    decision?.rev ?? 0,
  );
  const v = draft.value;
  const change = (i: number, o: Partial<Option>) =>
    draft.change({ ...v, options: v.options.map((x, j) => (i === j ? { ...x, ...o } : x)) });
  const leave = () => {
    draft.discard();
    close();
  };
  const ready = !!v.question.trim() && v.options.every((o) => o.text.trim());
  return (
    <form
      className="ds-inset ds-stack"
      onSubmit={(ev) => {
        ev.preventDefault();
        const next = { id: decision?.id, topic_id: topic, chosen: decision?.chosen, ...v, rev: draft.base };
        save.mutate(decisionChange(next), { onSuccess: leave });
      }}
    >
      <label>
        {t("decision.question")}
        <input
          className="field"
          autoFocus
          maxLength={240}
          placeholder={t("decision.placeholder")}
          value={v.question}
          onChange={(ev) => draft.change({ ...v, question: ev.target.value })}
        />
      </label>
      {v.options.map((o, i) => (
        <fieldset key={i} className="ds-stack">
          <div className="ds-pair">
            <label>
              {t("decision.option", { number: i + 1 })}
              <input
                className="field"
                maxLength={600}
                value={o.text}
                onChange={(ev) => change(i, { text: ev.target.value })}
              />
            </label>
            <label>
              {t("decision.who")}
              <input
                className="field"
                maxLength={240}
                placeholder={t("area.placeholder")}
                value={o.who}
                onChange={(ev) => change(i, { who: ev.target.value })}
              />
            </label>
          </div>
          <div className="ds-flex">
            <CitePicker d={d} value={o.cites} change={(cites) => change(i, { cites })} />
            {v.options.length > 2 && decision?.chosen == null && (
              <button
                type="button"
                className="ds-link"
                aria-label={t("decision.removeOption", { number: i + 1 })}
                onClick={() => draft.change({ ...v, options: v.options.filter((_, j) => j !== i) })}
              >
                {t("remove")}
              </button>
            )}
          </div>
        </fieldset>
      ))}
      {v.options.length < 6 && (
        <button
          type="button"
          className="ds-link ds-fit"
          onClick={() => draft.change({ ...v, options: [...v.options, blank] })}
        >
          {t("decision.addOption")}
        </button>
      )}
      {decision && draft.stale && !save.busy ? (
        <EntryConflict
          text={[decision.question, ...decision.options.map((o) => o.text)].join("\n")}
          keep={draft.keep}
          take={draft.discard}
        />
      ) : (
        <SaveError error={save.error} />
      )}
      <div className="ds-flex">
        <button className="btn btn-primary" disabled={save.busy || !ready || (!!decision && draft.stale)}>
          {tr("save")}
        </button>
        <button type="button" className="btn" onClick={leave}>
          {tr("cancel")}
        </button>
      </div>
    </form>
  );
}
