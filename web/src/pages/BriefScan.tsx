import { useEffect, useRef, useState } from "react";
import { plainText, type DocumentText } from "../brief";
import { useT } from "../i18n/react";
import { Select } from "../select";

type Page = { name?: string; text: string; ocr: boolean; tables: number; check: boolean };
type Progress = { done: number; total: number };
type Failure = "busy" | "size" | "empty" | "invalid" | "offline";
type Status = Progress & { state: "reading" | "ready" | "failed"; pages?: Page[]; reason?: Failure };

async function read(
  tenant: string,
  file: File,
  signal: AbortSignal,
  onProgress: (progress: Progress) => void,
): Promise<Page[]> {
  const base = "/api/v1/ai/ocr/" + encodeURIComponent(tenant);
  // Finish receiving the job ID even if the user closed the panel during upload.
  // This lets us release the job immediately. The reader also reaps abandoned jobs.
  const start = await fetch(base, {
    method: "POST",
    body: file,
    headers: { "Content-Type": "application/octet-stream" },
  });
  if (!start.ok)
    throw Error(
      start.status === 429 ? "busy" : start.status === 413 ? "size" : start.status === 415 ? "invalid" : "offline",
    );
  const { id } = await start.json();
  if (typeof id !== "string" || !/^[a-f0-9]{32}$/.test(id)) throw Error("offline");
  const url = base + "/" + id;
  try {
    while (!signal.aborted) {
      const res = await fetch(url, { signal, cache: "no-store" });
      if (!res.ok) throw Error("offline");
      const status: Status = await res.json();
      if (status.state === "failed") throw Error(status.reason || "invalid");
      if (status.state === "ready" && status.pages?.length) return status.pages;
      if (status.state !== "reading") throw Error("invalid");
      onProgress({ done: status.done, total: status.total });
      await new Promise((resolve) => setTimeout(resolve, 1200));
    }
    throw Error("cancelled");
  } finally {
    await fetch(url, { method: "DELETE", keepalive: true }).catch(() => undefined);
  }
}

function Thumb({ file }: { file: File }) {
  const [url, setURL] = useState<string>();
  useEffect(() => {
    const src = URL.createObjectURL(file);
    setURL(src);
    return () => URL.revokeObjectURL(src);
  }, [file]);
  return <img alt="" className="h-28 w-full bg-white object-contain" src={url} loading="lazy" />;
}

type Props = {
  word?: { doc: DocumentText; images: File[] };
  tenant: string;
  file: File;
  busy: boolean;
  onClose: () => void;
  onUse: (doc: DocumentText, ids?: number[]) => void;
};

