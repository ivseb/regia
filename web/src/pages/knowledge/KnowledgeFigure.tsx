import { useCallback, useEffect, useRef, useState, type PointerEvent } from "react";
import { useT } from "../../i18n/react";
import { Dialog } from "../../components/work-ui";
import {
  H,
  W,
  maxMarks,
  maxPoints,
  numberOf,
  marker,
  picture,
  readFigure,
  validFigure,
  type Figure,
  type Mark,
  type Point,
  type Row,
} from "./kbFigure";
import type { Uploaded } from "./KnowledgeBlocks";

const blank = (): Row => ({ label: "", value: "" });
const blue = "#3355d9",
  navy = "#17314d",
  teal = "#07796d";
function paint(canvas: HTMLCanvasElement, f: Figure) {
  const c = canvas.getContext("2d")!;
  c.setTransform(2, 0, 0, 2, 0, 0);
  c.fillStyle = "#fff";
  c.fillRect(0, 0, W, H);
  c.fillStyle = navy;
  c.textAlign = "left";
  c.font = "bold 24px system-ui";
  c.fillText(f.title, 22, 38, W - 44);
  c.lineCap = c.lineJoin = "round";
  if (f.kind === "sketch") {
    c.font = "bold 20px system-ui";
    for (const { tool, points, label } of f.marks) {
      const [x, y] = points[0],
        [u, v] = points.at(-1)!;
      c.beginPath();
      c.lineWidth = tool === "pen" ? 4 : 3;
      c.strokeStyle = tool === "arrow" ? teal : blue;
      if (tool === "text") {
        c.fillText(label ?? "", x, y, W - x);
      } else if (tool === "box") {
        c.roundRect(x, y, u - x, v - y, 10);
      } else {
        c.moveTo(x, y);
        for (const p of points) c.lineTo(...p);
        if (tool === "arrow") {
          const angle = Math.atan2(v - y, u - x);
          for (const a of [angle - 0.5, angle + 0.5]) {
            c.moveTo(u, v);
            c.lineTo(u - 17 * Math.cos(a), v - 17 * Math.sin(a));
          }
        }
      }
      c.stroke();
    }
    return;
  }
  const numbers = f.rows.map((r) => numberOf(r.value)).map((n) => (Number.isFinite(n) ? n : 0));
  const low = Math.min(0, ...numbers),
    high = Math.max(0, ...numbers);
  const dy = (n: number) => 319 - ((n - low) * 225) / (high - low || 1);
  const width = (W - 44) / numbers.length;
  const dx = (i: number) => 22 + width * (i + 0.5);
  c.lineWidth = 2;
  c.strokeStyle = "#b5c5d6";
  c.beginPath();
  c.moveTo(20, dy(0));
  c.lineTo(W - 20, dy(0));
  c.stroke();
  if (f.kind === "line") {
    c.beginPath();
    c.strokeStyle = blue;
    c.lineWidth = 4;
    numbers.forEach((v, i) => c.lineTo(dx(i), dy(v)));
    c.stroke();
  }
  f.rows.forEach(({ label, value }, i) => {
    const n = numbers[i],
      x = dx(i),
      y = dy(n);
    c.fillStyle = n < 0 ? teal : blue;
    c.beginPath();
    if (f.kind === "bars") {
      const w = Math.min(width * 0.6, 116);
      c.roundRect(x - w / 2, dy(0), w, y - dy(0), 5);
    } else c.arc(x, y, 8, 0, Math.PI * 2);
    c.fill();
    c.textAlign = "center";
    c.fillStyle = navy;
    c.font = "bold 21px system-ui";
    c.fillText(value, x, y + (n < 0 ? 29 : -14), width - 8);
    c.font = "18px system-ui";
    c.fillText(label, x, 377, width - 8);
  });
}

