import { useState } from "react";
import { ErrorNote } from "../../components/ui";
import { fmtDateTime } from "../../i18n/format";
import { Cites } from "./Cites";
import { useDoc } from "./documentText";
import type { Desk, Entry } from "./model";
import { useN, useVersions } from "./notebook";
import { usePaper } from "./requestDocument";
import { RequestEditor } from "./RequestEditor";
import { RequestNew } from "./RequestNew";
import { RequestOutcome } from "./RequestOutcome";
import { RequestSend } from "./RequestSend";
import { RequestText } from "./RequestText";

function Versions({ d, entry }: { d: Desk; entry: Entry }) {
  const t = useN();
  const [open, show] = useState(false);
  const list = useVersions(d, entry.id, open);
  return (
    <details onToggle={(ev) => show(ev.currentTarget.open)}>
      <summary>{t("source.versions")}</summary>
      <ErrorNote error={list.error} />
      {list.data?.records.slice(1).map((v) => (
        <details key={v.version}>
          <summary>{[fmtDateTime(v.at), v.name].join(" · ")}</summary>
          <h3>{v.content.title}</h3>
          <RequestText c={v.content} />
        </details>
      ))}
    </details>
  );
}

/** Una bozza di richiesta: si rilegge, si corregge e si manda in Demand, poi se ne segue l'esito. */
export function RequestPage({ d, entry }: { d: Desk; entry: Entry }) {
  const t = useDoc();
  const tr = useN();
  const paper = usePaper();
  const [mode, setMode] = useState<"" | "edit" | "send">("");
  const link = d.view.links.find((l) => l.id === entry.id);
  const c = entry.content;
  const editable = d.edit && !link?.project && (!c.confirmed || d.publish);
  const sendable = d.edit && (!link || (!link.locked && entry.version > link.version));
  const behind = !!link && sendable;
  const canSend = sendable && d.publish && d.view.demand;
  const correct = () => (c.document ? d.go("document") : setMode("edit"));
  const close = () => setMode("");
  return (
    <div className="ds-stack dn-page">
      <button type="button" className="ds-link ds-fit" onClick={() => d.go("document")}>
        ← {t("back")}
      </button>
      <div>
        <h2>{c.title}</h2>
        <small>
          {[
            behind ? paper("request.behind") : t(link ? "request.sent" : "request.draft"),
            entry.name,
            fmtDateTime(entry.at),
          ].join(" · ")}
        </small>
      </div>
      {link && <RequestOutcome d={d} l={link} />}
      {mode === "edit" ? (
        <RequestEditor d={d} entry={entry} close={close} />
      ) : canSend && !link ? (
        <RequestNew key={entry.version} d={d} entry={entry} correct={correct} />
      ) : (
        <>
          <RequestText c={c} />
          <Cites d={d} cites={c.evidence ?? []} />
          {mode === "send" ? (
            <RequestSend d={d} entry={entry} close={close} />
          ) : (
            <div className="ds-flex">
              {canSend && (
                <button type="button" className="btn btn-primary" onClick={() => setMode("send")}>
                  {t("request.update")}
                </button>
              )}
              {editable && (
                <button type="button" className="btn" onClick={correct}>
                  {c.document ? paper("request.correct") : tr("edit")}
                </button>
              )}
            </div>
          )}
          {sendable && !canSend && <p>{t(d.publish ? "request.noDemand" : "request.noPublish")}</p>}
        </>
      )}
      {mode !== "edit" && entry.version > 1 && <Versions d={d} entry={entry} />}
    </div>
  );
}
