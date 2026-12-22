import { useEffect, useRef, useState } from "react";
import { createPortal } from "react-dom";
import { Link } from "@tanstack/react-router";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { kb, type ImportReport, type PageDetail, type RefInfo } from "../../api/knowledgeApi";
import { api } from "../../api";
import type { FileKind } from "../../lib/documentFile";
import { citedKeys, PageMarkdown } from "../../components/kbMarkdown";
import { ErrorNote } from "../../components/ui";
import { useT } from "../../i18n/react";
import { Trans } from "../../i18n/Trans";
import { fmtDate } from "../../i18n/format";
import { Dialog } from "../../components/work-ui";
import "../../print.css";

// Export e import di Markdown: lo spazio o una pagina con le sue
// sottopagine in uno zip con gli allegati e i collegamenti relativi; l'import legge lo stesso
// formato (e cartelle di Markdown scritte altrove) e mostra prima l'anteprima.
// La stampa in PDF usa il browser: il documento finisce in #print-root con il suo CSS.

export function ExportDialog({
  space,
  page,
  onClose,
}: {
  space: string;
  page?: { key: string; title: string };
  onClose: () => void;
}) {
  const t = useT();
  const [scope, setScope] = useState<"page" | "space">(page ? "page" : "space");
  const [approved, setApproved] = useState(false);
  const [attachments, setAttachments] = useState(true);
  const href = kb.exportUrl(space, { page: scope === "page" ? page?.key : undefined, approved, attachments });
  return (
    <Dialog title={t("knowledge.transfer.exportTitle")} onClose={onClose} wide>
      <div className="flex flex-col gap-3">
        <p className="m-0 text-[12.5px] text-muted">
          {/* i18n-ok: nome fisso della cartella nello zip */}
          <Trans k="knowledge.transfer.exportIntro" slots={{ dir: <code className="font-mono">_attachments/</code> }} />
        </p>
        {page && (
          <fieldset className="m-0 flex flex-col gap-1 border-0 p-0">
            <legend className="label mb-1">{t("knowledge.transfer.scope")}</legend>
            <label className="flex items-center gap-2">
              <input type="radio" name="scope" checked={scope === "page"} onChange={() => setScope("page")} />
              <span>{t("knowledge.transfer.scopePage", { title: page.title })}</span>
            </label>
            <label className="flex items-center gap-2">
              <input type="radio" name="scope" checked={scope === "space"} onChange={() => setScope("space")} />
              {t("knowledge.transfer.scopeSpace", { space })}
            </label>
          </fieldset>
        )}
        <label className="flex items-start gap-2">
          <input type="checkbox" className="mt-1" checked={approved} onChange={(e) => setApproved(e.target.checked)} />
          <span>
            {t("knowledge.transfer.approvedOnly")}
            <span className="block text-[12.5px] text-muted">{t("knowledge.transfer.approvedOnlyHint")}</span>
          </span>
        </label>
        <label className="flex items-center gap-2">
          <input type="checkbox" checked={attachments} onChange={(e) => setAttachments(e.target.checked)} />
          {t("knowledge.transfer.includeAttachments")}
        </label>
        <div className="flex justify-end gap-2">
          <button type="button" className="btn" onClick={onClose}>
            {t("knowledge.transfer.close")}
          </button>
          <a
            className="btn btn-primary no-underline"
            href={href}
            download
            onClick={() => window.setTimeout(onClose, 400)}
          >
            {t("knowledge.transfer.download")}
          </a>
        </div>
      </div>
    </Dialog>
  );
}

