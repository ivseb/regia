// Gli stessi blocchi, già risolti e visibili a chi esporta, alimentano i due formati.
// I motori e i caratteri vengono caricati soltanto al momento del download.
import type { Content, TDocumentDefinitions } from "pdfmake/interfaces";
import { tr } from "../i18n/core";

export type FileKind = "pdf" | "docx";
type Run = { text: string; bold?: boolean; italic?: boolean; link?: string; code?: boolean; strike?: boolean };
type Picture = { data: string; width: number; height: number; alt: string };
type Block = {
  destination?: string;
  target?: string;
  runs: Run[];
  heading?: number;
  code?: boolean;
  meta?: boolean;
  quote?: boolean;
  list?: { number: number; depth: number; group: number };
  rows?: Run[][][];
  picture?: Picture;
  page?: boolean;
};
type Info = { title: string; stamp: string; company: string; source: string };
const navy = "203854",
  teal = "096E70",
  gray = "526476";
const text = (value: string): Run => ({ text: value });
function inline(node: Node, style: Omit<Run, "text"> = {}): Run[] {
  if (node.nodeType === Node.TEXT_NODE) return [{ ...style, text: node.textContent ?? "" }];
  if (!(node instanceof HTMLElement)) return [];
  const tag = node.tagName;
  if (["OL", "UL", "IMG", "SVG", "BUTTON"].includes(tag)) return [];
  if (tag === "BR") return [text("\n")];
  if (node instanceof HTMLInputElement) return [text(node.checked ? "[x] " : "[ ] ")];
  const next = { ...style };
  if (tag === "B" || tag === "STRONG" || node.classList.contains("font-semibold")) next.bold = true;
  if (tag === "I" || tag === "EM") next.italic = true;
  if (tag === "CODE") next.code = true;
  if (tag === "S" || tag === "DEL") next.strike = true;
  if (node instanceof HTMLAnchorElement && ["http:", "https:", "mailto:"].includes(node.protocol))
    next.link = node.href;
  return Array.from(node.childNodes).flatMap((n) => inline(n, next));
}

async function picture(img: HTMLImageElement): Promise<Picture | undefined> {
  const url = new URL(img.src, location.href);
  if (url.origin !== location.origin || !url.pathname.startsWith("/api/")) return;
  try {
    const res = await fetch(url, { mode: "same-origin", redirect: "error", signal: AbortSignal.timeout(12000) });
    if (!res.ok) return;
    const blob = await res.blob();
    if (!/^image\/(png|jpeg|webp|gif)$/i.test(blob.type)) return;
    const bmp = await createImageBitmap(blob);
    const scale = Math.min(1, 1400 / bmp.width, 1700 / bmp.height);
    const c = document.createElement("canvas");
    c.width = Math.max(1, Math.round(scale * bmp.width));
    c.height = Math.max(1, Math.round(scale * bmp.height));
    const ctx = c.getContext("2d");
    ctx?.drawImage(bmp, 0, 0, c.width, c.height);
    bmp.close();
    if (!ctx) return;
    const ratio = Math.min(1, 590 / c.width, 720 / c.height);
    return {
      data: c.toDataURL("image/png"),
      width: Math.round(c.width * ratio),
      height: Math.round(c.height * ratio),
      alt: img.alt,
    };
  } catch {
    return;
  }
}

async function blocks(root: HTMLElement): Promise<Block[]> {
  const out: Block[] = [];
  let group = 0;
  async function visit(el: HTMLElement, depth = 0, quote = false) {
    const tag = el.tagName;
    if (tag === "FOOTER") return;
    if (tag === "TABLE" && el instanceof HTMLTableElement) {
      const rows = Array.from(el.rows, (r) => Array.from(r.cells, (c) => inline(c)));
      if (rows[0]?.length) out.push({ runs: [], rows });
      return;
    }
    if (tag === "DL") {
      for (const row of el.querySelectorAll("div"))
        out.push({
          meta: true,
          runs: [
            { text: (row.querySelector("dt")?.textContent ?? "") + "   ", bold: true },
            text(row.querySelector("dd")?.textContent ?? ""),
          ],
        });
      return;
    }
    if (tag === "OL" || tag === "UL") {
      const id = ++group;
      let index = 0;
      for (const li of el.children) {
        const list = li.querySelector('input[type="checkbox"]')
          ? undefined
          : { group: id, depth, number: tag === "OL" ? ++index : 0 };
        out.push({ runs: inline(li), list, target: li.getAttribute("data-target") ?? undefined });
        await images(li);
        for (const child of li.querySelectorAll<HTMLElement>(
          ":scope > ul,:scope > ol,:scope > span > ol,:scope > span > ul",
        ))
          await visit(child, depth + 1);
      }
      return;
    }
    if (tag === "HR") {
      out.push({ runs: [text("────────────────")], meta: true });
      return;
    }
    if (/^(H[1-6]|P|PRE|FIGCAPTION|SPAN|A)$/.test(tag)) {
      const runs = inline(el);
      if (runs.length)
        out.push({
          runs,
          heading: tag.startsWith("H") ? Number(tag[1]) : undefined,
          code: tag === "PRE",
          meta: tag === "SPAN" || tag === "FIGCAPTION",
          quote,
        });
      await images(el);
      return;
    }
    const start = out.length;
    for (const child of el.children)
      if (child instanceof HTMLElement) await visit(child, depth, quote || tag === "BLOCKQUOTE" || tag === "ASIDE");
    if (el.dataset.destination && out[start]) out[start].destination = el.dataset.destination;
    if (el.style.breakBefore === "page" && start > 0 && out[start]) out[start].page = true;
  }
  async function images(el: Element) {
    for (const img of el.querySelectorAll("img")) {
      if (img.closest("li") && img.closest("li") !== el) continue;
      const pic = await picture(img);
      if (!pic) throw new Error(tr("knowledge.file.image", { name: img.alt || "—" }));
      out.push({ runs: [], picture: pic });
    }
  }
  await visit(root);
  return out;
}

