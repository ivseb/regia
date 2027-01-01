import { unzipSync } from "fflate";
import type { Application } from "../../api";
import type { Capability, GraphEdge } from "../../api/eaApi";

import type { Passage } from "../../api/projectBriefApi";
export type { Passage };
export type DocumentText = {
  lines: Passage[];
  tables: number;
  media: number;
  embedded: number;
  comments: number;
};
export type Catalog = { apps: Application[]; capabilities: Capability[]; edges: GraphEdge[] };
export type Candidate = {
  key: string;
  code: string;
  name: string;
  about: string;
  refs: number[];
  match: "code" | "name" | "topic" | "link";
  via?: string;
};
export type Packet = {
  format: "regia.br/1";
  tenant: string;
  scope: "portal" | "internal";
  sources: Passage[];
  apps: Candidate[];
  coverage: Omit<DocumentText, "lines"> & { total: number };
};
const clean = (s: string) => s.replace(/\s+/g, " ").trim();
const fold = (s: string) =>
  s
    .normalize("NFD")
    .replace(/\p{M}/gu, "")
    .toLowerCase()
    .replace(/[^a-z0-9]+/g, " ")
    .trim();
const tokens = (s: string) =>
  fold(s)
    .split(" ")
    .filter((t) => t.length >= 5);
const limit = 600_000;

export function plainText(text: string): DocumentText {
  if (text.length > limit || text.includes("\0")) throw Error("size");
  const lines = text
    .split(/\r\n?|\n/g)
    .flatMap((l) => l.match(/.{1,480}/gu) ?? [])
    .map((text, i) => ({ id: i + 1, text: clean(text) }))
    .filter((x) => x.text);
  return { lines, tables: 0, media: 0, embedded: 0, comments: 0 };
}

// Read the single Word part only. Never resolve relationships, macros or embedded files.
export async function readBrief(file: File): Promise<DocumentText> {
  if (file.size > 16 * 1024 * 1024) throw Error("size");
  if (/\.(md|txt)$/i.test(file.name)) return plainText(await file.text());
  if (!/\.docx$/i.test(file.name)) throw Error("format");
  let media = 0,
    embedded = 0,
    seen = 0,
    entries = 0;
  const part = "word/document.xml";
  const xml = unzipSync(new Uint8Array(await file.arrayBuffer()), {
    filter: (f) => {
      if (++entries > 5000) throw Error("size");
      if (/^word\/media\/[^/]+$/.test(f.name)) media++;
      if (/^word\/embeddings\/[^/]+$/.test(f.name)) embedded++;
      if (f.name !== part) return false;
      if (++seen > 1 || f.originalSize > 8 * 1024 * 1024) throw Error("size");
      return true;
    },
  })[part];
  if (!xml || xml.byteLength > 8 * 1024 * 1024) throw Error("format");
  const raw = new TextDecoder("utf-8", { fatal: true }).decode(xml);
  if (/<!DOCTYPE/i.test(raw)) throw Error("format");
  const doc = new DOMParser().parseFromString(raw, "application/xml");
  const ns = doc.documentElement.namespaceURI;
  const body = doc.getElementsByTagNameNS(ns, "body")[0];
  if (!body || doc.querySelector("parsererror") || doc.documentElement.localName !== "document") throw Error("format");
  const lines: Passage[] = [];
  let size = 0;
  const blocked = new Set(["del", "moveFrom", "drawing", "object", "pict", "txbxContent", "Fallback"]);
  const paragraphs = Array.from(body.getElementsByTagNameNS(ns, "p"));
  if (paragraphs.length > 30000) throw Error("size");
  for (const [i, p] of paragraphs.entries()) {
    let hidden = false;
    for (let el = p.parentElement; el && el !== body; el = el.parentElement) {
      if (blocked.has(el.localName)) {
        hidden = true;
        break;
      }
    }
    if (hidden) continue;
    const runs: string[] = [];
    const walker = doc.createTreeWalker(p, NodeFilter.SHOW_ELEMENT, {
      acceptNode(n) {
        const e = n as Element;
        if (blocked.has(e.localName) || e.localName === "p") return NodeFilter.FILTER_REJECT;
        return e.namespaceURI === ns && ["t", "tab", "br", "cr"].includes(e.localName)
          ? NodeFilter.FILTER_ACCEPT
          : NodeFilter.FILTER_SKIP;
      },
    });
    while (walker.nextNode()) {
      const node = walker.currentNode as Element;
      runs.push(node.localName === "t" ? (node.textContent ?? "") : " ");
    }
    const text = clean(runs.join(""));
    if (!text) continue;
    if ((size += text.length) > limit) throw Error("size");
    lines.push({ id: i + 1, text });
  }
  return {
    lines,
    tables: body.getElementsByTagNameNS(ns, "tbl").length,
    comments: body.getElementsByTagNameNS(ns, "commentReference").length,
    media,
    embedded,
  };
}

