import { useState } from "react";
import { ErrorNote } from "../../components/ui";
import { Cites } from "./Cites";
import type { Desk, Entry } from "./model";
import { useNewRequest } from "./newRequest";
import { useSaveEntry } from "./notebook";
import { useRq } from "./requestDocument";
import { RequestFacts } from "./RequestFacts";
import { RequestReaches, useReaches } from "./RequestReaches";
import { RequestText } from "./RequestText";
import { SaveError } from "./SaveError";

/** Una bozza che sta per diventare una richiesta: i dati, il testo e l'invio stanno in una pagina sola. */
export function RequestNew({ d, entry, correct }: { d: Desk; entry: Entry; correct: () => void }) {
  const t = useRq();
  const r = useNewRequest(d, entry);
  const save = useSaveEntry(d);
  const reaches = useReaches(d);
  const [closed, restrict] = useState(false);
  const [consent, accept] = useState(false);
  return (
    <form
      className="ds-stack"
      data-testid="request-new"
      onSubmit={(ev) => {
        ev.preventDefault();
        save.mutate({
          action: "publish",
          selected: [entry.id],
          version: entry.version,
          reach: reaches.chosen,
          private: closed,
          consent,
          ...r.payload(),
        });
      }}
    >
      <p>{t("intro")}</p>
      <ErrorNote error={r.error} />
      <RequestFacts r={r} />
      <section className="ds-stack" aria-labelledby="request-texts">
        <div className="ds-line">
          <h3 id="request-texts">{t("texts")}</h3>
          <button type="button" className="ds-link" onClick={correct}>
            {t(entry.content.document ? "correctPaper" : "correct")}
          </button>
        </div>
        <RequestText c={entry.content} />
        <Cites d={d} cites={entry.content.evidence ?? []} />
      </section>
      <section className="ds-inset ds-stack" aria-labelledby="request-go">
        <h3 id="request-go">{t("send")}</h3>
        <label className="ds-check">
          <input type="checkbox" checked={closed} onChange={(ev) => restrict(ev.target.checked)} />
          <span>
            {t("private")}
            <small>{t("privateHint")}</small>
          </span>
        </label>
        <RequestReaches {...reaches} />
        <label className="ds-check">
          <input type="checkbox" checked={consent} onChange={(ev) => accept(ev.target.checked)} />
          <span>
            {t("consent")}
            <small>{t("consentHint")}</small>
          </span>
        </label>
        <SaveError error={save.error} />
        <div className="ds-flex">
          <button className="btn btn-primary" disabled={save.busy || !consent || !r.ready || r.reading}>
            {t("create")}
          </button>
          <span role="status">{t("count", { count: r.missing })}</span>
        </div>
        <small>{t("after")}</small>
      </section>
    </form>
  );
}
