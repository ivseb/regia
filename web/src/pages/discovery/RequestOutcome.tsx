import { useState } from "react";
import { useD, type Connection, type Desk } from "./model";
import { RequestTransfer } from "./RequestTransfer";

/** A che punto è la richiesta nata da una bozza, e il progetto che ne segue. */
export function RequestOutcome({ d, l }: { d: Desk; l: Connection }) {
  const t = useD(),
    [open, show] = useState(false),
    [project, set] = useState("");
  const approved = l.decision === "approved" || l.decision === "approved_with_conditions";
  const conditions = l.decisions?.[0]?.open;
  const allowed = !conditions && (approved || (!l.decision && (!!l.project || l.can_project)));
  const decision = l.decision === "approved" ? "approvedGate" : l.decision;
  const code = l.demand;
  const revised = l.decisions && l.decisions.length > 0 && l.decisions[0].version < l.version;
  return (
    <section className="ds-status ds-stack">
      <div className="ds-line">
        <a href={"/requests/" + encodeURIComponent(code)}>
          {code} · v{l.version}
        </a>
        <span className={"ds-pill " + (approved ? "ds-ok" : decision === "deferred" ? "ds-hold" : "")}>
          {revised ? t("fresh") : decision ? t(decision) : l.state}
        </span>
      </div>
      {decision && (
        <small>
          {t("status")} · {l.state}
        </small>
      )}
      {conditions && <strong className="ds-warn">{t("conditions")}</strong>}
      {l.changed && <span className="ds-warn">{t("changed")}</span>}
      {!!l.decisions?.length && (
        <details>
          <summary>{t("history")}</summary>
          {l.decisions.map((r, i) => (
            <div key={i}>
              v{r.version} · {t(r.decision === "approved" ? "approvedGate" : r.decision)}
              {!r.matches && " · " + t("review")}
            </div>
          ))}
        </details>
      )}
      {l.project && (
        <a href={"/projects/" + encodeURIComponent(l.project) + "/plan"}>
          {l.project} · {t("operational")}
        </a>
      )}
      {l.transferred ? (
        <strong className="text-ok">{t("transferred")}</strong>
      ) : (
        d.publish &&
        d.edit &&
        d.view.projects &&
        allowed &&
        !l.changed &&
        (!l.decisions?.length || (l.decisions[0].matches && l.decisions[0].version === l.version)) &&
        (!open ? (
          <button className="btn btn-primary ds-fit" onClick={() => show(true)}>
            {t(l.project ? "transfer" : "project")}
          </button>
        ) : l.project ? (
          <RequestTransfer d={d} l={l} close={() => show(false)} />
        ) : (
          <div className="ds-stack">
            {l.confidential ? (
              <p>{t("privateProject")}</p>
            ) : (
              <label>
                {t("destination")}
                <input className="field" value={project} onChange={(e) => set(e.target.value)} />
              </label>
            )}
            <div className="ds-flex">
              <button
                className="btn btn-primary"
                disabled={d.busy}
                onClick={() =>
                  d.save(
                    {
                      action: "project",
                      id: l.id,
                      version: l.version,
                      consent: true,
                      project: l.confidential ? "" : project,
                    },
                    () => show(false),
                  )
                }
              >
                {t("project")}
              </button>
              <button className="btn" onClick={() => show(false)}>
                {t("cancel")}
              </button>
            </div>
          </div>
        ))
      )}
    </section>
  );
}