// Opt-in only. Do not follow Word relationships or decode active/vector formats.
export async function wordPictures(file: File): Promise<File[]> {
  if (file.size > 16 * 1024 * 1024) throw Error("size");
  let size = 0,
    count = 0,
    entries = 0;
  const images = unzipSync(new Uint8Array(await file.arrayBuffer()), {
    filter: (f) => {
      if (++entries > 5000) throw Error("size");
      if (!/^word\/media\/[^/]+\.(png|jpe?g)$/i.test(f.name)) return false;
      if (++count > 300 || (size += f.originalSize) > 32 * 1024 * 1024) throw Error("size");
      return true;
    },
  });
  const result: File[] = [];
  for (const [name, data] of Object.entries(images)) {
    const png = data[0] === 137 && data[1] === 80 && data[2] === 78 && data[3] === 71;
    const jpeg = data[0] === 255 && data[1] === 216 && data[2] === 255;
    if (png || jpeg) result.push(new File([data.slice()], name.slice(11), { type: png ? "image/png" : "image/jpeg" }));
  }
  return result;
}

export const liveApps = (catalog: Catalog) =>
  catalog.apps.filter((a) => !a.joined_into && !["cancelled", "done", "retired"].includes(a.state_category));
const doubt =
  /\?{1,}|\.{3}|…|xx+|(?:sarà definita|tbc)|da (?:definire|verificare|confermare|chiarire)|\btbd\b|\bto be confirmed\b/i;
const unchanged =
  /\b(?:invariat\w*|nessun\w* (?:impatt|modific)\w*|non (?:\w+ ){0,5}(?:modific|vari|impatt|cambi)\w*|unchanged|no change)\b/i;
const rule =
  /\b(?:dovr\w*|occorre|richied\w*|necessari\w*|si prevede|esclus\w*|eccetto|must|shall|except|obiettivo|objective|variazione|modific\w*|calcol\w*)\b/i;
const law = /(?<![\d/])\b\d{3,4}\s*\/\s*20\d\d\b/g;
export function laws(lines: Passage[]) {
  return [...new Set(lines.flatMap((l) => l.text.match(law) ?? []).map((s) => s.replace(/\s/g, "")))];
}
function weight(l: Passage) {
  return (
    (l.text.match(law) ? 8 : 0) +
    (unchanged.test(l.text) ? 7 : 0) +
    (doubt.test(l.text) ? 5 : 0) +
    (rule.test(l.text) ? 4 : 0) +
    (/\d\s*%|\d+\/\d\b/.test(l.text) ? 3 : 0) +
    (l.text.length >= 48 ? 2 : 0) -
    (l.text.length > 600 ? 2 : 0)
  );
}