export function ImportDialog({
  space,
  parent,
  onClose,
}: {
  space: string;
  parent?: { key: string; title: string };
  onClose: () => void;
}) {
  const t = useT();
  const qc = useQueryClient();
  const input = useRef<HTMLInputElement>(null);
  const [file, setFile] = useState<File | null>(null);
  const [under, setUnder] = useState(!!parent);
  const [report, setReport] = useState<ImportReport | null>(null);
  const [done, setDone] = useState(false);
  const run = useMutation({
    mutationFn: (x: { f: File; dry: boolean }) =>
      kb.importZip(space, x.f, { dry: x.dry, parent: under ? parent?.key : undefined }),
    onSuccess: (r) => {
      setReport(r);
      if (!r.dry) {
        setDone(true);
        qc.invalidateQueries({ queryKey: ["kb"] });
      }
    },
  });
  function pick(f: File | null) {
    setFile(f);
    setReport(null);
    setDone(false);
    if (f) run.mutate({ f, dry: true });
  }
  return (
    <Dialog title={t("knowledge.transfer.importTitle")} onClose={onClose} wide>
      <div className="flex flex-col gap-3">
        <p className="m-0 text-[12.5px] text-muted">{t("knowledge.transfer.importIntro")}</p>
        <div className="flex flex-wrap items-center gap-3">
          <input
            ref={input}
            type="file"
            accept=".zip,application/zip"
            className="sr-only"
            aria-label={t("knowledge.transfer.zipLabel")}
            onChange={(e) => pick(e.target.files?.[0] ?? null)}
          />
          <button type="button" className="btn" disabled={run.isPending || done} onClick={() => input.current?.click()}>
            {file ? t("knowledge.transfer.pickOther") : t("knowledge.transfer.pickZip")}
          </button>
          {file && (
            <span className="min-w-0 break-words text-[12.5px] text-muted">
              {file.name} · {(file.size / 1024).toFixed(file.size > 1048576 ? 0 : 1)} kB
            </span>
          )}
        </div>
        {parent && (
          <label className="flex items-center gap-2">
            <input
              type="checkbox"
              checked={under}
              disabled={done}
              onChange={(e) => {
                setUnder(e.target.checked);
                if (file) setReport(null);
              }}
            />
            <span>{t("knowledge.transfer.putUnder", { title: parent.title })}</span>
          </label>
        )}
        {run.isPending && (
          <p className="m-0 text-muted" role="status">
            {done ? t("knowledge.transfer.importing") : t("knowledge.transfer.reading")}
          </p>
        )}
        <ErrorNote error={run.error} />
        {report && (
          <div className="flex flex-col gap-2" aria-live="polite">
            <p className="m-0 font-semibold">
              {report.dry ? t("knowledge.transfer.preview") : done ? t("knowledge.transfer.imported") : ""}
              {t("knowledge.transfer.pages", { count: report.pages })}
              {report.attachments > 0 && `, ${t("knowledge.transfer.attachments", { count: report.attachments })}`}
              {report.ignored > 0 && (
                <span className="font-normal text-muted">
                  {" "}
                  · {t("knowledge.transfer.ignored", { count: report.ignored })}
                </span>
              )}
            </p>
            <ul className="m-0 flex max-h-[220px] list-none flex-col overflow-y-auto border border-hair p-0 text-[13px]">
              {report.items.map((it) => (
                <li
                  key={it.path}
                  className="flex items-baseline gap-2 border-b border-hair px-2 py-1 last:border-b-0"
                  style={{ paddingLeft: 8 + it.level * 16 }}
                >
                  {it.key ? (
                    <Link
                      to="/documents/$key"
                      params={{ key: it.key }}
                      className="min-w-0 break-words text-accent no-underline hover:underline"
                      onClick={onClose}
                    >
                      {it.title}
                    </Link>
                  ) : (
                    <span className="min-w-0 break-words">{it.title}</span>
                  )}
                  {it.synthetic && (
                    <span className="shrink-0 text-[11.5px] text-muted">{t("knowledge.transfer.folder")}</span>
                  )}
                  {it.attachments > 0 && (
                    <span className="shrink-0 text-[11.5px] text-muted">
                      {t("knowledge.transfer.attShort", { count: it.attachments })}
                    </span>
                  )}
                  {it.key && <span className="ml-auto shrink-0 font-mono text-[11.5px] text-muted">{it.key}</span>}
                </li>
              ))}
            </ul>
            {report.warnings.length > 0 && (
              <ul className="m-0 pl-5 text-[12.5px] text-flag">
                {report.warnings.slice(0, 8).map((w) => (
                  <li key={w}>{w}</li>
                ))}
                {report.warnings.length > 8 && (
                  <li>{t("knowledge.transfer.more", { count: report.warnings.length - 8 })}</li>
                )}
              </ul>
            )}
          </div>
        )}
        <div className="flex justify-end gap-2">
          <button type="button" className="btn" onClick={onClose}>
            {done ? t("knowledge.transfer.close") : t("knowledge.transfer.cancel")}
          </button>
          {file && report?.dry && !done && (
            <button
              className="btn btn-primary"
              disabled={run.isPending || report.pages === 0}
              onClick={() => run.mutate({ f: file, dry: false })}
            >
              {t("knowledge.transfer.importN", { count: report.pages })}
            </button>
          )}
        </div>
      </div>
    </Dialog>
  );
}

