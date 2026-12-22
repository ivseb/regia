import { useState } from "react";
import type { Material } from "../../api/discoveryNotebookApi";
import { useDoc } from "./documentText";
import type { Desk } from "./model";
import { materialChange, useN, useSaveEntry } from "./notebook";
import { SaveError } from "./SaveError";

/** Da che parte dell'azienda viene una fonte. Si cambia dove si legge la fonte. */
export function AreaField({ d, material }: { d: Desk; material: Material }) {
  const t = useDoc();
  const tr = useN();
  const save = useSaveEntry(d);
  const [value, set] = useState(material.area);
  return (
    <form
      onSubmit={(ev) => {
        ev.preventDefault();
        save.mutate(materialChange({ ...material, area: value.trim() }));
      }}
    >
      <label>
        {t("area")}
        <span className="dn-line">
          <input
            className="field"
            maxLength={160}
            placeholder={t("area.placeholder")}
            value={value}
            onChange={(ev) => set(ev.target.value)}
          />
          {value.trim() !== material.area && (
            <button className="btn" disabled={save.busy}>
              {tr("save")}
            </button>
          )}
        </span>
      </label>
      <SaveError error={save.error} />
    </form>
  );
}