// Sparse index over the document. Intersect the catalog with it before asking the model.
// A dependency is supporting context only, never evidence for a change.
export function packet(doc: DocumentText, tenant: string, catalog?: Catalog, highlighted: number[] = []): Packet {
  const { lines, ...info } = doc;
  if (!tenant || !lines.length || lines.length > 30000) throw Error("empty");
  const byID = new Map(lines.map((l) => [l.id, l]));
  const index = new Map<string, number[]>(),
    normalized = new Map<number, string>();
  for (const { id, text } of lines) {
    const s = fold(text);
    normalized.set(id, " " + s + " ");
    for (const word of new Set(s.split(" "))) {
      const rows = index.get(word) ?? [];
      rows.push(id);
      index.set(word, rows);
    }
  }
  const scores = new Map(lines.map((l) => [l.id, weight(l)]));
  const order = (x: number, y: number) => scores.get(y)! - scores.get(x)! || x - y;
  const exact = (term: string) =>
    term.length < 3
      ? []
      : (index.get(term.split(" ")[0]) ?? []).filter((i) => normalized.get(i)!.includes(" " + term + " "));
  const selected = new Map<number, Passage>();
  let size = 0;
  const take = (id: number, term?: string) => {
    const l = byID.get(id);
    if (!l || selected.has(id) || selected.size >= 68) return;
    const at = term ? fold(l.text).indexOf(term) : 0;
    const start = Math.max(0, at - 140);
    const text = (start ? "…" : "") + l.text.slice(start, start + 480) + (start + 480 < l.text.length ? "…" : "");
    if (size + text.length > 16800) return;
    selected.set(id, { id, text });
    size += text.length;
  };
  // Reserve some space for material explicitly selected by the reader.
  // Keep the same overall limits and avoid displacing the project title.
  for (const id of highlighted.slice(0, 12)) take(id);
  const intro = lines.findIndex((l) => l.text.match(law) || /\b(?:scopo|obiettivo|purpose|objective)\b/i.test(l.text));
  if (intro >= 0) for (const l of lines.slice(intro, intro + 20)) take(l.id);
  else for (const l of lines.slice(0, 4)) take(l.id);
  for (const l of lines.filter((l) => doubt.test(l.text) && l.text.length > 45).slice(0, 5)) take(l.id);
  const apps: Candidate[] = [];
  if (catalog) {
    const caps = new Map<string, string[]>();
    for (const c of catalog.capabilities)
      for (const a of c.applications) {
        if (!a.retired) caps.set(a.key, [...(caps.get(a.key) ?? []), c.name]);
      }
    const live = liveApps(catalog);
    const details = (a: Application) => ({
      key: a.key,
      code: a.code ?? "",
      name: a.name,
      about: [...(caps.get(a.key) ?? []), a.description].filter(Boolean).join(" · ").slice(0, 180),
    });
    const matches = live
      .map((a) => {
        const code = fold(a.code ?? ""),
          name = fold(a.name);
        const alias = a.name.includes("-") ? fold(a.name.split(" ")[0]) : "";
        const codeHits = exact(code);
        const term = codeHits.length ? code : exact(name).length ? name : alias;
        const direct = codeHits.length ? codeHits : exact(term);
        const item = details(a);
        const counts = new Map<number, number>();
        if (!direct.length)
          for (const t of new Set(tokens(item.name + " " + item.about))) {
            const refs = index.get(t) ?? [];
            if (refs.length > Math.max(8, lines.length / 6)) continue;
            for (const id of refs) counts.set(id, (counts.get(id) ?? 0) + 1);
          }
        const best = Math.max(0, ...counts.values());
        const refs = direct.length
          ? direct
          : [...counts.keys()].filter((id) => counts.get(id)! >= Math.max(3, best - 1));
        const match: Candidate["match"] = codeHits.length ? "code" : direct.length ? "name" : "topic";
        return {
          id: a.id,
          item,
          match,
          term,
          refs: refs.sort(order),
          score: direct.length ? 100 + direct.length : best,
        };
      })
      .filter((x) => x.refs.length)
      .sort((a, b) => b.score - a.score)
      .slice(0, 18);
    for (const m of matches) {
      const refs = [...new Set([Math.min(...m.refs), ...m.refs.slice(0, 3), Math.max(...m.refs)])];
      for (const id of refs) take(id, m.term);
      const kept = refs
        .sort((a, b) => {
          const rank = (id: number) => {
            const s = byID.get(id)!.text;
            return (rule.test(s) || unchanged.test(s) ? 5 : 0) + (s.length > 60 ? 2 : 0) - (doubt.test(s) ? 1 : 0);
          };
          return rank(b) - rank(a);
        })
        .filter(
          (i) =>
            selected.has(i) &&
            (m.match === "topic" || (" " + fold(selected.get(i)!.text) + " ").includes(" " + m.term + " ")),
        );
      if (kept.length) apps.push({ ...m.item, match: m.match, refs: kept });
    }
    const known = new Map(live.map((a) => [a.id, a]));
    const hits = new Map(matches.map((m) => [m.id, apps.find((a) => a.key === m.item.key)]));
    for (const e of catalog.edges) {
      if (apps.length >= 20) break;
      const hit = hits.get(e.source) ?? hits.get(e.target);
      const near = known.get(hits.has(e.source) ? e.target : e.source);
      if (!hit || hit.match !== "code" || !near || apps.some((a) => a.key === near.key)) continue;
      const terms = new Set(tokens([near.name, ...(caps.get(near.key) ?? [])].join(" ")));
      if (![...terms].some((w) => index.has(w))) continue;
      apps.push({ ...details(near), match: "link", via: hit.key, refs: hit.refs.slice(0, 2) });
    }
  }
  const ranked = [...byID.keys()].sort(order);
  for (const id of ranked.slice(0, 15)) take(id);
  for (let i = 0; i < lines.length; i += Math.ceil(lines.length / 12)) {
    take(
      lines
        .slice(i, i + Math.ceil(lines.length / 12))
        .map((x) => x.id)
        .sort(order)[0],
    );
  }
  for (const id of ranked) take(id);
  return {
    format: "regia.br/1",
    tenant,
    scope: catalog ? "internal" : "portal",
    sources: [...selected.values()].sort((a, b) => a.id - b.id),
    apps,
    coverage: { ...info, total: lines.length },
  };
}

