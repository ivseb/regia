import { useState } from "react";
import { Link } from "@tanstack/react-router";
import type { CensusApp, DocumentApp, DocumentView } from "../../api/discoveryDocumentApi";
import { tr, type Key } from "../../i18n/core";
import { critLabel } from "../../lib/criticality";
import { dataText } from "../ea/ApplicationData";
import { Cites } from "./Cites";
import type { Desk } from "./model";
import { useN, useSaveEntry } from "./notebook";
import { PaperAppForm } from "./PaperAppForm";
import { documentChange, usePaper } from "./requestDocument";
import { SaveError } from "./SaveError";

/** Che cosa sa Architettura di un'applicazione, in una riga per volta. */
function Known({ app }: { app: CensusApp }) {
  const t = usePaper();
  const facts = [
    app.criticality && t("app.criticality", { value: critLabel(app.criticality, app.criticality) }),
    app.data && t("app.data", { value: dataText({ data_classification: app.data }) }),
    app.exposure && tr(`ea.landscape.exposure.${app.exposure}` as Key),
    app.team && t("app.team", { value: app.team }),
  ].filter(Boolean);
  return (
    <>
      {app.summary && <p>{app.summary}</p>}
      {!!facts.length && <p>{facts.join(" · ")}</p>}
      {!!app.links.length && (
        <ul>
          {app.links.slice(0, 6).map((l, i) => (
            <li key={i}>
              {[l.source, l.name, l.target].join(" ")}
              {l.data && ` (${l.data})`}
            </li>
          ))}
        </ul>
      )}
      {!app.summary && !facts.length && !app.links.length && <p>{t("app.nothing")}</p>}
    </>
  );
}

function AppCard({ d, app, known }: { d: Desk; app: DocumentApp; known?: CensusApp }) {
  const t = usePaper();
  const n = useN();
  const save = useSaveEntry(d);
  const [editing, edit] = useState(false);
  if (editing) return <PaperAppForm d={d} app={app} close={() => edit(false)} />;
  return (
    <details className="ds-inset dn-app" data-testid="paper-app">
      <summary>
        <strong>{app.name}</strong> <span className="ds-pill">{t(`effect.${app.effect}`)}</span>
        {app.note && <span className="dn-note">{app.note}</span>}
      </summary>
      <div className="ds-stack dn-tight">
        <dl className="dn-facts">
          <dt>{t("app.fromCatalog")}</dt>
          <dd>{known ? <Known app={known} /> : <p>{t(app.id ? "app.hidden" : "app.unregistered")}</p>}</dd>
          {app.said && (
            <>
              <dt>{t("app.fromTexts")}</dt>
              <dd>{app.said}</dd>
            </>
          )}
          {app.differs && (
            <>
              <dt>{t("app.differs")}</dt>
              <dd>{app.differs}</dd>
            </>
          )}
          {known && (
            <>
              <dt>{t("app.fromCode")}</dt>
              <dd>
                {known.verdict
                  ? [t(`app.code.${known.verdict}`), known.code_note].filter(Boolean).join(" ")
                  : t(known.code ? "app.code.unread" : "app.code.none")}
              </dd>
            </>
          )}
        </dl>
        {app.by && <small>{t("by", { name: app.by })}</small>}
        <Cites d={d} cites={app.cites} />
        <div className="ds-flex">
          {known && (
            <Link to="/e/$key" params={{ key: known.key }} className="ds-link">
              {t("app.open")}
            </Link>
          )}
          {d.edit && (
            <>
              <button
                type="button"
                className="ds-link"
                aria-label={t("edit", { title: app.name })}
                onClick={() => edit(true)}
              >
                {n("edit")}
              </button>
              <button
                type="button"
                className="ds-link"
                aria-label={t("app.dropNamed", { name: app.name })}
                disabled={save.busy}
                onClick={() => save.mutate(documentChange("drop", { piece: app.piece }))}
              >
                {t("app.drop")}
              </button>
            </>
          )}
        </div>
        <SaveError error={save.error} />
      </div>
    </details>
  );
}

/** Le applicazioni che il lavoro tocca: quelle del catalogo con ciò che se ne sa già, e quelle che ancora non ci sono. */
export function PaperApps({ d, view, number }: { d: Desk; view: DocumentView; number: number }) {
  const t = usePaper();
  const [adding, add] = useState(false);
  const { apps } = view.document;
  if (!apps.length && !d.edit) return null;
  return (
    <section className="dn-part ds-stack dn-tight" id="paper-apps">
      <h2>
        {number}. {t("part.apps")}
      </h2>
      <p>{t(d.view.architecture ? "app.hint" : "app.off")}</p>
      {apps.map((a) => (
        <AppCard key={a.piece} d={d} app={a} known={a.id ? view.census[a.id] : undefined} />
      ))}
      {adding ? (
        <PaperAppForm d={d} close={() => add(false)} />
      ) : (
        d.edit && (
          <button type="button" className="ds-link ds-fit" onClick={() => add(true)}>
            {t("app.add")}
          </button>
        )
      )}
    </section>
  );
}
