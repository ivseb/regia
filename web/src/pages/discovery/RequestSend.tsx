import { useState } from "react";
import { EntitySelect } from "../../components/select";
import { useMe } from "../../shell";
import { useDoc } from "./documentText";
import { useD, type Desk, type Entry } from "./model";
import { useN, useSaveEntry } from "./notebook";
import { useR } from "./reach";
import { reachesToSend, withVerdict } from "./reachPath";
import { usePaper } from "./requestDocument";
import { SaveError } from "./SaveError";

/** L'ultimo passo prima di Demand: chi chiede, chi la vedrà e il via a far uscire il testo dalla Discovery. */
export function RequestSend({ d, entry, close }: { d: Desk; entry: Entry; close: () => void }) {
  const t = useD();
  const tr = useDoc();
  const n = useN();
  const paper = usePaper();
  const save = useSaveEntry(d);
  const first = !d.view.links.some((l) => l.id === entry.id);
  const r = useR();
  const reaches = reachesToSend(d.view.lookups).slice(0, 3);
  const [reach, bring] = useState(reaches.slice(0, 1).map((l) => l.id));
  const home = useMe().data?.active_tenant?.owner_units?.mine ?? [];
  const [v, set] = useState({ unit: home.length === 1 ? home[0].id : "", sponsor: "", private: true, consent: false });
  return (
    <form
      className="ds-inset ds-stack"
      onSubmit={(ev) => {
        ev.preventDefault();
        save.mutate(
          { action: "publish", selected: [entry.id], version: entry.version, reach, ...v },
          { onSuccess: close },
        );
      }}
    >
      <h3>{tr(first ? "request.send" : "request.update")}</h3>
      <p>{entry.content.document ? paper("request.sendHint") : tr("request.sendHint")}</p>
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
      {!!reaches.length && (
        <div>
          {reaches.map((l) => (
            <label key={l.id} className="ds-check">
              <input
                type="checkbox"
                checked={reach.includes(l.id)}
                onChange={(ev) => bring(ev.target.checked ? [...reach, l.id] : reach.filter((id) => id !== l.id))}
              />
              {r("send", { count: withVerdict(l.result.reach!.apps, "change").length, question: l.question })}
            </label>
          ))}
          <small>{r("sendHint")}</small>
        </div>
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
