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

/** Gli argomenti del gruppo con le scelte e le cose che servono. Senza AI sono loro il documento. */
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
        <p>{!d.edit ? t("reader") : hasPicture(d) ? p("documentEmpty") : t("start")}</p>
        {d.edit && (
          <button type="button" className="btn ds-fit" onClick={() => d.go("home")}>
            {tr("back.home")}
          </button>
        )}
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