type Props = {
  upload: (file: File) => Promise<Uploaded | null>;
  close: () => void;
  insert: (file: Uploaded) => void;
  previous?: string;
  alt?: string;
};
export default function FigureEditor({ upload, previous, alt, insert, close }: Props) {
  const t = useT();
  const canvas = useRef<HTMLCanvasElement>(null);
  const originalTitle = useRef("");
  const [kind, setKind] = useState<Figure["kind"]>("bars");
  const [title, setTitle] = useState("");
  const [rows, setRows] = useState<Row[]>([blank(), blank()]);
  const [marks, setMarks] = useState<Mark[]>([]);
  const [tool, select] = useState<Mark["tool"]>("pen");
  const [label, setLabel] = useState("");
  const drawing = useRef<{ id: number; mark: Mark } | null>(null);
  const [state, setState] = useState<"loading" | "ready" | "failed" | "busy" | "error">(previous ? "loading" : "ready");
  const busy = state === "busy";
  const dismiss = useRef(close);
  dismiss.current = close;
  const cancel = useCallback(() => {
    if (!busy) dismiss.current();
  }, [busy]);
  useEffect(() => {
    if (!previous) return;
    const controller = new AbortController();
    readFigure(previous, controller.signal)
      .then((f) => {
        if (controller.signal.aborted) return;
        setTitle(f.title);
        originalTitle.current = f.title;
        setKind(f.kind);
        if (f.kind === "sketch") setMarks(f.marks);
        else setRows(f.rows);
        setState("ready");
      })
      .catch(() => {
        if (!controller.signal.aborted) setState("failed");
      });
    return () => controller.abort();
  }, [previous]);
  const f: Figure = kind === "sketch" ? { title, kind, marks } : { title, kind, rows };
  useEffect(() => {
    if (canvas.current) paint(canvas.current, f);
  });
  const point = (e: PointerEvent<HTMLCanvasElement>): Point => {
    const box = e.currentTarget.getBoundingClientRect();
    return [
      Math.max(3, Math.min(W - 4, Math.round((W * (e.clientX - box.left)) / box.width))),
      Math.max(54, Math.min(H - 4, Math.round((H * (e.clientY - box.top)) / box.height))),
    ];
  };
  const n = marks.reduce((sum, m) => sum + m.points.length, 0);
  const full = marks.length >= maxMarks || n + 2 > maxPoints;
  function start(e: PointerEvent<HTMLCanvasElement>) {
    if (busy || kind !== "sketch" || drawing.current || full || !e.isPrimary || e.button !== 0) return;
    const p = point(e);
    if (tool === "text") {
      if (label.trim()) setMarks([...marks, { tool, points: [p], label: label.trim() }]);
      return;
    }
    e.currentTarget.setPointerCapture(e.pointerId);
    drawing.current = { id: e.pointerId, mark: { tool, points: [p] } };
  }
  function move(e: PointerEvent<HTMLCanvasElement>, done: boolean) {
    if (drawing.current?.id !== e.pointerId) return;
    const { mark } = drawing.current;
    const p = point(e);
    if (mark.tool !== "pen") mark.points[1] = p;
    else if (n + mark.points.length < maxPoints) mark.points.push(p);
    const next = [...marks, mark];
    paint(e.currentTarget, { title, kind: "sketch", marks: next });
    if (done) {
      drawing.current = null;
      setMarks(next);
    }
  }
  async function save() {
    if (!canvas.current || busy || !validFigure(f)) return;
    setState("busy");
    try {
      paint(canvas.current, f);
      const file = await upload(await picture(canvas.current, f));
      if (!file?.image) throw new Error("upload");
      insert({ ...file, url: file.url + marker, name: alt && alt !== originalTitle.current ? alt : title.trim() });
      close();
    } catch {
      setState("error");
    }
  }

  return (
    <Dialog wide title={t("knowledge.figure.title")} onClose={cancel}>
      {state === "loading" ? (
        <p role="status">{t("knowledge.diag.loading")}</p>
      ) : state === "failed" ? (
        <p role="alert">{t("knowledge.figure.failed")}</p>
      ) : (
        <fieldset disabled={busy} className="m-0 flex min-w-0 flex-col gap-3 border-0 p-0 text-[13px]">
          <div className="flex flex-wrap gap-1">
            {(["bars", "line", "sketch"] as const).map((k) => (
              <button
                type="button"
                className={kind === k ? "btn btn-primary" : "btn"}
                aria-pressed={kind === k}
                key={k}
                onClick={() => setKind(k)}
              >
                {t(`knowledge.figure.${k}`)}
              </button>
            ))}
          </div>
          <label className="flex flex-col gap-1">
            {t("knowledge.figure.name")}
            <input
              className="field min-w-0"
              maxLength={64}
              value={title}
              onChange={(e) => setTitle(e.target.value.replace(/[[\]]/g, ""))}
            />
          </label>
          {kind === "sketch" ? (
            <>
              <div className="flex flex-wrap gap-1">
                {(["pen", "box", "arrow", "text"] as const).map((k) => (
                  <button
                    type="button"
                    className={tool === k ? "btn btn-primary" : "btn"}
                    key={k}
                    aria-pressed={tool === k}
                    onClick={() => select(k)}
                  >
                    {t(`knowledge.figure.${k}`)}
                  </button>
                ))}
                <button
                  type="button"
                  className="btn"
                  disabled={!marks.length}
                  onClick={() => setMarks(marks.slice(0, -1))}
                >
                  {t("knowledge.figure.undo")}
                </button>
              </div>
              {tool === "text" && (
                <input
                  className="field"
                  aria-label={t("knowledge.figure.text")}
                  maxLength={32}
                  placeholder={t("knowledge.figure.text")}
                  value={label}
                  onChange={(e) => setLabel(e.target.value)}
                />
              )}
              <p className="m-0 text-muted" role="status">
                {t(
                  full ? "knowledge.figure.full" : tool === "text" ? "knowledge.figure.place" : "knowledge.figure.draw",
                )}
              </p>
            </>
          ) : (
            <>
              <div className="grid grid-cols-[minmax(0,1.5fr)_minmax(0,1fr)_auto] items-center gap-1">
                <strong>{t("knowledge.figure.label")}</strong>
                <strong>{t("knowledge.figure.value")}</strong>
                <span />
                {rows.map((row, i) => (
                  <div className="contents" key={i}>
                    {(["label", "value"] as const).map((k) => (
                      <input
                        key={k}
                        className="field w-full min-w-0"
                        aria-label={t(`knowledge.figure.${k}`) + " " + (i + 1)}
                        inputMode={k === "value" ? "decimal" : "text"}
                        maxLength={k === "value" ? 10 : 20}
                        value={row[k]}
                        onChange={(e) => setRows(rows.map((r, j) => (i === j ? { ...r, [k]: e.target.value } : r)))}
                      />
                    ))}
                    <button
                      type="button"
                      className="btn"
                      aria-label={t("knowledge.figure.remove") + " " + (i + 1)}
                      disabled={rows.length <= 2}
                      onClick={() => setRows(rows.filter((_, j) => j !== i))}
                    >
                      ×
                    </button>
                  </div>
                ))}
              </div>
              <div className="flex flex-wrap items-center gap-2">
                <button
                  type="button"
                  className="btn"
                  disabled={rows.length >= 8}
                  onClick={() => setRows([...rows, blank()])}
                >
                  {t("knowledge.figure.add")}
                </button>
                <span className="text-muted">{t("knowledge.figure.hint")}</span>
              </div>
            </>
          )}
          <canvas
            ref={canvas}
            width={W * 2}
            height={H * 2}
            aria-label={title || t("knowledge.figure.preview")}
            className={`block h-auto w-full shrink-0 rounded border border-hair bg-white ${kind === "sketch" ? "touch-none cursor-crosshair" : ""}`}
            onPointerDown={start}
            onPointerMove={(e) => move(e, false)}
            onPointerUp={(e) => move(e, true)}
            onPointerCancel={(e) => {
              drawing.current = null;
              paint(e.currentTarget, f);
            }}
          />
          <p className="m-0 text-muted">{t("knowledge.figure.save")}</p>
          {state === "error" && <p role="alert">{t("knowledge.figure.error")}</p>}
          <div className="flex flex-wrap justify-end gap-2">
            <button type="button" className="btn" onClick={cancel}>
              {t("knowledge.diag.cancel")}
            </button>
            <button type="button" className="btn btn-primary" disabled={!validFigure(f)} onClick={save}>
              {t(previous ? "knowledge.figure.update" : "knowledge.diag.insert")}
            </button>
          </div>
        </fieldset>
      )}
    </Dialog>
  );
}
