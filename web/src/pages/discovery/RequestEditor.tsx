import { CitePicker } from "./Cites";
import { useDoc } from "./documentText";
import { EntryConflict } from "./EntryConflict";
import { proposalText, useD, type Desk, type Entry, type Proposal } from "./model";
import { useEntryDraft, useN, useSaveEntry } from "./notebook";
import { WorkEditor } from "./RequestWork";
import { SaveError } from "./SaveError";

const lines = (text: string) =>
  text
    .split("\n")
    .map((v) => v.trim())
    .filter(Boolean);

/** Il testo di una bozza. Ogni salvataggio è una versione nuova, da confermare di nuovo quando si manda. */
export function RequestEditor({ d, entry, close }: { d: Desk; entry: Entry; close: () => void }) {
  const t = useD();
  const tr = useDoc();
  const n = useN();
  const save = useSaveEntry(d);
  const saved = { content: entry.content, needed: (entry.content.requirements ?? []).join("\n") };
  const draft = useEntryDraft(["discovery", d.member, "request", entry.id].join(":"), saved, entry.version);
  const { content: c, needed } = draft.value;
  const change = (p: Partial<Proposal>) => draft.change({ needed, content: { ...c, ...p } });
  const leave = () => {
    draft.discard();
    close();
  };
  const store = () => {
    const content = { ...c, confirmed: false, requirements: lines(needed) };
    save.mutate(
      { action: "note", kind: "candidate", id: entry.id, version: draft.base, content },
      { onSuccess: leave },
    );
  };
  return (
    <form
      className="ds-stack"
      onSubmit={(ev) => {
        ev.preventDefault();
        store();
      }}
    >
      <label>
        {t("title")}
        <input
          className="field"
          required
          maxLength={160}
          value={c.title}
          onChange={(ev) => change({ title: ev.target.value })}
        />
      </label>
      <label>
        {tr("request.why")}
        <textarea
          className="field"
          required
          rows={8}
          maxLength={8000}
          value={c.body}
          onChange={(ev) => change({ body: ev.target.value })}
        />
      </label>
      <label>
        {tr("request.needs")}
        <textarea
          className="field"
          rows={5}
          value={needed}
          onChange={(ev) => draft.change({ content: c, needed: ev.target.value })}
        />
      </label>
      <details>
        <summary>{tr("request.more")}</summary>
        <div className="ds-stack">
          {(["criteria", "impacts", "estimate"] as const).map((k) => (
            <label key={k}>
              {t(k)}
              <textarea
                className="field"
                maxLength={k === "estimate" ? 500 : 1300}
                value={c[k] ?? ""}
                onChange={(ev) => change({ [k]: ev.target.value })}
              />
            </label>
          ))}
          <WorkEditor d={d} tasks={c.tasks ?? []} set={(tasks) => change({ tasks })} />
        </div>
      </details>
      <CitePicker d={d} value={c.evidence ?? []} change={(evidence) => change({ evidence })} />
      {draft.stale && !save.busy ? (
        <EntryConflict
          text={entry.content.title + "\n\n" + proposalText(entry.content)}
          keep={draft.keep}
          take={draft.discard}
        />
      ) : (
        <SaveError error={save.error} />
      )}
      <div className="ds-flex">
        <button className="btn btn-primary" disabled={save.busy || draft.stale || !c.title.trim() || !c.body.trim()}>
          {n("save")}
        </button>
        <button type="button" className="btn" onClick={leave}>
          {n("cancel")}
        </button>
      </div>
    </form>
  );
}
