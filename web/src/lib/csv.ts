// Lettura dei file CSV scelti da una persona.

/** Legge un CSV con virgolette; il separatore (virgola, punto e virgola o tab) si riconosce dalla prima riga. */
export function parseCsv(src: string): string[][] {
  const text = src.replace(/^﻿/, "");
  const first = text.split(/\r?\n/, 1)[0] ?? "";
  const sep = [",", ";", "\t"].map((s) => [s, first.split(s).length] as const).sort((a, b) => b[1] - a[1])[0][0];
  const rows: string[][] = [];
  let row: string[] = [];
  let cell = "";
  let quoted = false;
  for (let i = 0; i < text.length; i++) {
    const ch = text[i];
    if (quoted) {
      if (ch === '"' && text[i + 1] === '"') {
        cell += '"';
        i++;
      } else if (ch === '"') quoted = false;
      else cell += ch;
    } else if (ch === '"') quoted = true;
    else if (ch === sep) {
      row.push(cell);
      cell = "";
    } else if (ch === "\n" || ch === "\r") {
      if (ch === "\r" && text[i + 1] === "\n") i++;
      row.push(cell);
      cell = "";
      if (row.some((c) => c.trim() !== "")) rows.push(row);
      row = [];
    } else cell += ch;
  }
  row.push(cell);
  if (row.some((c) => c.trim() !== "")) rows.push(row);
  return rows;
}

/** Il testo di un file CSV. Excel in italiano salva spesso con i caratteri di Windows: senza riconoscerli le accentate si perdono. */
export function decodeCsv(bytes: ArrayBuffer): string {
  try {
    return new TextDecoder("utf-8", { fatal: true }).decode(bytes);
  } catch {
    return new TextDecoder("windows-1252").decode(bytes);
  }
}

/** Vero per un file Excel (.xlsx): è un archivio, non un testo. */
export function isWorkbook(bytes: ArrayBuffer): boolean {
  const b = new Uint8Array(bytes.slice(0, 2));
  return b[0] === 0x50 && b[1] === 0x4b;
}
