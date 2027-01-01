import { useState, useRef, useEffect } from "react";
import { useQuery } from "@tanstack/react-query";
import { useT } from "../../i18n/react";
import { eaApi, type DiagramView } from "../../api/eaApi";
import { diagramImage, diagramRef } from "./kbDiagram";
import { Dialog } from "../../components/work-ui";
import { ErrorNote } from "../../components/ui";
import { DiagramEditor } from "../ea/DiagramsPage";
import { C4Editor } from "../ea/c4";
import { diagramPNG } from "../ea/canvas";
import type { Uploaded } from "./KnowledgeBlocks";

type Capture = { doc: DiagramView; blob: Blob; src: string };
type Result = { capture?: Capture; error?: boolean };
const noop = () => {};

// Usa lo stesso disegno del catalogo, comprese le frecce di proposta e il C4.
// Le dimensioni dipendono dal contenuto. Zoom e dimensione dello schermo sono irrilevanti.
function Render({ doc, ready }: { doc: DiagramView; ready: (result: Result) => void }) {
  const ref = useRef<HTMLSpanElement>(null);
  useEffect(() => {
    let active = true;
    let src: string | undefined;
    async function load() {
      await document.fonts.ready;
      if (!active) return;
      const svg = ref.current?.querySelector("svg");
      const group = svg?.querySelector<SVGGElement>(":scope > g");
      if (!svg || !group || !group.childElementCount || doc.missing || doc.c4?.missing) throw Error("empty");
      const blob = await diagramPNG(svg, group, 2800);
      if (active) {
        src = URL.createObjectURL(blob);
        ready({ capture: { doc, blob, src } });
      }
    }
    load().catch(() => {
      if (active) ready({ error: true });
    });
    return () => {
      active = false;
      if (src) URL.revokeObjectURL(src);
    };
  }, [doc, ready]);
  const Surface = doc.c4 ? C4Editor : DiagramEditor;
  return (
    <span
      aria-hidden="true"
      className="pointer-events-none fixed left-0 top-0 block h-[480px] w-[760px] opacity-0"
      style={{ visibility: "hidden" }}
      ref={ref}
    >
      <Surface diagram={doc} pictureOnly onReload={noop} />
    </span>
  );
}

function usePicture(id: string) {
  const [result, set] = useState<Result>({});
  const q = useQuery({
    queryKey: ["ea", "embedded", id],
    queryFn: () => eaApi.diagram(id),
    enabled: !!id,
    staleTime: 0,
    retry: false,
    refetchOnWindowFocus: true,
  });
  const ok = result.capture?.doc === q.data;
  const empty = q.data && !(q.data.c4?.nodes?.length || q.data.layout?.nodes?.length || q.data.layout?.notes?.length);
  useEffect(() => {
    set({});
  }, [id, q.data]);
  return {
    doc: q.data,
    // Una rilettura che torna uguale non toglie il disegno: il pulsante si spegnerebbe sotto il clic.
    capture: ok && !q.isError ? result.capture : undefined,
    error: q.isError || empty || result.error,
    render: q.data && !empty && !q.isError ? <Render key={id} doc={q.data} ready={set} /> : null,
  };
}

export function LiveImage({ id, alt, image, version }: { id: string; alt: string; image: string; version: number }) {
  const t = useT(),
    { capture, error, render } = usePicture(id);
  const src = capture?.src ?? image;
  return (
    <span className="flex flex-col gap-1" data-testid="diagram-live">
      {render}
      <a href={src} target="_blank" rel="noopener">
        <img src={src} alt={alt} className="block h-auto max-w-full border border-hair" />
      </a>
      <span className="text-[12px] text-muted">
        {capture ? t("knowledge.diag.live") : error ? t("knowledge.diag.fallback") : t("knowledge.diag.loading")} · v
        {capture?.doc.version ?? version}
      </span>
    </span>
  );
}

