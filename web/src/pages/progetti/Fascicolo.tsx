// Fascicolo del progetto e stampa di un documento (PDF dal browser, come la stampa delle pagine di Knowledge): il
// contenuto va in #print-root, fuori dall'app; print.css nasconde il resto e usa il tema chiaro. Il fascicolo raccoglie
// tutti i documenti richiesti dal piano documentale con stato, versione che vale, chi ha approvato, quando e l'impronta
// (sha256 del testo), poi i testi; il documento ha la sua intestazione con gli stessi dati.
import { useEffect, useState, type ReactNode } from "react";
import { createPortal } from "react-dom";
import { Link, useParams } from "@tanstack/react-router";
import { useQuery } from "@tanstack/react-query";
import { PageMarkdown } from "../../kbMarkdown";
import { PageHeader } from "../../shell";
import { ErrorNote, Loading } from "../../ui";
import { fmtDate } from "../../i18n/format";
import { useT } from "../../i18n/react";
import { pianodocApi, type PlanDoc } from "../../pianodocApi";
import { DownloadDialog } from "../KnowledgeTransfer";
import type { FileKind } from "../../documentFile";
import "../../print.css";

function FileActions({ choose }: { choose: (kind: "print" | FileKind) => void }) {
  const t = useT();
  return (
    <>
      <button className="btn btn-primary touch-44" onClick={() => choose("pdf")}>
        {t("knowledge.file.pdf")}
      </button>
      <button className="btn touch-44" onClick={() => choose("docx")}>
        {t("knowledge.file.docx")}
      </button>
      <button className="btn touch-44" onClick={() => choose("print")}>
        {t("pianodoc.dossier.print")}
      </button>
    </>
  );
}

function Output({
  kind,
  title,
  stamp,
  onDone,
  children,
}: {
  kind: FileKind | "print";
  title: string;
  stamp: string;
  onDone: () => void;
  children: ReactNode;
}) {
  if (kind === "print")
    return (
      <PrintPortal title={title} onDone={onDone}>
        {children}
      </PrintPortal>
    );
  return (
    <DownloadDialog kind={kind} title={title} stamp={stamp} source={location.href} onClose={onDone}>
      {children}
    </DownloadDialog>
  );
}

function PrintPortal({ title, onDone, children }: { title: string; onDone: () => void; children: ReactNode }) {
  const [root] = useState(() => {
    const el = document.createElement("div");
    el.id = "print-root";
    el.dataset.skin = document.documentElement.dataset.skin ?? "atlante";
    el.dataset.font = document.documentElement.dataset.font ?? "atkinson";
    el.dataset.theme = "light";
    return el;
  });
  useEffect(() => {
    document.body.appendChild(root);
    const prevTitle = document.title;
    document.title = title; // il nome del PDF salvato
    const done = () => onDone();
    window.addEventListener("afterprint", done);
    const timer = window.setTimeout(() => window.print(), 150);
    return () => {
      window.clearTimeout(timer);
      window.removeEventListener("afterprint", done);
      document.title = prevTitle;
      root.remove();
    };
  }, [root, onDone, title]);
  return createPortal(<div className="kb-print">{children}</div>, root);
}

function statusText(t: ReturnType<typeof useT>, d: PlanDoc): string {
  if (d.status === "cancelled") return t("pianodoc.status.cancelled");
  if (d.status === "accepted") return d.has_approver ? t("pianodoc.status.approved") : t("pianodoc.status.completed");
  return d.status === "delivered" ? t("pianodoc.status.review") : t("pianodoc.status.pending");
}