async function pdf(items: Block[], info: Info) {
  const [{ default: engine }, { default: fonts }] = await Promise.all([
    import("pdfmake/build/pdfmake"),
    import("pdfmake/build/vfs_fonts"),
  ]);
  engine.addVirtualFileSystem(fonts);
  const runs = (rs: Run[]): Content[] =>
    rs.map((r) => ({
      text: r.text,
      bold: r.bold,
      italics: r.italic,
      link: r.link,
      ...(r.strike ? { decoration: "lineThrough" as const } : {}),
      ...(r.link ? { color: "#" + teal, decoration: "underline" as const } : {}),
      ...(r.code ? { background: "#EDF3F5" } : {}),
    }));
  const content: Content[] = items.map((b): Content => {
    if (b.picture) return { image: b.picture.data, width: b.picture.width * 0.75, margin: [0, 6, 0, 8] };
    if (b.rows) {
      const n = b.rows[0].length;
      return {
        table: {
          headerRows: 1,
          widths: Array(n).fill("*"),
          body: b.rows.map((row, i) =>
            row.map((cell) => ({
              text: runs(cell),
              bold: i === 0,
              fillColor: i === 0 ? "#" + navy : i % 2 ? "#EFF5F6" : "#FFFFFF",
              color: i === 0 ? "#FFFFFF" : "#" + navy,
              margin: [1, 3, 1, 3],
            })),
          ),
        },
        layout: "noBorders",
        fontSize: n > 6 ? 8 : 9,
        margin: [0, 5, 0, 10],
      };
    }
    const indent = b.list ? 10 + b.list.depth * 12 : b.quote ? 12 : 0;
    const prefix = b.list ? [text(b.list.number ? b.list.number + ".  " : "•  ")] : [];
    return {
      text: runs([...prefix, ...b.runs]),
      ...(b.destination ? { id: b.destination } : {}),
      ...(b.target ? { linkToDestination: b.target, decoration: "underline" as const } : {}),
      margin: [indent, b.heading ? 9 : 0, 0, b.meta ? 2 : 6],
      fontSize: b.heading ? [22, 16, 13, 12, 11, 11][b.heading - 1] : b.meta ? 9 : b.code ? 9.5 : 10.5,
      bold: !!b.heading,
      italics: b.quote,
      color: "#" + (b.meta ? gray : b.heading && b.heading > 1 ? teal : navy),
      ...(b.heading ? { headlineLevel: b.heading } : {}),
      ...(b.code ? { background: "#EFF5F6" } : {}),
      ...(b.page ? { pageBreak: "before" as const } : {}),
    };
  });
  const doc: TDocumentDefinitions = {
    info: { title: info.title, author: info.company },
    pageSize: "A4",
    pageMargins: [48, 62, 48, 57],
    defaultStyle: { lineHeight: 1.24 },
    content,
    header: {
      text: info.company + "     /     " + info.stamp,
      margin: [48, 25, 48, 0],
      fontSize: 8,
      color: "#" + teal,
      bold: true,
    },
    footer: (n, total) => ({
      columns: [
        { text: info.stamp, link: info.source },
        { text: n + " / " + total, width: 60, alignment: "right" },
      ],
      fontSize: 8,
      color: "#" + gray,
      margin: [48, 14, 48, 0],
    }),
    pageBreakBefore: (node, container) =>
      !!node.headlineLevel && !container.getFollowingNodesOnPage().length && !!container.getNodesOnNextPage().length,
  };
  return engine.createPdf(doc).getBlob();
}