type PickerProps = {
  previous?: string;
  controlled?: boolean;
  upload: (f: File) => Promise<Uploaded | null>;
  insert: (img: Uploaded) => void;
  close: () => void;
};
export function DiagramPicker({ previous, controlled, upload, insert, close }: PickerProps) {
  const t = useT();
  const original = diagramRef(previous);
  const [id, select] = useState(original?.id ?? "");
  const [live, setLive] = useState(!controlled && !!original?.live);
  const [search, filter] = useState("");
  const [busy, setBusy] = useState(false),
    [failed, setFailed] = useState(false);
  const list = useQuery({ queryKey: ["ea", "diagrams"], queryFn: eaApi.diagrams, staleTime: 0 });
  const { capture, error, render } = usePicture(id);
  const choices = (list.data?.items ?? []).filter((d) =>
    d.name.toLocaleLowerCase().includes(search.trim().toLocaleLowerCase()),
  );
  async function add() {
    if (!capture || busy) return;
    setBusy(true);
    setFailed(false);
    try {
      const { doc, blob } = capture;
      const file = await upload(new File([blob], `diagramma-${doc.id}-v${doc.version}.png`, { type: "image/png" }));
      if (!file) throw Error("upload");
      insert({
        image: true,
        url: diagramImage(file.url, doc.id, doc.version, live && !controlled),
        name: doc.name.replace(/[[\]\n\r]/g, " ").trim(),
      });
      close();
    } catch {
      setFailed(true);
    } finally {
      setBusy(false);
    }
  }
  return (
    <Dialog
      wide
      title={t("knowledge.diag.title")}
      onClose={() => {
        if (!busy) close();
      }}
    >
      <div className="flex min-w-0 flex-col gap-3 text-[13px]">
        <p className="m-0 text-muted">{t("knowledge.diag.share")}</p>
        <div className="grid min-w-0 gap-3 md:grid-cols-[minmax(0,2fr)_minmax(0,3fr)]">
          <div className="flex min-w-0 flex-col gap-2">
            <input
              type="search"
              className="field w-full"
              aria-label={t("knowledge.diag.find")}
              placeholder={t("knowledge.diag.find")}
              value={search}
              onChange={(e) => filter(e.target.value)}
            />
            <div className="max-h-44 overflow-y-auto md:max-h-64">
              {choices.map((d) => (
                <button
                  type="button"
                  disabled={busy}
                  className={`block w-full break-words border-b border-hair p-2 text-left ${id === d.id ? "bg-sel font-semibold text-accent" : "hover:bg-hair"}`}
                  key={d.id}
                  aria-pressed={id === d.id}
                  onClick={() => {
                    select(d.id);
                    setFailed(false);
                  }}
                >
                  {d.name} · v{d.version}
                </button>
              ))}
              {!choices.length && !list.isPending && <p>{t("knowledge.diag.empty")}</p>}
              <ErrorNote error={list.error} />
            </div>
            <a target="_blank" rel="noopener" href="/architecture/diagrams">
              {t("knowledge.diag.new")}
            </a>
          </div>
          <div className="flex min-h-32 min-w-0 flex-col items-center justify-center rounded border border-hair p-2">
            {render}
            {capture ? (
              <>
                <img alt={capture.doc.name} className="max-h-60 max-w-full" src={capture.src} />
                <strong className="mt-1 break-words">
                  {capture.doc.name} · v{capture.doc.version}
                </strong>
              </>
            ) : (
              <span className="text-muted">
                {t(!id ? "knowledge.diag.select" : error ? "knowledge.diag.error" : "knowledge.diag.loading")}
              </span>
            )}
          </div>
        </div>
        <fieldset disabled={busy} className="flex flex-col gap-2">
          <label>
            <input type="radio" checked={!live} onChange={() => setLive(false)} /> <b>{t("knowledge.diag.fixed")}</b> ·{" "}
            {t("knowledge.diag.fixedInfo")}
          </label>
          {!controlled && (
            <label>
              <input type="radio" checked={live} onChange={() => setLive(true)} /> <b>{t("knowledge.diag.live")}</b> ·{" "}
              {t("knowledge.diag.liveInfo")}
            </label>
          )}
          <span className="text-muted">{t(controlled ? "knowledge.diag.control" : "knowledge.diag.export")}</span>
        </fieldset>
        {failed && (
          <span role="alert" className="text-danger">
            {t("knowledge.diag.error")}
          </span>
        )}
        <div className="flex flex-wrap justify-end gap-2">
          <button type="button" className="btn" disabled={busy} onClick={close}>
            {t("knowledge.diag.cancel")}
          </button>
          <button type="button" className="btn btn-primary" disabled={busy || !capture} onClick={() => void add()}>
            {t(original ? "knowledge.diag.replace" : "knowledge.diag.insert")}
          </button>
        </div>
      </div>
    </Dialog>
  );
}