/** Intestazione e testo di un documento: gli stessi dati a schermo e in stampa. */
function DocBlock({ d, first }: { d: PlanDoc; first?: boolean }) {
  const t = useT();
  return (
    <section
      data-destination={"doc" + d.id.replace(/-/g, "")}
      style={first ? undefined : { breakBefore: "page" }}
      className="flex flex-col gap-2"
      data-testid="fascicolo-documento"
    >
      <header className="kb-print-head">
        <span className="font-mono text-[10px]">
          {d.project ? `${d.project.key} · ` : ""}
          {d.page_key || d.key}
        </span>
        <h2 className="m-0 text-[18pt] leading-tight">{d.name}</h2>
        <dl>
          <div>
            <dt>{t("pianodoc.dossier.status")}</dt>
            <dd>{statusText(t, d)}</dd>
          </div>
          <div>
            <dt>{t("pianodoc.dossier.version")}</dt>
            <dd>{d.version > 0 ? `v${d.version}` : t("pianodoc.dossier.noVersion")}</dd>
          </div>
          <div>
            <dt>{t("pianodoc.dossier.author")}</dt>
            <dd>{d.author || "—"}</dd>
          </div>
          <div>
            <dt>{d.has_approver ? t("pianodoc.dossier.approvedBy") : t("pianodoc.dossier.completedBy")}</dt>
            <dd>
              {d.approved_by.length > 0 ? d.approved_by.join(", ") : "—"}
              {d.approved_at ? ` · ${fmtDate(d.approved_at)}` : ""}
            </dd>
          </div>
          {d.phase && (
            <div>
              <dt>{t("pianodoc.dossier.phase")}</dt>
              <dd>{d.phase}</dd>
            </div>
          )}
          {d.sha256 && (
            <div>
              <dt>{t("pianodoc.dossier.fingerprint")}</dt>
              <dd className="break-all font-mono text-[8pt]">{d.sha256}</dd>
            </div>
          )}
        </dl>
      </header>
      {d.restricted ? (
        <p className="m-0 text-muted">{t("pianodoc.dossier.restricted")}</p>
      ) : d.version === 0 ? (
        <p className="m-0 text-muted">{t("pianodoc.dossier.notApproved")}</p>
      ) : (
        <PageMarkdown text={d.text} />
      )}
    </section>
  );
}

