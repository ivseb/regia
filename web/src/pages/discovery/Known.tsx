import { useState } from "react";
import type { Topic } from "../../api/discoveryNotebookApi";
import { ErrorNote } from "../../components/ui";
import { fmtDateTime } from "../../i18n/format";
import { CitePicker, Cites } from "./Cites";
import { useDoc } from "./documentText";
import { EntryConflict } from "./EntryConflict";
import type { Desk } from "./model";
import { topicChange, useEntryDraft, useN, useSaveEntry, useVersions } from "./notebook";
import { SaveError } from "./SaveError";

/** I testi precedenti di una cosa da capire. */
export function KnownVersions({ d, topic }: { d: Desk; topic: Topic }) {
  const t = useN();
  const [open, show] = useState(false);
  const list = useVersions(d, topic.id, open);
  const versions = list.data?.topics ?? [];
  const none = useDoc()("versions.none");
  return (
    <details onToggle={(ev) => show(ev.currentTarget.open)}>
      <summary>{t("source.versions")}</summary>
      <ErrorNote error={list.error} />
      {list.isSuccess && !versions.length && <p>{none}</p>}
      {versions.map((v) => (
        <details key={v.version}>
          <summary>{[fmtDateTime(v.at), v.name].join(" · ")}</summary>
          <strong>{v.title}</strong>
          <div className="ds-read">{v.known}</div>
        </details>
      ))}
    </details>
  );
}

function KnownForm({ d, topic, close }: { d: Desk; topic: Topic; close: () => void }) {
  const t = useN();
  const save = useSaveEntry(d);
  const draft = useKnownDraft(d, topic);
  const v = draft.value;
  const leave = () => {
    draft.discard();
    close();
  };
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
          rows={8}
          maxLength={32000}
          placeholder={t("known.placeholder")}
          value={v.known}
          onChange={(ev) => draft.change({ ...v, known: ev.target.value })}
        />
      </label>
      <CitePicker d={d} value={v.cites} change={(cites) => draft.change({ ...v, cites })} />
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

const useKnownDraft = (d: Desk, topic: Topic) =>
  useEntryDraft(
    ["discovery", d.member, "topic", topic.id].join(":"),
    { title: topic.title, known: topic.known, cites: topic.cites },
    topic.rev,
  );

/** Quello che si è capito, con le fonti da cui viene. È lo stesso testo nella scheda dell'argomento e nel documento. */
export function Known({ d, topic, empty }: { d: Desk; topic: Topic; empty?: string }) {
  const t = useN();
  const pending = useKnownDraft(d, topic).dirty;
  const [editing, edit] = useState(pending);
  if (editing) return <KnownForm d={d} topic={topic} close={() => edit(false)} />;
  return (
    <>
      {topic.known ? (
        <div className="ds-read dn-text">{topic.known}</div>
      ) : (
        empty !== "" && <p>{empty ?? t("known.empty")}</p>
      )}
      <Cites d={d} cites={topic.cites} />
      {d.edit && (
        <button
          type="button"
          className="ds-link ds-fit"
          aria-label={t(topic.known ? "edit" : "known.write") + ": " + topic.title}
          onClick={() => edit(true)}
        >
          {t(topic.known ? "edit" : "known.write")}
        </button>
      )}
    </>
  );
}