async function word(items: Block[], info: Info) {
  const w = await import("docx");
  const { Paragraph, TextRun, ExternalHyperlink, HeadingLevel, Table, TableRow, TableCell, WidthType } = w;
  function runs(parts: Run[], bold = false, white = false) {
    return parts.flatMap((r) =>
      r.text.split("\n").map((part, i) => {
        const run = new TextRun({
          text: part,
          bold: bold || r.bold,
          italics: r.italic,
          strike: r.strike,
          break: i ? 1 : 0,
          ...(r.code ? { font: "Consolas" } : {}),
          ...(r.link ? { style: "Hyperlink" } : {}),
          ...(white ? { color: "FFFFFF" } : {}),
        });
        return r.link ? new ExternalHyperlink({ link: r.link, children: [run] }) : run;
      }),
    );
  }
  const headings = [
    HeadingLevel.HEADING_1,
    HeadingLevel.HEADING_2,
    HeadingLevel.HEADING_3,
    HeadingLevel.HEADING_4,
    HeadingLevel.HEADING_5,
    HeadingLevel.HEADING_6,
  ];
  const width = { size: 100, type: WidthType.PERCENTAGE };
  const children = items.map((b, index) => {
    if (b.picture) {
      const { width, height, data, alt } = b.picture;
      return new Paragraph({
        children: [
          new w.ImageRun({
            type: "png",
            data,
            transformation: { width, height },
            altText: { name: alt, title: alt, description: alt },
          }),
        ],
      });
    }
    if (b.rows) {
      const n = b.rows[0].length;
      return new Table({
        width,
        layout: w.TableLayoutType.FIXED,
        columnWidths: Array(n).fill(Math.floor(9840 / n)),
        margins: { top: 80, bottom: 80, left: 75, right: 75 },
        rows: b.rows.map(
          (row, i) =>
            new TableRow({
              tableHeader: i === 0,
              children: row.map(
                (cell) =>
                  new TableCell({
                    width: { size: 100 / n, type: WidthType.PERCENTAGE },
                    shading: { fill: i === 0 ? navy : i % 2 ? "EFF5F6" : "FFFFFF" },
                    children: [new Paragraph({ children: runs(cell, i === 0, i === 0), spacing: { after: 0 } })],
                  }),
              ),
            }),
        ),
      });
    }
    const level = Math.min(8, b.list?.depth ?? 0);
    return new Paragraph({
      children: b.destination
        ? [new w.Bookmark({ id: b.destination, children: runs(b.runs) })]
        : b.target
          ? [new w.InternalHyperlink({ anchor: b.target, children: runs(b.runs) })]
          : runs(b.runs),
      pageBreakBefore: b.page,
      heading: b.heading ? headings[b.heading - 1] : undefined,
      keepNext: !!b.heading,
      ...(b.meta ? { style: "InfoLine" } : {}),
      ...(b.quote ? { indent: { left: 340 } } : {}),
      ...(b.list
        ? b.list.number
          ? { numbering: { reference: "steps", level, instance: b.list.group } }
          : { bullet: { level } }
        : {}),
      spacing: { before: b.heading ? 180 : items[index - 1]?.rows ? 145 : 0, after: b.meta ? 40 : 110 },
    });
  });
  const doc = new w.Document({
    title: info.title,
    creator: info.company,
    styles: {
      default: {
        document: { run: { font: "Calibri", size: 22, color: navy } },
        heading1: { run: { bold: true, size: 40, color: navy } },
        heading2: { run: { bold: true, size: 32, color: teal } },
        heading3: { run: { bold: true, size: 26, color: teal } },
      },
      // i18n-ok: nome tecnico dello stile Word
      paragraphStyles: [{ id: "InfoLine", name: "InfoLine", basedOn: "Normal", run: { size: 18, color: gray } }],
    },
    numbering: {
      config: [
        {
          reference: "steps",
          levels: Array.from({ length: 9 }, (_, level) => ({
            level,
            format: w.LevelFormat.DECIMAL,
            text: "%" + (level + 1) + ".",
            alignment: w.AlignmentType.LEFT,
            style: { paragraph: { indent: { left: (level + 1) * 360, hanging: 300 } } },
          })),
        },
      ],
    },
    sections: [
      {
        properties: {
          page: { size: { width: 11906, height: 16838 }, margin: { top: 1280, bottom: 1240, left: 1030, right: 1030 } },
        },
        headers: {
          default: new w.Header({
            children: [
              new Paragraph({
                style: "InfoLine",
                text: info.company + "     /     " + info.stamp + "     ·     " + tr("knowledge.file.copy"),
              }),
            ],
          }),
        },
        footers: {
          default: new w.Footer({
            children: [
              new Paragraph({
                style: "InfoLine",
                children: [
                  new ExternalHyperlink({
                    link: info.source,
                    children: [new TextRun({ text: info.stamp, style: "Hyperlink" })],
                  }),
                  new TextRun({ children: ["      ·      ", w.PageNumber.CURRENT, " / ", w.PageNumber.TOTAL_PAGES] }),
                ],
              }),
            ],
          }),
        },
        children,
      },
    ],
  });
  return w.Packer.toBlob(doc);
}

export async function downloadFile(root: HTMLElement, kind: FileKind, info: Info) {
  const items = await blocks(root);
  const blob = await (kind === "pdf" ? pdf : word)(items, info);
  const url = URL.createObjectURL(blob);
  const a = document.createElement("a");
  a.href = url;
  a.download = info.title.replace(/[\\/:*?"<>|]/g, "-").slice(0, 115) + "." + kind;
  document.body.append(a);
  a.click();
  a.remove();
  setTimeout(() => URL.revokeObjectURL(url), 60_000);
}