export type ImpactKind = "pending" | "change" | "verify" | "none";
export type Suggestion = {
  key: string;
  ref: number;
  kind: ImpactKind;
  why: string;
  basis: "action" | "mention" | "exclusion";
  generated: boolean;
};
export type Requirement = { ref: number; text: string; test: string };
const narrativeKeys = ["goals", "expected_benefits", "scope_constraints"] as const;
type NarrativeKey = (typeof narrativeKeys)[number];
/** Il campo della richiesta che riceve ciascuna parte del brief (campi creati da modules/demand). */
// i18n-ok: chiavi dei campi della richiesta, dati dell'organizzazione e non testi
export const NARRATIVE_FIELD: Record<NarrativeKey, string> = {
  goals: "obiettivi",
  expected_benefits: "benefici_attesi",
  scope_constraints: "perimetro_vincoli",
};
export type Draft = {
  fields: (Requirement & { key: NarrativeKey })[];
  title: string;
  summary: string;
  driver: string;
  requirements: Requirement[];
  questions: Requirement[];
  impacts: Suggestion[];
  skipped: number;
};

const stringField = (s: unknown, n = 500) => (typeof s === "string" ? clean(s).slice(0, n) : "");
const object = (o: unknown): o is Record<string, unknown> => !!o && typeof o === "object" && !Array.isArray(o);
const items = (a: unknown) => (Array.isArray(a) ? a.filter(object).slice(0, 40) : []);
const positive = (text: string) =>
  (rule.test(text) ||
    /\b(?:aggiorn|adegua|integra|propaga|suddivi|inseri|abilit|implement|update|add|send|change)\w*/i.test(text)) &&
  text.length >= 24;
function hasTerm(source: string, term: string) {
  return term.length >= 3 && (" " + fold(source) + " ").includes(" " + fold(term) + " ");
}
function mentioned(a: Candidate, text: string) {
  if (a.match === "code") return hasTerm(text, a.code);
  if (a.match === "name")
    return (
      (hasTerm(text, a.name) && (positive(text) || fold(text) === fold(a.name))) ||
      (a.name.includes("-") && hasTerm(text, a.name.split(" ")[0]))
    );
  return false;
}

// An imported suggestion is untrusted. Resolve the visible app again in the
// current organization. IDs, owners and write permissions never come from the file.
export function readPacket(value: unknown, tenant: string, catalog?: Catalog): Packet {
  if (
    !object(value) ||
    value.format !== "regia.br/1" ||
    !tenant ||
    value.tenant !== tenant ||
    value.scope !== (catalog ? "internal" : "portal") ||
    !Array.isArray(value.sources) ||
    !value.sources.length ||
    value.sources.length > 68 ||
    !Array.isArray(value.apps) ||
    value.apps.length > 20 ||
    (!catalog && value.apps.length) ||
    !object(value.coverage)
  )
    throw Error("scope");
  const sourceIds = new Map<number, string>();
  let total = 0;
  for (const s of value.sources) {
    if (
      !Number.isSafeInteger(s.id) ||
      s.id < 1 ||
      sourceIds.has(s.id) ||
      !stringField(s.text) ||
      s.text.length > 482 ||
      (total += s.text.length) > 16800
    )
      throw Error("source");
    sourceIds.set(s.id, s.text);
  }
  const visible = new Map((catalog ? liveApps(catalog) : []).map((a) => [a.key, a]));
  const keys = new Set<string>();
  for (const a of value.apps) {
    const app = visible.get(a.key);
    if (
      !app ||
      keys.has(a.key) ||
      app.name !== a.name ||
      (app.code ?? "") !== a.code ||
      typeof a.about !== "string" ||
      a.about.length > 180 ||
      (a.via !== undefined && typeof a.via !== "string") ||
      !["code", "name", "topic", "link"].includes(a.match) ||
      !Array.isArray(a.refs) ||
      !a.refs.length ||
      a.refs.length > 6 ||
      !a.refs.every(
        (r: number) =>
          sourceIds.has(r) &&
          (["link", "topic"].includes(a.match) ||
            mentioned(a, sourceIds.get(r)!) ||
            (a.match === "name" && hasTerm(sourceIds.get(r)!, a.name))),
      )
    )
      throw Error("catalog");
    keys.add(a.key);
  }
  const coverage = value.coverage;
  for (const k of ["total", "tables", "comments", "media", "embedded"]) {
    if (!Number.isSafeInteger(coverage[k]) || Number(coverage[k]) < 0) throw Error("coverage");
  }
  // Do not forward extra properties from an imported file.
  return {
    format: "regia.br/1",
    tenant,
    scope: catalog ? "internal" : "portal",
    sources: [...sourceIds].map(([id, text]) => ({ id, text })),
    apps: value.apps.map(({ key, code, name, about, refs, match, via }) => ({
      key,
      code,
      name,
      about,
      refs,
      match,
      via,
    })),
    coverage: {
      total: Number(coverage.total),
      media: Number(coverage.media),
      embedded: Number(coverage.embedded),
      comments: Number(coverage.comments),
      tables: Number(coverage.tables),
    },
  };
}

