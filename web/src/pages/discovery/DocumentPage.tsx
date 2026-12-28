import { useEffect, useState } from "react";
import { ErrorNote } from "../../components/ui";
import { useCiteName } from "./Cites";
import { documentArticle } from "./documentExport";
import { DocumentTopic } from "./DocumentTopic";
import { useDoc } from "./documentText";
import type { Desk } from "./model";
import { useN, useSaveEntry } from "./notebook";
import { hasPicture, useP } from "./picture";
import { SaveError } from "./SaveError";
import { documentRows, draftFrom, type Row } from "./today";

function Download({ d, rows }: { d: Desk; rows: Row[] }) {
  const t = useDoc();
  const cite = useCiteName(d);
  const [error, fail] = useState<unknown>();
  const [busy, run] = useState(false);
  async function download() {
    run(true);
    fail(undefined);
    try {
      const { downloadFile } = await import("../../lib/documentFile");
      const { title } = d.view.space;
      await downloadFile(documentArticle(d, rows, t, cite), "docx", {
        title,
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

function Requests({ d }: { d: Desk }) {
  const t = useDoc();
  const { records, links } = d.view;
  if (!records.length) return null;
  return (
    <section className="ds-stack" data-testid="discovery-requests">
      <h2>{t("requests")}</h2>
      <div>
        {records.map((r) => {
          const link = links.find((l) => l.id === r.id);
          return (
            <button type="button" key={r.id} className="ds-trigger dn-row" onClick={() => d.go("requests", r.id)}>
              <strong>{r.content.title}</strong>
              <span className={"ds-pill " + (link ? "ds-ok" : "ds-warn")}>
                {link?.demand ? [link.demand, link.state].join(" · ") : t(link ? "request.sent" : "request.draft")}
              </span>
            </button>
          );
        })}
      </div>
    </section>
  );
}

/** Il risultato della Discovery: una pagina sola, che si legge dal primo giorno e su cui si scrive. */
export function DocumentPage({ d, item }: { d: Desk; item?: string }) {
  const t = useDoc();
  const tr = useN();
  const p = useP();
  const save = useSaveEntry(d);
  const [chosen, choose] = useState<string[]>();
  const { topics, needs, space } = d.view;
  const rows = documentRows(topics, needs);
  const jump = (id: string) => document.getElementById("part-" + id)?.scrollIntoView({ block: "start" });
  useEffect(() => {
    if (item) jump(item);
  }, [item]);
  if (!rows.length)
    return (
      <div className="ds-stack">
        <p>{hasPicture(d) ? p("documentEmpty") : t("start")}</p>
        {d.edit && (
          <button type="button" className="btn ds-fit" onClick={() => d.go("home")}>
            {tr("back.home")}
          </button>
        )}
        <Requests d={d} />
      </div>
    );
  const picked = needs.filter((x) => chosen?.includes(x.id));
  const create = () =>
    save.mutate(
      { action: "note", kind: "candidate", content: draftFrom(topics, picked, space.goal) },
      { onSuccess: (r) => d.go("requests", r.id) },
    );
  const toggle = (id: string) => choose((old = []) => (old.includes(id) ? old.filter((x) => x !== id) : [...old, id]));
  return (
    <div className="dn-document">
      {rows.length > 2 && (
        <nav className="dn-toc" aria-label={t("index")}>
          {rows.map(({ topic }) => (
            <button type="button" key={topic.id} className="ds-link" onClick={() => jump(topic.id)}>
              {topic.title}
            </button>
          ))}
        </nav>
      )}
      <div className="ds-stack dn-page">
        <div className="ds-flex">
          {d.edit && !!needs.length && (
            <button
              type="button"
              className={chosen ? "btn" : "btn btn-primary"}
              aria-pressed={!!chosen}
              onClick={() => choose(chosen ? undefined : [])}
            >
              {t(chosen ? "pick.stop" : "pick")}
            </button>
          )}
          <Download d={d} rows={rows} />
        </div>
        {d.edit && !needs.length && <p>{t("pick.how")}</p>}
        {rows.map((row) => (
          <DocumentTopic key={row.topic.id} d={d} row={row} pick={chosen && { chosen, toggle }} />
        ))}
        <Requests d={d} />
        {chosen && (
          <div className="dn-bar" role="status">
            <span>{t("pick.count", { count: picked.length })}</span>
            <button type="button" className="btn btn-primary" disabled={!picked.length || save.busy} onClick={create}>
              {t("pick.create")}
            </button>
            <SaveError error={save.error} />
          </div>
        )}
      </div>
    </div>
  );
}
