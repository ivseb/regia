import { useState } from "react";
import { useDoc } from "./documentText";
import type { Desk, Entry } from "./model";
import { useN, useSaveEntry } from "./notebook";
import { usePaper, useRq } from "./requestDocument";
import { RequestReaches, useReaches } from "./RequestReaches";
import { SaveError } from "./SaveError";

/** Riporta nella richiesta che c'è già il testo nuovo: i dati si cambiano sulla richiesta. */
export function RequestSend({ d, entry, close }: { d: Desk; entry: Entry; close: () => void }) {
  const tr = useDoc();
  const n = useN();
  const paper = usePaper();
  const t = useRq();
  const save = useSaveEntry(d);
  const reaches = useReaches(d);
  const [consent, accept] = useState(false);
  return (
    <form
      className="ds-inset ds-stack"
      onSubmit={(ev) => {
        ev.preventDefault();
        save.mutate(
          { action: "publish", selected: [entry.id], version: entry.version, reach: reaches.chosen, consent },
          { onSuccess: close },
        );
      }}
    >
      <h3>{tr("request.update")}</h3>
      <p>{entry.content.document ? paper("request.sendHint") : tr("request.sendHint")}</p>
      <RequestReaches {...reaches} />
      <label className="ds-check">
        <input type="checkbox" checked={consent} onChange={(ev) => accept(ev.target.checked)} />
        {t("consent")}
      </label>
      <SaveError error={save.error} />
      <div className="ds-flex">
        <button className="btn btn-primary" disabled={save.busy || !consent}>
          {tr("request.updateNow")}
        </button>
        <button type="button" className="btn" onClick={close}>
          {n("cancel")}
        </button>
      </div>
    </form>
  );
}
