import type { SourceText } from "../../api/discoveryNotebookApi";
import type { Desk } from "./model";
import { EntryConflict } from "./EntryConflict";
import { useEntryDraft, useN, useSaveEntry } from "./notebook";
import { SaveError } from "./SaveError";

/** Il testo di una fonte, modificabile. Ogni salvataggio è una versione e le precedenti restano. */
export function SourceEditor({
  d,
  text,
  label,
  placeholder,
  saveLabel,
  titleOf,
  close,
}: {
  d: Desk;
  text: SourceText;
  label: string;
  placeholder?: string;
  saveLabel: string;
  titleOf?: (body: string) => string;
  close?: () => void;
}) {
  const t = useN();
  const save = useSaveEntry(d);
  const saved = text.body ?? "";
  const draft = useEntryDraft(["discovery", d.member, "source", text.id].join(":"), saved, text.version);
  const empty = !draft.value.trim() && text.kind !== "interview";
  return (
    <form
      className="ds-stack"
      onSubmit={(ev) => {
        ev.preventDefault();
        save.mutate(
          {
            action: "source",
            id: text.id,
            version: draft.base,
            kind: text.kind,
            title: titleOf?.(draft.value) ?? text.title,
            text: draft.value.trim(),
            private: text.private,
            consent: !text.private,
          },
          {
            onSuccess: (r) => {
              if (r.duplicate) return;
              draft.discard();
              close?.();
            },
          },
        );
      }}
    >
      <textarea
        className="field"
        rows={12}
        aria-label={label}
        placeholder={placeholder}
        maxLength={300000}
        value={draft.value}
        onChange={(ev) => draft.change(ev.target.value)}
      />
      {draft.stale && !save.busy ? (
        <EntryConflict text={saved} keep={draft.keep} take={draft.discard} />
      ) : (
        <SaveError error={save.error} />
      )}
      {save.data?.duplicate && <p role="alert">{t("note.duplicate")}</p>}
      <div className="ds-flex">
        <button className="btn btn-primary" disabled={save.busy || !draft.dirty || draft.stale || empty}>
          {saveLabel}
        </button>
        {(close || draft.dirty) && (
          <button
            type="button"
            className="btn"
            onClick={() => {
              draft.discard();
              close?.();
            }}
          >
            {t("cancel")}
          </button>
        )}
        {save.isSuccess && !draft.dirty && !save.data?.duplicate && <span role="status">{t("saved")}</span>}
      </div>
    </form>
  );
}
