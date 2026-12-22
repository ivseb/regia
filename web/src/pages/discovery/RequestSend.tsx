import { useState } from "react";
import { EntitySelect } from "../../components/select";
import { useDoc } from "./documentText";
import { useD, type Desk, type Entry } from "./model";
import { useN, useSaveEntry } from "./notebook";
import { SaveError } from "./SaveError";

/** L'ultimo passo prima di Demand: chi chiede, chi la vedrà e il via a far uscire il testo dalla Discovery. */
export function RequestSend({ d, entry, close }: { d: Desk; entry: Entry; close: () => void }) {
  const t = useD();
  const tr = useDoc();
  const n = useN();
  const save = useSaveEntry(d);
  const first = !d.view.links.some((l) => l.id === entry.id);
  const [v, set] = useState({ unit: "", sponsor: "", private: true, consent: false });
  return (
    <form
      className="ds-inset ds-stack"
      onSubmit={(ev) => {
        ev.preventDefault();
        save.mutate({ action: "publish", selected: [entry.id], version: entry.version, ...v }, { onSuccess: close });
      }}
    >
      <h3>{tr(first ? "request.send" : "request.update")}</h3>
      <p>{tr("request.sendHint")}</p>
      {first && (
        <>
          <div className="ds-pair">
            <label>
              {t("requestUnit")}
              <EntitySelect
                kind="unit"
                noneLabel={t("later")}
                value={v.unit}
                onChange={(unit) => set({ ...v, unit })}
              />
            </label>
            <label>
              {t("sponsor")}
              <EntitySelect
                kind="member"
                noneLabel={t("later")}
                value={v.sponsor}
                onChange={(sponsor) => set({ ...v, sponsor })}
              />
            </label>
          </div>
          <label className="ds-check">
            <input type="checkbox" checked={v.private} onChange={(ev) => set({ ...v, private: ev.target.checked })} />
            {tr("request.private")}
          </label>
        </>
      )}
      <label className="ds-check">
        <input type="checkbox" checked={v.consent} onChange={(ev) => set({ ...v, consent: ev.target.checked })} />
        {tr("request.consent")}
      </label>
      <SaveError error={save.error} />
      <div className="ds-flex">
        <button className="btn btn-primary" disabled={save.busy || !v.consent}>
          {tr(first ? "request.sendNow" : "request.updateNow")}
        </button>
        <button type="button" className="btn" onClick={close}>
          {n("cancel")}
        </button>
      </div>
    </form>
  );
}
