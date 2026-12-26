import { useState } from "react";
import { AiMark } from "../../components/AiMark";
import type { Lookup } from "../../api/discoveryAssistantApi";
import { canLookInCode, isPaused, isWorking, useA, useFailure } from "./assistant";
import { LookupForm } from "./LookupForm";
import type { Desk } from "./model";
import { useN, useSaveEntry } from "./notebook";
import { useR } from "./reach";
import { withVerdict } from "./reachPath";
import { SaveError } from "./SaveError";

export function Outcome({ value }: { value: Lookup["outcome"] }) {
  const t = useA();
  if (!value || value === "reach") return null;
  const tone = value === "yes" ? "ds-ok" : value === "partial" ? "ds-warn" : "dn-dead";
  return <span className={"ds-pill " + tone}>{t(`code.outcome.${value}`)}</span>;
}

/** Quante applicazioni vanno cambiate, o a che punto è la ricerca se è in corso. */
function ReachCount({ lookup }: { lookup: Lookup }) {
  const t = useR();
  const apps = lookup.result.reach?.apps;
  if (!apps?.length) return null;
  if (lookup.state !== "done")
    return <>{t("progress", { seen: apps.filter((a) => a.verdict).length, count: apps.length })} </>;
  const count = withVerdict(apps, "change").length;
  return <span className={"ds-pill " + (count ? "ds-warn" : "ds-ok")}>{t("toChange", { count })}</span>;
}

/** Una domanda al codice: in corso, non riuscita, oppure con l'esito e la risposta da aprire. */
export function LookupLine({ d, lookup }: { d: Desk; lookup: Lookup }) {
  const t = useA();
  const tr = useN();
  const failure = useFailure();
  const save = useSaveEntry(d);
  if (lookup.state === "done")
    return (
      <button type="button" className="ds-trigger dn-row" onClick={() => d.go("sources", lookup.source_id)}>
        <span>
          <strong>{lookup.question}</strong>
          <small className="dn-clip">{lookup.result.answer}</small>
        </span>
        <Outcome value={lookup.outcome} />
        <ReachCount lookup={lookup} />
      </button>
    );
  return (
    <div className="dn-do" data-testid="discovery-lookup">
      <div>
        <strong>{lookup.question}</strong>
        {isWorking(lookup) ? (
          <p role="status">
            <AiMark busy={!isPaused(lookup)} /> <ReachCount lookup={lookup} />
            {isPaused(lookup)
              ? t("paused")
              : lookup.looking
                ? t("code.looking", { what: lookup.looking })
                : t("code.waiting")}
          </p>
        ) : (
          <p role="alert">{failure(lookup.error)}</p>
        )}
        <SaveError error={save.error} />
      </div>
      {d.edit && lookup.state === "failed" && (
        <div className="ds-flex">
          {canLookInCode(d) && (
            <button
              type="button"
              className="btn"
              disabled={save.busy}
              aria-label={t("retry") + ": " + lookup.question}
              onClick={() => save.mutate({ action: "lookup", id: lookup.id, consent: true })}
            >
              {t("retry")}
            </button>
          )}
          <button
            type="button"
            className="ds-link"
            disabled={save.busy}
            aria-label={tr("delete") + ": " + lookup.question}
            onClick={() => save.mutate({ action: "lookup_delete", id: lookup.id })}
          >
            {tr("delete")}
          </button>
        </div>
      )}
    </div>
  );
}

/** Se il prodotto fa già una cosa: le risposte trovate nel codice e una domanda nuova. */
export function TopicLookups({ d, topic }: { d: Desk; topic: string }) {
  const t = useA();
  const [asking, ask] = useState(false);
  const list = d.view.lookups.filter((l) => l.topic_id === topic);
  const can = canLookInCode(d);
  if (!list.length && !can) return null;
  return (
    <section className="ds-stack">
      <h3>{t("code")}</h3>
      {!!list.length && (
        <div>
          {list.map((l) => (
            <LookupLine key={l.id} d={d} lookup={l} />
          ))}
        </div>
      )}
      {asking ? (
        <LookupForm d={d} topic={topic} close={() => ask(false)} />
      ) : (
        can && (
          <button type="button" className="btn ds-fit" onClick={() => ask(true)}>
            <AiMark /> {t("code.ask")}
          </button>
        )
      )}
    </section>
  );
}