export function FascicoloPage() {
  const t = useT();
  const { key } = useParams({ strict: false }) as { key: string };
  const q = useQuery({ queryKey: ["pianodoc", "dossier", key], queryFn: () => pianodocApi.dossier(key) });
  const [printing, setPrinting] = useState<FileKind | "print" | null>(null);
  const d = q.data;
  const title = d ? t("pianodoc.dossier.fileName", { key: d.project.key }) : "";
  return (
    <>
      <PageHeader
        path={t("pianodoc.dossier.path")}
        title={t("pianodoc.dossier.title")}
        actions={d && <FileActions choose={setPrinting} />}
      />
      <div className="flex max-w-4xl flex-col gap-6 px-4 pb-12 md:px-7" data-testid="fascicolo">
        <ErrorNote error={q.error} />
        {q.isPending && <Loading className="m-0 text-muted" />}
        {d && (
          <>
            <p className="m-0 text-[13px] text-muted">
              <Link
                to="/e/$key"
                params={{ key: d.project.key }}
                search={{ scheda: "documenti" }}
                className="text-accent underline"
              >
                {d.project.key} · {d.project.title}
              </Link>
              {" · "}
              {t("pianodoc.dossier.summary", { required: d.required, missing: d.missing })}
            </p>
            <ol className="m-0 flex list-none flex-col p-0" aria-label={t("pianodoc.dossier.index")}>
              {d.documents.map((x) => (
                <li key={x.id} className="flex flex-wrap items-baseline gap-x-3 border-b border-hair py-1.5">
                  <span className="min-w-48 flex-1 font-semibold">{x.name}</span>
                  <span className="text-[12px] text-muted">
                    {statusText(t, x)}
                    {x.version > 0 ? ` · v${x.version}` : ""}
                  </span>
                  {x.sha256 && <span className="font-mono text-[10.5px] text-muted">{x.sha256.slice(0, 12)}…</span>}
                </li>
              ))}
            </ol>
            {d.documents.map((x, i) => (
              <DocBlock key={x.id} d={x} first={i === 0} />
            ))}
            {printing && (
              <Output kind={printing} stamp={d.project.key} title={title} onDone={() => setPrinting(null)}>
                <header className="kb-print-head">
                  <span className="font-mono text-[10px]">{d.project.key}</span>
                  <h1>{t("pianodoc.dossier.printTitle", { title: d.project.title })}</h1>
                  <dl>
                    <div>
                      <dt>{t("pianodoc.dossier.printedAt")}</dt>
                      <dd>{fmtDate(d.at)}</dd>
                    </div>
                    <div>
                      <dt>{t("pianodoc.dossier.required")}</dt>
                      <dd>{d.required}</dd>
                    </div>
                    <div>
                      <dt>{t("pianodoc.dossier.missing")}</dt>
                      <dd>{d.missing}</dd>
                    </div>
                  </dl>
                </header>
                <ol>
                  {d.documents.map((x) => (
                    <li key={x.id} data-target={"doc" + x.id.replace(/-/g, "")}>
                      {x.name} — {statusText(t, x)}
                      {x.version > 0 ? ` · v${x.version}` : ""}
                      {x.sha256 ? ` · ${x.sha256.slice(0, 16)}…` : ""}
                    </li>
                  ))}
                </ol>
                {d.documents.some((x) => x.restricted || !x.version) && (
                  <>
                    <h3>{t("knowledge.file.omitted")}</h3>
                    <ul>
                      {d.documents
                        .filter((x) => x.restricted || !x.version)
                        .map((x) => (
                          <li key={x.id}>
                            {x.name} ·{" "}
                            {t(x.restricted ? "pianodoc.dossier.restricted" : "pianodoc.dossier.notApproved")}
                          </li>
                        ))}
                    </ul>
                  </>
                )}
                {d.documents.map((x) => (
                  <DocBlock key={x.id} d={x} />
                ))}
                <footer className="kb-print-foot">
                  {/* i18n-ok: nome del prodotto */}
                  <span>Regia · {d.project.key}</span>
                  <span>{t("pianodoc.dossier.printed", { date: fmtDate(d.at) })}</span>
                </footer>
              </Output>
            )}
          </>
        )}
      </div>
    </>
  );
}

export function DocumentoStampaPage() {
  const t = useT();
  const { key } = useParams({ strict: false }) as { key: string };
  const q = useQuery({ queryKey: ["pianodoc", "print", key], queryFn: () => pianodocApi.print(key) });
  const [printing, setPrinting] = useState<FileKind | "print" | null>(null);
  const d = q.data;
  return (
    <>
      <PageHeader
        path={t("pianodoc.dossier.path")}
        title={d?.name ?? t("pianodoc.dossier.docTitle")}
        actions={d && <FileActions choose={setPrinting} />}
      />
      <div className="flex max-w-4xl flex-col gap-4 px-4 pb-12 md:px-7" data-testid="documento-stampa">
        <ErrorNote error={q.error} />
        {q.isPending && <Loading className="m-0 text-muted" />}
        {d && (
          <>
            <p className="m-0 text-[13px] text-muted">
              <Link to="/documenti/$key" params={{ key: d.page_key }} className="text-accent underline">
                {d.page_key}
              </Link>
            </p>
            <DocBlock d={d} first />
            {printing && (
              <Output
                kind={printing}
                stamp={d.page_key + " · " + statusText(t, d)}
                title={`${d.page_key} ${d.name}`}
                onDone={() => setPrinting(null)}
              >
                <DocBlock d={d} first />
                <footer className="kb-print-foot">
                  {/* i18n-ok: nome del prodotto */}
                  <span>
                    Regia · {d.page_key}
                    {d.version > 0 ? ` · v${d.version}` : ""}
                  </span>
                  <span>{t("pianodoc.dossier.printed", { date: fmtDate(new Date()) })}</span>
                </footer>
              </Output>
            )}
          </>
        )}
      </div>
    </>
  );
}
