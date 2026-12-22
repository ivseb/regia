import { useState } from "react";
import { Select } from "../../components/select";
import type { Topic, TopicState } from "../../api/discoveryNotebookApi";
import type { Desk } from "./model";
import { ConfirmButton } from "./ConfirmButton";
import { EntryConflict } from "./EntryConflict";
import { LeadForm } from "./LeadForm";
import { LeadItem } from "./LeadItem";
import { NoteForm } from "./NoteForm";
import { materialOf, topicChange, useEntryDraft, useN, useSaveEntry } from "./notebook";
import { SaveError } from "./SaveError";
import { SourceLine } from "./SourceLine";
import { childLeads } from "./today";

function Known({ d, topic }: { d: Desk; topic: Topic }) {
  const t = useN();
  const save = useSaveEntry(d);
  const draft = useEntryDraft(
    ["discovery", d.member, "topic", topic.id].join(":"),
    { title: topic.title, known: topic.known },
    topic.rev,
  );
  const [editing, edit] = useState(draft.dirty);
  const v = draft.value;
  const leave = () => {
    draft.discard();
    edit(false);
  };
  if (!editing)
    return (
      <section className="ds-stack">
        <h3>{t("known")}</h3>
        <div className="ds-read">{topic.known || t("known.empty")}</div>
        {d.edit && (
          <button type="button" className="btn ds-fit" onClick={() => edit(true)}>
            {t("edit")}
          </button>
        )}
      </section>
    );
  return (
    <form
      className="ds-stack"
      onSubmit={(ev) => {
        ev.preventDefault();
        save.mutate(topicChange({ ...topic, ...v, rev: draft.base }), { onSuccess: leave });
      }}
    >
      <label>
        {t("topic.title")}
        <input
          className="field"
          required
          maxLength={160}
          value={v.title}
          onChange={(ev) => draft.change({ ...v, title: ev.target.value })}
        />
      </label>
      <label>
        {t("known")}
        <textarea
          className="field"
          rows={6}
          maxLength={8000}
          placeholder={t("known.placeholder")}
          value={v.known}
          onChange={(ev) => draft.change({ ...v, known: ev.target.value })}
        />
      </label>
      {draft.stale && !save.busy ? (
        <EntryConflict
          text={[topic.title, topic.known].filter(Boolean).join("\n\n")}
          keep={draft.keep}
          take={draft.discard}
        />
      ) : (
        <SaveError error={save.error} />
      )}
      <div className="ds-flex">
        <button className="btn btn-primary" disabled={save.busy || draft.stale || !v.title.trim()}>
          {t("save")}
        </button>
        <button type="button" className="btn" onClick={leave}>
          {t("cancel")}
        </button>
      </div>
    </form>
  );
}

export function TopicPage({ d, topic }: { d: Desk; topic: Topic }) {
  const t = useN();
  const save = useSaveEntry(d);
  const leads = d.view.leads.filter((l) => l.topic_id === topic.id);
  const linked = d.view.sources.filter((s) => materialOf(d, s.id).topic_id === topic.id);
  const states: TopicState[] = ["open", "undecided", "clear"];
  return (
    <div className="ds-stack dn-page">
      <button type="button" className="ds-link ds-fit" onClick={() => d.go("home")}>
        ← {t("back.home")}
      </button>
      <div className="ds-line dn-head">
        <h2>{topic.title}</h2>
        {d.edit ? (
          <Select
            className="field"
            aria-label={t("state")}
            value={topic.state}
            disabled={save.busy}
            onChange={(ev) => save.mutate(topicChange({ ...topic, state: ev.target.value as TopicState }))}
          >
            {states.map((s) => (
              <option key={s} value={s}>
                {t(`state.${s}`)}
              </option>
            ))}
          </Select>
        ) : (
          <span className="ds-pill">{t(`state.${topic.state}`)}</span>
        )}
      </div>
      <SaveError error={save.error} />
      <Known d={d} topic={topic} />
      {(!!leads.length || d.edit) && (
        <section className="ds-stack">
          <h3>{t("leads")}</h3>
          {!leads.length && <p>{t("leads.hint")}</p>}
          <ul className="dn-leads">
            {childLeads(leads, "").map((l) => (
              <LeadItem key={l.id} d={d} lead={l} />
            ))}
          </ul>
          {d.edit && <LeadForm d={d} topic={topic.id} label={t("lead.new")} />}
        </section>
      )}
      {(!!linked.length || d.edit) && (
        <section className="ds-stack">
          <h3>{t("topic.material")}</h3>
          {!!linked.length && (
            <div>
              {linked.map((s) => (
                <SourceLine key={s.id} d={d} source={s} />
              ))}
            </div>
          )}
          {d.edit && <NoteForm key={topic.id} d={d} topic={topic.id} label={t("note.about")} />}
        </section>
      )}
      {d.edit && (
        <ConfirmButton
          label={t("delete")}
          question={t("topic.delete")}
          busy={save.busy}
          confirm={() =>
            save.mutate(
              { action: "topic_delete", notebook: { topic: { id: topic.id, rev: topic.rev } } },
              { onSuccess: () => d.go("home") },
            )
          }
        />
      )}
    </div>
  );
}