// Only explicit, cited actions may be suggested as changes. Every actual
// creation still requires a selection, and starts pending in the normal workflow.
/** `reasons` sono le motivazioni dell'organizzazione: una che non c'è non si propone. */
export function review(packet: Packet, response?: unknown, reasons: string[] = []): Draft {
  if (response !== undefined && (!object(response) || !stringField(response.title))) throw Error("answer");
  const raw = object(response) ? response : {};
  const source = new Map(packet.sources.map((s) => [s.id, s.text]));
  let skipped = 0;
  const list = (val: unknown, n: number) =>
    items(val)
      .flatMap((r) => {
        const ref = typeof r.ref === "number" ? r.ref : NaN,
          text = stringField(r.text);
        if (!source.has(ref) || !text) {
          skipped++;
          return [];
        }
        return [{ ref, text, test: stringField(r.test) }];
      })
      .slice(0, n);
  const hits = new Map<string, Suggestion>();
  for (const h of items(raw.impacts)) {
    const key = stringField(h.key, 64);
    const candidates = packet.apps.filter((a) => a.key === key || (a.code && a.code === key));
    const a = candidates.length === 1 ? candidates[0] : undefined;
    const ref = typeof h.ref === "number" ? h.ref : NaN,
      why = stringField(h.why),
      kind = stringField(h.kind);
    if (
      !a ||
      hits.has(a.key) ||
      !why ||
      !a.refs.includes(ref) ||
      !source.has(ref) ||
      !["pending", "none", "verify", "change"].includes(kind)
    ) {
      skipped++;
      continue;
    }
    const text = source.get(ref)!;
    const direct = mentioned(a, text);
    if (!direct) {
      skipped++;
      continue;
    }
    const negative = unchanged.test(text);
    const action = positive(text) && !doubt.test(text);
    if (
      (kind === "change" && (negative || !action)) ||
      (kind === "none" && !negative) ||
      (negative && kind !== "none" && kind !== "verify")
    ) {
      skipped++;
      continue;
    }
    hits.set(a.key, {
      key: a.key,
      ref,
      why,
      kind: kind as ImpactKind,
      generated: true,
      basis: negative ? "exclusion" : action ? "action" : "mention",
    });
  }
  for (const a of packet.apps) {
    if (hits.has(a.key)) continue;
    const refs = a.refs.filter((r) => mentioned(a, source.get(r) ?? ""));
    if (!refs.length) continue;
    const ref = refs[0],
      text = source.get(ref)!;
    const exclusion = unchanged.test(text);
    hits.set(a.key, {
      key: a.key,
      ref,
      why: "",
      kind: exclusion ? "verify" : "pending",
      generated: false,
      basis: exclusion ? "exclusion" : positive(text) && !doubt.test(text) ? "action" : "mention",
    });
  }
  const requirements = list(raw.requirements, 7),
    questions = list(raw.questions, 5);
  const fields: Draft["fields"] = [];
  for (const field of items(raw.fields)) {
    const key = field.key as NarrativeKey;
    if (!narrativeKeys.includes(key) || fields.some((f) => f.key === key)) {
      skipped++;
      continue;
    }
    const row = list([field], 1)[0];
    if (row) fields.push({ ...row, key });
  }
  const driver = stringField(raw.driver, 24);
  return {
    title: stringField(raw.title),
    summary: stringField(raw.summary, 2000),
    driver: reasons.includes(driver) ? driver : "",
    requirements,
    fields,
    questions,
    impacts: [...hits.values()],
    skipped,
  };
}