export function BriefScan({ tenant, file, word, busy, onClose, onUse }: Props) {
  const t = useT();
  const controller = useRef<AbortController | null>(null);
  const [progress, update] = useState<Progress>();
  const [failure, fail] = useState<Failure>();
  const [selected, choose] = useState<File[]>([]);
  const [pages, setPages] = useState<Page[]>([]);
  const [index, select] = useState(0);
  const current = pages[index];
  useEffect(() => () => controller.current?.abort(), []);
  async function start() {
    if (controller.current) return;
    const c = new AbortController();
    controller.current = c;
    fail(undefined);
    update({ done: 0, total: 0 });
    try {
      const result: Page[] = [];
      if (word) {
        const files = word.images.filter((image) => selected.includes(image));
        for (const image of files) {
          if (c.signal.aborted) return;
          update({ done: result.length, total: files.length });
          try {
            const [page] = await read(tenant, image, c.signal, () => undefined);
            result.push({ ...page, name: image.name });
          } catch (e) {
            if (!(e instanceof Error && ["empty", "invalid"].includes(e.message))) throw e;
            result.push({ text: "", tables: 0, check: true, ocr: true, name: image.name });
          }
        }
      } else {
        result.push(...(await read(tenant, file, c.signal, update)));
      }
      if (c.signal.aborted) return;
      setPages(result);
      select(
        Math.max(
          0,
          result.findIndex((p) => p.check),
        ),
      );
    } catch (e) {
      const code = e instanceof Error ? e.message : "";
      if (!c.signal.aborted)
        fail(code === "size" || code === "busy" || code === "invalid" || code === "empty" ? code : "offline");
    } finally {
      controller.current = null;
      update(undefined);
    }
  }
  function apply() {
    try {
      const doc = plainText(pages.map((p) => p.text).join("\n"));
      doc.tables = pages.reduce((n, p) => n + p.tables, 0);
      if (word) {
        const base = word.doc;
        let offset = base.lines.at(-1)?.id ?? 0;
        const lines = [...base.lines];
        const ids: number[] = [];
        for (const page of pages) {
          const imageLines = plainText(page.text).lines.map((l) => ({ ...l, id: ++offset }));
          ids.push(...imageLines.slice(0, 2).map((l) => l.id));
          lines.push(...imageLines);
        }
        if (lines.reduce((n, l) => n + l.text.length, 0) > 600000) throw Error("size");
        onUse(
          {
            ...base,
            lines,
            tables: base.tables + doc.tables,
            media: base.media - pages.filter((p) => p.text.trim()).length,
          },
          ids,
        );
      } else onUse(doc);
    } catch {
      fail("size");
    }
  }
  return (
    <div className="flex min-w-0 flex-col gap-3">
      <div className="flex items-center justify-between gap-2">
        <strong className="min-w-0">{file.name}</strong>
        <button type="button" className="btn shrink-0" disabled={busy} onClick={onClose}>
          {t("lavoro.br.scan.cancel")}
        </button>
      </div>
      {failure && (
        <div role="alert" className="text-flag">
          {t(`lavoro.br.scan.${failure}`)}
        </div>
      )}
      {progress ? (
        <div role="status" className="flex flex-col gap-2">
          {progress.total
            ? t(word ? "lavoro.br.scan.processing" : "lavoro.br.scan.progress", progress)
            : t("lavoro.br.scan.starting")}
          <progress className="w-full" max={progress.total || 1} value={progress.total ? progress.done : undefined} />
        </div>
      ) : current ? (
        <>
          <div className="rounded-lg border border-hair bg-sel p-3">
            <strong>
              {t(word ? "lavoro.br.scan.wordSummary" : "lavoro.br.scan.summary", {
                total: pages.length,
                n: pages.filter((p) => p.ocr && p.text.trim()).length,
                tables: pages.reduce((n, p) => n + p.tables, 0),
              })}
            </strong>
            <p className="mb-0 mt-1 text-muted">{t("lavoro.br.scan.hint")}</p>
          </div>
          {pages.length > 1 && (
            <label className="font-semibold">
              {t(word ? "lavoro.br.scan.picture" : "lavoro.br.scan.page")}
              <Select className="field mt-1" value={String(index)} onChange={(e) => select(Number(e.target.value))}>
                {pages.map((p, i) => (
                  <option key={i} value={String(i)}>
                    {(p.name || t(p.ocr ? "lavoro.br.scan.image" : "lavoro.br.scan.native", { n: i + 1 })) +
                      (p.check ? t("lavoro.br.scan.flag") : "")}
                  </option>
                ))}
              </Select>
            </label>
          )}
          {word && current.name && <strong>{current.name}</strong>}
          {current.check && <div className="font-semibold text-flag">{t("lavoro.br.scan.review")}</div>}
          <label className="font-semibold">
            {t(word ? "lavoro.br.scan.wordEdit" : "lavoro.br.scan.edit")}
            <textarea
              className="field mt-1 min-h-44 font-normal"
              value={current.text}
              disabled={busy}
              onChange={(e) => {
                const text = e.target.value;
                setPages(pages.map((p, i) => (i === index ? { ...p, text } : p)));
                fail(undefined);
              }}
            />
          </label>
          <button
            type="button"
            className="btn btn-primary self-start"
            disabled={busy || (!word?.doc.lines.length && !pages.some((p) => p.text.trim()))}
            onClick={apply}
          >
            {t("lavoro.br.scan.use")}
          </button>
        </>
      ) : word ? (
        <>
          <p className="m-0 text-muted">{t("lavoro.br.scan.pictures", { n: word.images.length })}</p>
          {!!word.images.length && (
            <div className="grid max-h-80 grid-cols-2 gap-2 overflow-auto sm:grid-cols-3 lg:grid-cols-4">
              {word.images.map((image) => (
                <label
                  key={image.name}
                  className="min-w-0 cursor-pointer rounded-lg border border-hair p-2 has-checked:border-accent has-checked:bg-sel"
                >
                  <Thumb file={image} />
                  <input
                    type="checkbox"
                    className="me-2"
                    checked={selected.includes(image)}
                    disabled={selected.length >= 6 && !selected.includes(image)}
                    onChange={(e) =>
                      choose(e.target.checked ? [...selected, image] : selected.filter((item) => item !== image))
                    }
                  />
                  {image.name}
                </label>
              ))}
            </div>
          )}
          <div className="flex flex-wrap gap-2">
            {!!word.images.length && (
              <button type="button" className="btn btn-primary" disabled={!selected.length || busy} onClick={start}>
                {t("lavoro.br.scan.selected", { n: selected.length })}
              </button>
            )}
            {!!word.doc.lines.length && (
              <button type="button" className="btn" disabled={busy} onClick={() => onUse(word.doc)}>
                {t("lavoro.br.scan.skip")}
              </button>
            )}
          </div>
        </>
      ) : (
        <>
          <p className="m-0 text-muted">{t("lavoro.br.scan.notice")}</p>
          <button type="button" className="btn btn-primary self-start" onClick={start}>
            {t("lavoro.br.scan.start")}
          </button>
        </>
      )}
    </div>
  );
}
