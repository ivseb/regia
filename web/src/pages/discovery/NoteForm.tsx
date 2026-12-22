import { useState } from "react";
import { writeDraft } from "../../lib/formDraft";
import type { Desk } from "./model";
import { useEntryDraft, useN, useSaveEntry } from "./notebook";
import { SaveError } from "./SaveError";
import { TopicSelect } from "./TopicSelect";
import { noteTitle } from "./today";

const noteKey = (d: Desk, topic: string) => ["discovery", d.member, d.view.space.id, "note", topic].join(":");
const blank = (topic: string) => ({ text: "", topic, private: false });

/** Prepara nel modulo una nota personale già scritta, per esempio un messaggio della chat. */
export function seedNote(d: Desk, text: string) {
  writeDraft(noteKey(d, ""), { value: { text, topic: "", private: true }, base: 0, origin: blank("") });
}

export function NoteForm({ d, topic = "", label }: { d: Desk; topic?: string; label: string }) {
  const t = useN();
  const save = useSaveEntry(d);
  const draft = useEntryDraft(noteKey(d, topic), blank(topic), 0);
  const [saved, setSaved] = useState<{ id: string; duplicate?: boolean }>();
  const v = draft.value;
  return (
    <form
      className="ds-stack"
      onSubmit={(ev) => {
        ev.preventDefault();
        save.mutate(
          {
            action: "source",
            kind: "note",
            title: noteTitle(v.text),
            text: v.text.trim(),
            private: v.private,
            consent: !v.private,
            notebook: { material: { topic_id: v.topic } },
          },
          {
            onSuccess: (r) => {
              setSaved(r);
              if (!r.duplicate) draft.discard();
            },
          },
        );
      }}
    >
      <textarea
        className="field"
        id="discovery-note"
        rows={topic ? 2 : 3}
        aria-label={label}
        placeholder={t("note.placeholder")}
        maxLength={300000}
        value={v.text}
        onChange={(ev) => {
          setSaved(undefined);
          draft.change({ ...v, text: ev.target.value });
        }}
      />
      {!!v.text.trim() && (
        <div className="ds-flex">
          {!topic && <TopicSelect d={d} value={v.topic} change={(id) => draft.change({ ...v, topic: id })} />}
          <label className="ds-check">
            <input
              type="checkbox"
              checked={v.private}
              onChange={(ev) => draft.change({ ...v, private: ev.target.checked })}
            />
            {t("onlyMe")}
          </label>
        </div>
      )}
      <SaveError error={save.error} />
      <div className="ds-flex">
        <button className="btn btn-primary" disabled={save.busy || !v.text.trim()}>
          {t("note.save")}
        </button>
        {saved && (
          <span role="status">
            {t(saved.duplicate ? "note.duplicate" : "note.saved")}{" "}
            <button type="button" className="ds-link" onClick={() => d.go("sources", saved.id)}>
              {t("note.open")}
            </button>
          </span>
        )}
      </div>
    </form>
  );
}
