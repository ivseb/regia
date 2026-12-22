import { useState } from "react";
import type { Decision } from "../../api/discoveryNotebookApi";
import { fmtDate } from "../../i18n/format";
import { Cites } from "./Cites";
import { ConfirmButton } from "./ConfirmButton";
import { DecisionForm } from "./DecisionForm";
import { useDoc } from "./documentText";
import type { Desk } from "./model";
import { decisionChange, useN, useSaveEntry } from "./notebook";
import { SaveError } from "./SaveError";

/** Una scelta: aperta, con le idee a confronto, oppure presa, con chi l'ha presa e le idee lasciate. */
export function DecisionBox({ d, decision }: { d: Desk; decision: Decision }) {
  const t = useDoc();
  const tr = useN();
  const save = useSaveEntry(d);
  const [editing, edit] = useState(false);
  const { chosen, options } = decision;
  if (editing) return <DecisionForm d={d} topic={decision.topic_id} decision={decision} close={() => edit(false)} />;
  const choose = (value: number | null) => save.mutate(decisionChange({ ...decision, chosen: value }));
  const option = (i: number) => (
    <div>
      <strong>{options[i].text}</strong>
      {options[i].who && <small>{t("decision.asked", { who: options[i].who })}</small>}
      <Cites d={d} cites={options[i].cites} />
    </div>
  );
  const tools = d.edit && (
    <div className="ds-flex">
      {chosen !== null && (
        <button type="button" className="ds-link" disabled={save.busy} onClick={() => choose(null)}>
          {tr("lead.reopen")}
        </button>
      )}
      <button
        type="button"
        className="ds-link"
        aria-label={tr("edit") + ": " + decision.question}
        onClick={() => edit(true)}
      >
        {tr("edit")}
      </button>
      <ConfirmButton
        label={tr("delete")}
        question={t("decision.delete")}
        busy={save.busy}
        confirm={() =>
          save.mutate({ action: "decision_delete", notebook: { decision: { id: decision.id, rev: decision.rev } } })
        }
      />
    </div>
  );
  return (
    <div className="ds-inset ds-stack dn-tight" data-testid="discovery-decision">
      {chosen === null ? (
        <>
          <h3>{t("decision.open", { question: decision.question })}</h3>
          {options.map((o, i) => (
            <div className="dn-do" key={i}>
              {option(i)}
              {d.edit && (
                <button
                  type="button"
                  className="btn"
                  disabled={save.busy}
                  aria-label={t("decision.choose") + ": " + o.text}
                  onClick={() => choose(i)}
                >
                  {t("decision.choose")}
                </button>
              )}
            </div>
          ))}
        </>
      ) : (
        <>
          <h3>{decision.question}</h3>
          <div>
            <span className="ds-ok">{t("decision.done")}</span> <strong>{options[chosen].text}</strong>
            <small>{[decision.decided_by, fmtDate(decision.decided_at!)].join(" · ")}</small>
            <Cites d={d} cites={options[chosen].cites} />
          </div>
          <details>
            <summary>{t("decision.others")}</summary>
            {options.map((_, i) => i !== chosen && <div key={i}>{option(i)}</div>)}
          </details>
        </>
      )}
      {tools}
      <SaveError error={save.error} />
    </div>
  );
}
