import { useState } from "react";
import type { Lead } from "../../api/discoveryNotebookApi";
import type { Desk } from "./model";
import { ConfirmButton } from "./ConfirmButton";
import { EntryConflict } from "./EntryConflict";
import { KindSelect } from "./LeadForm";
import { leadChange, useEntryDraft, useN, useSaveEntry } from "./notebook";
import { SaveError } from "./SaveError";

const fields = (l: Lead) => ({ title: l.title, kind: l.kind, note: l.note, suggested_by: l.suggested_by });

export function LeadEditor({ d, lead, close }: { d: Desk; lead: Lead; close: () => void }) {
  const t = useN();
  const save = useSaveEntry(d);
  const [removed, remove] = useState(false);
  const draft = useEntryDraft(["discovery", d.member, "lead", lead.id].join(":"), fields(lead), lead.rev);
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
        // Un'ipotesi non confermata che diventa una persona o un documento torna una cosa da fare.
        const state = lead.state === "unconfirmed" && v.kind !== "idea" ? "todo" : lead.state;
        save.mutate(leadChange({ ...lead, ...v, state, rev: draft.base }), { onSuccess: leave });
      }}
    >
      <label>
        {t("lead.title")}
        <input
          className="field"
          value={v.title}
          maxLength={240}
          required
          onChange={(ev) => draft.change({ ...v, title: ev.target.value })}
        />
      </label>
      <div className="ds-pair">
        <KindSelect value={v.kind} change={(kind) => draft.change({ ...v, kind })} />
        <input
          className="field"
          aria-label={t("lead.suggestedBy")}
          placeholder={t("lead.suggestedBy")}
          value={v.suggested_by}
          maxLength={160}
          onChange={(ev) => draft.change({ ...v, suggested_by: ev.target.value })}
        />
      </div>
      <label>
        {t("lead.note")}
        <textarea
          className="field"
          rows={3}
          value={v.note}
          maxLength={4000}
          onChange={(ev) => draft.change({ ...v, note: ev.target.value })}
        />
      </label>
      {draft.stale && !save.busy && (
        <EntryConflict
          text={[lead.title, lead.note].filter(Boolean).join("\n")}
          keep={draft.keep}
          take={draft.discard}
        />
      )}
      {!draft.stale && !removed && <SaveError error={save.error} />}
      <div className="ds-flex">
        <button className="btn btn-primary" disabled={save.busy || draft.stale || !v.title.trim()}>
          {t("save")}
        </button>
        <button type="button" className="btn" onClick={leave}>
          {t("cancel")}
        </button>
        <ConfirmButton
          label={t("delete")}
          question={t("lead.delete")}
          busy={save.busy}
          confirm={() => {
            remove(true);
            save.mutate(
              { action: "lead_delete", notebook: { lead: { id: lead.id, rev: lead.rev } } },
              { onError: () => remove(false) },
            );
          }}
        />
      </div>
    </form>
  );
}
