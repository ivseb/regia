import { useState } from "react";
import { DocumentPage } from "./DocumentPage";
import type { Desk } from "./model";
import { PaperPage } from "./PaperPage";
import { hasPicture } from "./picture";
import { usePaper } from "./requestDocument";
import { Requests } from "./Requests";
import { WorkBelow } from "./Work";

/** Gli appunti del gruppo, sotto il documento: aperti finché il documento non c'è, o se si arriva a uno di loro. */
function Notes({ d, item }: { d: Desk; item?: string }) {
  const t = usePaper();
  const [open, show] = useState(!d.view.document.built || !!item);
  return (
    <details open={open} onToggle={(ev) => show(ev.currentTarget.open)} data-testid="discovery-notes">
      <summary>{t("notes")}</summary>
      <div className="ds-stack ds-gap">
        <p>{t("notesHint")}</p>
        <DocumentPage d={d} item={item} />
      </div>
    </details>
  );
}

/** La pagina «Documento»: ciò che va a chi decide, poi gli appunti e il lavoro del gruppo. */
export function Written({ d, item, noteKey }: { d: Desk; item?: string; noteKey: number }) {
  const { ai, document, topics } = d.view;
  const paper = (ai && hasPicture(d)) || !!document.state;
  return (
    <div className="ds-stack">
      {paper && <PaperPage d={d} />}
      {paper ? !!topics.length && <Notes key={item} d={d} item={item} /> : <DocumentPage d={d} item={item} />}
      <Requests d={d} />
      {hasPicture(d) && <WorkBelow key={noteKey} d={d} noteKey={noteKey} />}
    </div>
  );
}
