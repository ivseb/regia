// Il PNG conserva il disegno anche senza Regia. Un solo chunk privato e
// facoltativo, subito dopo IHDR, contiene i dati modificabili di questa versione.
export type Point = [number, number];
export type Mark = { tool: "pen" | "arrow" | "box" | "text"; points: Point[]; label?: string };
export type Row = { label: string; value: string };
export type Figure = { title: string } & ({ kind: "sketch"; marks: Mark[] } | { kind: "bars" | "line"; rows: Row[] });
export const W = 800,
  H = 400;
export const maxMarks = 120,
  maxPoints = 12000;
export const marker = "#regia-figure";
export const isFigure = (url?: string) =>
  !!url && /^\/api\/v1\/attachments\/[0-9a-f]{8}(?:-[0-9a-f]{4}){3}-[0-9a-f]{12}\/content#regia-figure$/i.test(url);
const bounded = (s: unknown, n: number): s is string =>
  typeof s === "string" && s.length <= n && !!s.trim() && !/[\u0000-\u001f]/.test(s);
export const numberOf = (s: string) => Number(s.replace(",", "."));

export function validFigure(f: Figure) {
  if (!f || !bounded(f.title, 64) || /[[\]]/.test(f.title)) return false;
  if (f.kind === "bars" || f.kind === "line") {
    return (
      Array.isArray(f.rows) &&
      f.rows.length >= 2 &&
      f.rows.length <= 8 &&
      f.rows.every(
        (row) => row && bounded(row.label, 20) && bounded(row.value, 10) && /^-?\d+(?:[.,]\d+)?$/.test(row.value),
      )
    );
  }
  if (f.kind !== "sketch" || !Array.isArray(f.marks) || !f.marks.length || f.marks.length > maxMarks) return false;
  let points = 0;
  return f.marks.every((m) => {
    if (!m || !Array.isArray(m.points) || !m.points.length || (points += m.points.length) > maxPoints) return false;
    if (
      !m.points.every(
        (p) =>
          Array.isArray(p) &&
          p.length === 2 &&
          Number.isInteger(p[0]) &&
          Number.isInteger(p[1]) &&
          p[0] >= 0 &&
          p[0] <= W &&
          p[1] >= 0 &&
          p[1] <= H,
      )
    )
      return false;
    if (m.tool === "text") return bounded(m.label, 32) && m.points.length === 1;
    return m.tool === "pen" || ((m.tool === "box" || m.tool === "arrow") && m.points.length === 2);
  });
}

function crc32(bytes: Uint8Array) {
  let n = 0xffffffff;
  for (const byte of bytes) {
    n ^= byte;
    for (let k = 0; k < 8; k++) n = (n >>> 1) ^ (n & 1 ? 0xedb88320 : 0);
  }
  return (n ^ 0xffffffff) >>> 0;
}

const header = 33,
  maxSize = 180000,
  chunkType = 0x72674961; // rgIa
export async function picture(canvas: HTMLCanvasElement, figure: Figure) {
  if (!validFigure(figure)) throw new Error("figure");
  const png = await new Promise<Blob | null>((resolve) => canvas.toBlob(resolve, "image/png"));
  const body = new TextEncoder().encode(JSON.stringify(figure));
  if (!png || body.length > maxSize) throw new Error("png");
  const chunk = new Uint8Array(12 + body.length);
  const view = new DataView(chunk.buffer);
  view.setUint32(0, body.length);
  view.setUint32(4, chunkType);
  chunk.set(body, 8);
  view.setUint32(8 + body.length, crc32(chunk.subarray(4, -4)));
  return new File([png.slice(0, header), chunk, png.slice(header)], `regia-${figure.kind}-${Date.now()}.png`, {
    type: "image/png",
  });
}

export async function readFigure(url: string, signal: AbortSignal): Promise<Figure> {
  if (!isFigure(url)) throw new Error("url");
  const res = await fetch(url, { signal, mode: "same-origin", redirect: "error" });
  if (!res.ok || !res.body) throw new Error("file");
  // Non caricare l'intero allegato per leggere i dati dell'editor.
  const reader = res.body.getReader();
  const bytes = new Uint8Array(header + 12 + maxSize);
  const view = new DataView(bytes.buffer);
  let length = 0,
    end = header + 12;
  try {
    while (length < end) {
      const { value, done } = await reader.read();
      if (done) throw new Error("incomplete");
      const part = value.subarray(0, bytes.length - length);
      bytes.set(part, length);
      length += part.length;
      if (length >= header + 8) {
        end = header + 12 + view.getUint32(header);
        if (view.getUint32(0) !== 0x89504e47 || end > bytes.length || view.getUint32(header + 4) !== chunkType)
          throw new Error("png");
      }
    }
  } finally {
    await reader.cancel();
  }
  if (view.getUint32(end - 4) !== crc32(bytes.subarray(header + 4, end - 4))) throw new Error("crc");
  const raw = JSON.parse(new TextDecoder().decode(bytes.subarray(header + 8, end - 4)));
  if (!validFigure(raw)) throw new Error("data");
  const f: Figure = raw;
  if (f.kind !== "sketch")
    return { kind: f.kind, title: f.title, rows: f.rows.map(({ label, value }) => ({ label, value })) };
  return {
    kind: f.kind,
    title: f.title,
    marks: f.marks.map(({ tool, points, label }) => ({ tool, points, label: tool === "text" ? label : undefined })),
  };
}
