import { useState } from "react";
import type { DocumentView } from "../../api/discoveryDocumentApi";
import { ErrorNote, Loading } from "../../components/ui";
import { fmtRelative } from "../../i18n/format";
import { AskAi } from "./AskAi";
import { isWorking } from "./assistant";
import type { Desk } from "./model";
import { useN, useSaveEntry } from "./notebook";
import { PaperApps } from "./PaperApps";
import { PaperEditor } from "./PaperEditor";
import { PaperPart } from "./PaperPart";
import { paperRequest, PaperRequest } from "./PaperRequest";
import { PaperStatus } from "./PaperStatus";
import { openChoices, splitParts } from "./paperGrid";
import { documentChange, partTitle, usePaper, useRequestDocument } from "./requestDocument";
import { SaveError } from "./SaveError";

function Download({ d, view }: { d: Desk; view: DocumentView }) {
  const t = usePaper();
  const [error, fail] = useState<unknown>();
  const [busy, run] = useState(false);
  async function download() {
    run(true);
    fail(undefined);
    try {
      const [{ downloadFile }, { paperArticle }] = await Promise.all([
        import("../../lib/documentFile"),
        import("./paperExport"),
      ]);
      const { parts } = view.document;
      const title = (key: string) =>
        partTitle(
          t,
          parts.find((p) => p.key === key)!,
        );
      await downloadFile(paperArticle(d, view, t, title), "docx", {
        title: d.view.space.title,
        company: "Regia",
        stamp: new Date().toLocaleDateString(),
        source: location.href,
      });
    } catch (x) {
      fail(x);
    } finally {
      run(false);
    }
  }
  return (
    <>
      <button type="button" className="btn" disabled={busy} onClick={() => void download()}>
        {t("download")}
      </button>
      <ErrorNote error={error} />
    </>
  );
}

/** Il passo dopo: preparare la richiesta, riportarci ciò che è cambiato, o vederla se non si tocca più. */
function Next({ d, ask }: { d: Desk; ask: () => void }) {
  const t = usePaper();
  const save = useSaveEntry(d);
  const { draft, link } = paperRequest(d);
  if (draft && (link?.locked || !d.edit))
    return (
      <button type="button" className="btn" onClick={() => d.go("requests", draft.id)}>
        {t("request.see")}
      </button>
    );
  if (!d.edit) return null;
  return (
    <>
      <button
        type="button"
        className="btn btn-primary"
        disabled={save.busy}
        onClick={() =>
          draft ? save.mutate(documentChange("request"), { onSuccess: (r) => d.go("requests", r.id) }) : ask()
        }
      >
        {t(draft ? "request.update" : "request.go")}
      </button>
      <SaveError error={save.error} />
    </>
  );
}

function Removed({ d, view }: { d: Desk; view: DocumentView }) {
  const t = usePaper();
  const save = useSaveEntry(d);
  const { removed } = view.document;
  if (!removed.length || !d.edit) return null;
  return (
    <details>
      <summary>{t("removed", { count: removed.length })}</summary>
      {removed.map((r) => {
        const name = r.name || partTitle(t, { key: r.piece.replace(/^part:/, "") });
        return (
          <div key={r.piece} className="ds-line">
            <span>{t("removed.by", { name, by: r.by })}</span>
            <button
              type="button"
              className="ds-link"
              disabled={save.busy}
              aria-label={t("restoreNamed", { name })}
              onClick={() => save.mutate(documentChange("restore", { piece: r.piece }))}
            >
              {t("restore")}
            </button>
          </div>
        );
      })}
      <SaveError error={save.error} />
    </details>
  );
}

/** Il documento della richiesta: si legge qui, si corregge parte per parte, si scarica e diventa una richiesta. */
export function PaperPage({ d }: { d: Desk }) {
  const t = usePaper();
  const n = useN();
  const query = useRequestDocument(d);
  const save = useSaveEntry(d);
  const { document } = d.view;
  const [asking, ask] = useState(false);
  const [adding, add] = useState(false);
  const view = query.data;
  if (!view) return query.error ? <ErrorNote error={query.error} /> : <Loading />;
  const { parts, apps, built, sources, gone } = view.document;
  const { first, rest } = splitParts(parts);
  const hasApps = !!apps.length || d.edit;
  const index = [
    ...first.map((p) => ({ id: p.key, title: partTitle(t, p) })),
    ...(hasApps ? [{ id: "apps", title: t("part.apps") }] : []),
    ...rest.map((p) => ({ id: p.key, title: partTitle(t, p) })),
  ];
  const at = (id: string) => index.findIndex((x) => x.id === id) + 1;
  const choices = openChoices(parts);
  if (!parts.length) return <PaperStatus d={d} view={view} />;
  return (
    <div className="dn-document" data-testid="discovery-paper">
      <nav className="dn-toc" aria-label={t("index")}>
        {index.map((x) => (
          <button
            type="button"
            key={x.id}
            className="ds-link"
            onClick={() => window.document.getElementById("paper-" + x.id)?.scrollIntoView({ block: "start" })}
          >
            {x.title}
          </button>
        ))}
      </nav>
      <div className="ds-stack dn-page">
        <div className="ds-line">
          <p>
            {built && !gone && t("built", { when: fmtRelative(built), count: sources })}{" "}
            {choices > 0 && <span className="ds-pill ds-warn">{t("open", { count: choices })}</span>}
          </p>
          <div className="ds-flex">
            {d.edit && d.view.ai && !document.stale && !gone && !isWorking(document) && document.state !== "failed" && (
              <AskAi
                d={d}
                label={t("rewrite")}
                disabled={save.busy}
                run={() => save.mutate({ action: "document", consent: true })}
              />
            )}
            <Download d={d} view={view} />
            <Next d={d} ask={() => ask(!asking)} />
          </div>
        </div>
        <SaveError error={save.error} />
        {asking && <PaperRequest d={d} close={() => ask(false)} />}
        <PaperStatus d={d} view={view} />
        {first.map((p) => (
          <PaperPart key={p.key} d={d} part={p} number={at(p.key)} />
        ))}
        {hasApps && <PaperApps d={d} view={view} number={at("apps")} />}
        {rest.map((p) => (
          <PaperPart key={p.key} d={d} part={p} number={at(p.key)} />
        ))}
        {adding ? (
          <PaperEditor d={d} close={() => add(false)} />
        ) : (
          d.edit && (
            <button type="button" className="ds-link ds-fit" onClick={() => add(true)}>
              {t("addPart")}
            </button>
          )
        )}
        <Removed d={d} view={view} />
        {query.error && <p role="alert">{n("conflict.retry")}</p>}
      </div>
    </div>
  );
}
