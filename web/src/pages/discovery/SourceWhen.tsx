import { useState } from "react";
import type { Material } from "../../api/discoveryNotebookApi";
import { fromLocalInput, toLocalInput } from "../../components/riskUi";
import type { Desk } from "./model";
import { materialChange, useN, useSaveEntry } from "./notebook";
import { SaveError } from "./SaveError";

/** Il giorno di cui parla un file: Regia lo propone dal nome, la persona lo corregge o lo toglie. */
export function SourceWhen({ d, material }: { d: Desk; material: Material }) {
  const t = useN();
  const save = useSaveEntry(d);
  const [editing, edit] = useState(false);
  const [day, set] = useState("");
  if (!editing)
    return (
      <button
        type="button"
        className="ds-link"
        onClick={() => {
          set(toLocalInput(material.held_at).slice(0, 10));
          edit(true);
        }}
      >
        {t(material.held_at ? "when.change" : "when.set")}
      </button>
    );
  return (
    <form
      className="ds-stack ds-inset"
      onSubmit={(ev) => {
        ev.preventDefault();
        // Mezzogiorno: il giorno resta lo stesso anche per chi legge da un altro fuso.
        const held_at = day ? (fromLocalInput(day + "T12:00") ?? null) : null;
        save.mutate(materialChange({ ...material, held_at }), { onSuccess: () => edit(false) });
      }}
    >
      <label>
        {t("when.label")}
        <input className="field ds-fit" type="date" value={day} onChange={(ev) => set(ev.target.value)} />
      </label>
      <small>{t("when.hint")}</small>
      <SaveError error={save.error} />
      <div className="ds-flex">
        <button className="btn btn-primary" disabled={save.busy}>
          {t("save")}
        </button>
        <button type="button" className="btn" onClick={() => edit(false)}>
          {t("cancel")}
        </button>
      </div>
    </form>
  );
}
