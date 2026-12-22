import { useState } from "react";
import type { Need } from "../../api/discoveryNotebookApi";
import { ConfirmButton } from "./ConfirmButton";
import { useDoc } from "./documentText";
import type { Desk } from "./model";
import { needChange, useN, useSaveEntry } from "./notebook";
import { SaveError } from "./SaveError";

export function NeedForm({ d, topic, need, close }: { d: Desk; topic: string; need?: Need; close: () => void }) {
  const t = useDoc();
  const tr = useN();
  const save = useSaveEntry(d);
  const [v, set] = useState({ text: need?.text ?? "", note: need?.note ?? "" });
  return (
    <form
      className="ds-inset ds-stack"
      onSubmit={(ev) => {
        ev.preventDefault();
        save.mutate(needChange({ id: need?.id, rev: need?.rev ?? 0, topic_id: topic, ...v }), { onSuccess: close });
      }}
    >
      <label>
        {t("need.text")}
        <textarea
          className="field"
          rows={2}
          autoFocus
          maxLength={500}
          placeholder={t("need.placeholder")}
          value={v.text}
          onChange={(ev) => set({ ...v, text: ev.target.value })}
        />
      </label>
      <label>
        {t("need.note")}
        <input
          className="field"
          maxLength={1000}
          placeholder={t("need.notePlaceholder")}
          value={v.note}
          onChange={(ev) => set({ ...v, note: ev.target.value })}
        />
      </label>
      <SaveError error={save.error} />
      <div className="ds-flex">
        <button className="btn btn-primary" disabled={save.busy || !v.text.trim()}>
          {tr("save")}
        </button>
        <button type="button" className="btn" onClick={close}>
          {tr("cancel")}
        </button>
        {need && (
          <ConfirmButton
            label={tr("delete")}
            question={t("need.delete")}
            busy={save.busy}
            confirm={() =>
              save.mutate(
                { action: "need_delete", notebook: { need: { id: need.id, rev: need.rev } } },
                { onSuccess: close },
              )
            }
          />
        )}
      </div>
    </form>
  );
}

export type Picking = { chosen: string[]; toggle: (id: string) => void };

/** Le bozze e le richieste nate da una cosa che serve. */
function Born({ d, need }: { d: Desk; need: Need }) {
  const t = useDoc();
  const drafts = d.view.records.filter((r) => r.content.needs?.includes(need.id));
  return drafts.map((r) => (
    <button key={r.id} type="button" className="ds-link" onClick={() => d.go("requests", r.id)}>
      {d.view.links.find((l) => l.id === r.id)?.demand || t("need.draft")}
    </button>
  ));
}

/** Che cosa serve, scritto a mano sotto ciò che si è capito. Da qui si scelgono le voci di una richiesta. */
export function NeedList({
  d,
  topic,
  needs,
  first,
  pick,
}: {
  d: Desk;
  topic: string;
  needs: Need[];
  first: number;
  pick?: Picking;
}) {
  const t = useDoc();
  const tr = useN();
  const [editing, edit] = useState("");
  const close = () => edit("");
  if (!needs.length) return null;
  return (
    <>
      <h3>{t("needs")}</h3>
      <ol className="dn-needs">
        {needs.map((x, i) => (
          <li key={x.id} data-testid="discovery-need">
            {pick ? (
              <input
                type="checkbox"
                aria-label={t("need.pick", { text: x.text })}
                checked={pick.chosen.includes(x.id)}
                disabled={!pick.chosen.includes(x.id) && pick.chosen.length >= 15}
                onChange={() => pick.toggle(x.id)}
              />
            ) : (
              <b>{first + i}</b>
            )}
            {editing === x.id ? (
              <NeedForm d={d} topic={topic} need={x} close={close} />
            ) : (
              <div className="ds-line">
                <div>
                  {x.text}
                  {x.note && <small>{x.note}</small>}
                </div>
                <div className="ds-flex">
                  <Born d={d} need={x} />
                  {d.edit && !pick && (
                    <button
                      type="button"
                      className="ds-link"
                      aria-label={tr("edit") + ": " + x.text}
                      onClick={() => edit(x.id)}
                    >
                      {tr("edit")}
                    </button>
                  )}
                </div>
              </div>
            )}
          </li>
        ))}
      </ol>
    </>
  );
}
