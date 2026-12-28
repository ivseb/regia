import { useState } from "react";
import { intentPatch, type Words } from "./intentPatch";
import { useD, type Desk } from "./model";
import { useSaveEntry } from "./notebook";
import { SaveError } from "./SaveError";

function IntentForm({ d, close }: { d: Desk; close: () => void }) {
  const t = useD();
  const save = useSaveEntry(d);
  const now = d.view.space;
  const [base] = useState<Words>({ title: now.title, goal: now.goal });
  const [words, set] = useState(base);
  return (
    <form
      className="ds-stack"
      onSubmit={(ev) => {
        ev.preventDefault();
        const patch = intentPatch(words, base, now);
        if (!patch.title && !patch.goal) return close();
        // Dopo un rifiuto la persona ha visto che il testo è cambiato: se insiste vale il suo.
        const seen = save.error ? now : base;
        save.mutate(
          { action: "intent", intent: { ...patch, was_title: seen.title, was_goal: seen.goal } },
          { onSuccess: close },
        );
      }}
    >
      <label>
        {t("title")}
        <input
          className="field"
          autoFocus
          required
          maxLength={160}
          value={words.title}
          onChange={(ev) => set({ ...words, title: ev.target.value })}
        />
      </label>
      <label>
        {t("problem")}
        <textarea
          className="field"
          rows={3}
          maxLength={2400}
          required={!!base.goal}
          value={words.goal}
          onChange={(ev) => set({ ...words, goal: ev.target.value })}
        />
      </label>
      <SaveError error={save.error} />
      <div className="ds-flex">
        <button className="btn btn-primary" disabled={save.busy || !words.title.trim()}>
          {t("save")}
        </button>
        <button type="button" className="btn" onClick={close}>
          {t("cancel")}
        </button>
      </div>
    </form>
  );
}

/** Nome e problema: si cambiano dove si leggono. Dice quando li ha proposti Regia, finché una persona non li fa suoi. */
export function Intent({ d }: { d: Desk }) {
  const t = useD();
  const save = useSaveEntry(d);
  const [editing, edit] = useState(false);
  const h = d.view.space;
  if (editing && d.edit) return <IntentForm d={d} close={() => edit(false)} />;
  const proposed = h.title_by === "ai" || h.goal_by === "ai";
  const waiting = h.naming && d.view.ai;
  return (
    <div className="ds-stack ds-intent" data-testid="discovery-intent">
      <div className="ds-flex">
        <h1>{h.title}</h1>
        {d.edit && (
          <button type="button" className="ds-link" aria-label={t("intentEdit")} onClick={() => edit(true)}>
            {t("change")}
          </button>
        )}
      </div>
      {h.goal && <p>{h.goal}</p>}
      {!h.goal && !waiting && d.edit && (
        <button type="button" className="ds-link ds-fit" onClick={() => edit(true)}>
          {t("goalMissing")}
        </button>
      )}
      {waiting && (
        <small role="status">{t(h.goal ? "naming" : d.view.sources.length ? "namingFiles" : "namingEmpty")}</small>
      )}
      {proposed && d.edit && (
        <div className="ds-flex">
          <span className="ds-pill">{t(h.goal_by === "ai" ? "proposedBoth" : "proposed")}</span>
          <button
            type="button"
            className="ds-link"
            disabled={save.busy}
            onClick={() =>
              save.mutate({
                action: "intent",
                intent: { ...intentPatch(h, h, h), was_title: h.title, was_goal: h.goal },
              })
            }
          >
            {t("keep")}
          </button>
        </div>
      )}
      <SaveError error={save.error} />
    </div>
  );
}