/**
 * Stampa o PDF: il documento va in #print-root, fuori dall'app; print.css nasconde il resto,
 * usa sempre il tema chiaro e mette in ogni pagina l'intestazione del documento e il piè con
 * i numeri di pagina (dove il browser supporta i riquadri @page).
 */
export function PagePrint({
  d,
  title,
  body,
  showApproved,
  refs,
  onDone,
}: {
  d: PageDetail;
  title: string;
  body: string;
  showApproved: boolean;
  refs?: RefInfo[];
  onDone: () => void;
}) {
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
    document.title = `${d.page.key} ${title}`; // il nome del PDF salvato
    const done = () => onDone();
    window.addEventListener("afterprint", done);
    const t = window.setTimeout(() => window.print(), 150);
    return () => {
      window.clearTimeout(t);
      window.removeEventListener("afterprint", done);
      document.title = prevTitle;
      root.remove();
    };
  }, [root, onDone, d.page.key, title]);
  return createPortal(
    <DocumentContent d={d} title={title} body={body} showApproved={showApproved} refs={refs} />,
    root,
  );
}

function DocumentContent({
  d,
  title,
  body,
  showApproved,
  refs,
}: {
  d: PageDetail;
  title: string;
  body: string;
  showApproved: boolean;
  refs?: RefInfo[];
}) {
  const t = useT();
  const p = d.page;
  const approved = showApproved ? d.approved : null;
  const valid = !!approved || p.approved_version === p.version;
  const updated = approved?.created_at ?? p.updated_at;
  const author = approved?.author ?? p.updated_by;
  const today = fmtDate(new Date());
  const fmt = (iso: string | null | undefined) => (iso ? fmtDate(iso) : "");
  const version = showApproved && approved ? approved.version : p.version;
  const state = p.controlled
    ? valid
      ? `${t("knowledge.transfer.approvedState")}${approved?.approved_at ? ` ${t("knowledge.transfer.onDate", { date: fmt(approved.approved_at) })}` : ""}${approved?.approved_by ? ` ${t("knowledge.transfer.byWho", { name: approved.approved_by })}` : ""}`
      : t("knowledge.transfer.workingVersion", { state: p.state || t("knowledge.transfer.draft") })
    : t("knowledge.transfer.uncontrolled");
  return (
    <div className="kb-print">
      <header className="kb-print-head">
        <span className="font-mono text-[10px]">
          {p.space_name} · {p.key}
        </span>
        <h1>{title}</h1>
        <dl>
          <div>
            <dt>{t("knowledge.transfer.version")}</dt>
            <dd>v{version}</dd>
          </div>
          <div>
            <dt>{t("knowledge.transfer.state")}</dt>
            <dd>{state}</dd>
          </div>
          {!valid && p.controlled && d.approvers.length > 0 && (
            <div>
              <dt>{t("knowledge.transfer.approvers")}</dt>
              <dd>{d.approvers.map((a) => a.name).join(", ")}</dd>
            </div>
          )}
          {p.controlled && p.next_review && (
            <div>
              <dt>{t("knowledge.transfer.nextReview")}</dt>
              <dd>{fmtDate(new Date(p.next_review + "T00:00:00"))}</dd>
            </div>
          )}
          <div>
            <dt>{t("knowledge.transfer.updated")}</dt>
            <dd>
              {fmt(updated)}
              {author ? ` · ${author}` : ""}
            </dd>
          </div>
        </dl>
      </header>
      <PageMarkdown text={body} mentions={approved ? undefined : p.mentions} refs={refs} />
      <footer className="kb-print-foot">
        <span>
          {/* i18n-ok: nome del prodotto */}
          Regia · {p.key} · v{version}
          {p.controlled
            ? valid
              ? ` · ${t("knowledge.transfer.footApproved")}`
              : ` · ${t("knowledge.transfer.footNotApproved")}`
            : ""}
        </span>
        <span>{t("knowledge.transfer.printed", { date: today })}</span>
      </footer>
    </div>
  );
}

export function DownloadDialog({
  kind,
  title,
  stamp,
  source,
  options,
  children,
  onClose,
  loading = false,
}: {
  kind: FileKind;
  title: string;
  stamp: string;
  source: string;
  options?: React.ReactNode;
  children: React.ReactNode;
  onClose: () => void;
  loading?: boolean;
}) {
  const t = useT();
  const content = useRef<HTMLDivElement>(null);
  const me = useQuery({ queryKey: ["me"], queryFn: api.me }).data;
  const company = me?.tenants.find((o) => o.tenant_id === me.active_tenant?.tenant_id)?.name ?? "Regia";
  const download = useMutation({
    mutationFn: async () => {
      const snapshot = content.current!.cloneNode(true) as HTMLElement;
      const { downloadFile } = await import("../../lib/documentFile");
      await downloadFile(snapshot, kind, { title, stamp, company, source });
    },
    onSuccess: onClose,
  });
  const action = t(kind === "pdf" ? "knowledge.file.pdf" : "knowledge.file.docx");
  return (
    <Dialog title={action} onClose={onClose}>
      <div className="flex flex-col gap-4">
        <div>
          <p className="m-0 text-sm text-muted">{company}</p>
          <p className="m-0 break-words font-bold">{title}</p>
        </div>
        {options && (
          <fieldset className="flex flex-col gap-2" disabled={download.isPending}>
            {options}
          </fieldset>
        )}
        <p className="m-0 text-sm">{t(kind === "pdf" ? "knowledge.file.fixed" : "knowledge.file.editable")}</p>
        <p className="m-0 text-sm text-muted">{t("knowledge.file.scope")}</p>
        <ErrorNote error={download.error} />
        <div className="flex flex-wrap justify-end gap-2">
          <button className="btn" onClick={onClose} disabled={download.isPending}>
            {t("knowledge.main.cancel")}
          </button>
          <button
            className="btn btn-primary"
            onClick={() => download.mutate()}
            disabled={loading || download.isPending}
          >
            {download.isPending ? t("knowledge.file.busy") : action}
          </button>
        </div>
        <div ref={content} hidden>
          {children}
        </div>
      </div>
    </Dialog>
  );
}

export function PageDownload({ d: initial, kind, onClose }: { d: PageDetail; kind: FileKind; onClose: () => void }) {
  const t = useT();
  // Congela anche i metadati se il polling aggiorna la pagina mentre il dialogo è aperto.
  const [d] = useState(initial);
  const [approved, choose] = useState(!!d.approved);
  const p = d.page;
  const v = approved && d.approved ? d.approved : p;
  const valid = p.approved_version === v.version;
  const keys = citedKeys(v.body);
  const refs = useQuery({
    queryKey: ["kb", "refs", keys.join(",")],
    queryFn: () => kb.refs(keys),
    enabled: keys.length > 0,
    staleTime: 60_000,
  });
  const label = t(valid ? "palette.approved" : p.controlled ? "palette.working" : "palette.shared", { n: v.version });
  const stamp = p.key + " · " + label;
  const source = new URL("/documents/" + p.key, location.origin);
  source.searchParams.set("view", "history");
  source.searchParams.set("v", String(v.version));
  return (
    <DownloadDialog
      kind={kind}
      title={stamp + " · " + v.title}
      stamp={stamp}
      source={source.href}
      loading={refs.isFetching}
      onClose={onClose}
      options={
        <>
          {d.approved && (
            <>
              <legend className="label mb-2">{t("knowledge.transfer.version")}</legend>
              <label className="flex gap-2">
                <input type="radio" name="version" checked={approved} onChange={() => choose(true)} />
                {t("palette.approved", { n: d.approved.version })}
              </label>
              <label className="flex gap-2">
                <input type="radio" name="version" checked={!approved} onChange={() => choose(false)} />
                {t("palette.working", { n: p.version })}
              </label>
            </>
          )}
          {p.controlled && !valid && <strong className="text-sm text-flag">{t("knowledge.file.warning")}</strong>}
        </>
      }
    >
      <DocumentContent d={d} title={v.title} body={v.body} showApproved={approved} refs={refs.data?.items} />
    </DownloadDialog>
  );
}
