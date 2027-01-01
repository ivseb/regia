// Controllo dei commenti: la storia interna del lavoro non entra nel codice (AGENTS.md, «Commenti»).
//
// Nei commenti di .go, .ts, .tsx e .mjs segnala:
//   1. sigle di rilievi o proposte: una lettera tra A–G e J–N seguita da un numero (come «G12» o «K1»);
//   2. le ondate di lavoro: «ondata 3», «seconda ondata», «ondata «semplicità»», «wave 2»;
//   3. le proposte numerate: «proposta 9»;
//   4. le verifiche e le valutazioni di usabilità citate come origine di una modifica;
//   5. i rimandi a documenti che non sono nel repository: un file .md che non esiste, oppure un «§»
//      senza un documento del repository o uno standard (RFC, licenza…) nello stesso commento;
//   6. i percorsi dei gestori Go spostati o rimossi.
// La storia sta in git. Un commento spiega perché il codice fa quello che fa, non quando e per chi
// è stato scritto.
//
// Un'eccezione motivata si segna con `history-ok: motivo` sulla stessa riga o su quella prima.
//
//   node scripts/check-comments.mjs            controlla tutti i file del repository (esce con errore se ce n'è)
//   node scripts/check-comments.mjs file…      controlla solo i file indicati
import { execFileSync } from "node:child_process";
import { readFileSync } from "node:fs";
import { basename, dirname, relative, resolve } from "node:path";
import { fileURLToPath } from "node:url";

const root = resolve(dirname(fileURLToPath(import.meta.url)), "..");
const SELF = "scripts/check-comments.mjs";

/** Estrae i commenti dal codice, saltando stringhe, caratteri e letterali regex. */
export function extractComments(code, lang) {
  const out = [];
  const ts = lang !== "go";
  let line = 1;
  let i = 0;
  let prev = ""; // ultimo carattere significativo, per riconoscere i letterali regex
  let prevWord = "";
  const templates = []; // profondità delle graffe aperte in ogni `${`
  const n = code.length;
  const add = (startLine, text) => out.push({ line: startLine, text });

  while (i < n) {
    const c = code[i];
    const d = code[i + 1];
    if (c === "\n") {
      line++;
      i++;
      continue;
    }
    if (c === "/" && d === "/") {
      let j = i + 2;
      while (j < n && code[j] !== "\n") j++;
      add(line, code.slice(i + 2, j));
      i = j;
      continue;
    }
    if (c === "/" && d === "*") {
      const end = code.indexOf("*/", i + 2);
      const j = end < 0 ? n : end;
      const body = code.slice(i + 2, j);
      body.split("\n").forEach((l, k) => add(line + k, l));
      line += body.split("\n").length - 1;
      i = end < 0 ? n : j + 2;
      continue;
    }
    if (c === '"' || c === "'" || (c === "`" && !ts)) {
      // Le stringhe non vanno a capo: dopo un errore (apostrofo nel testo JSX) si riparte dalla riga dopo.
      const raw = c === "`";
      let j = i + 1;
      while (j < n && code[j] !== c && (raw || code[j] !== "\n")) {
        if (code[j] === "\n") line++;
        j += !raw && code[j] === "\\" ? 2 : 1;
      }
      i = code[j] === c ? j + 1 : j;
      prev = '"';
      continue;
    }
    if (c === "`") {
      let j = i + 1;
      let opened = false;
      while (j < n && code[j] !== "`") {
        if (code[j] === "\n") line++;
        if (code[j] === "\\") j++;
        else if (code[j] === "$" && code[j + 1] === "{") {
          templates.push(0);
          opened = true;
          j += 2;
          break;
        }
        j++;
      }
      i = opened ? j : j + 1;
      prev = '"';
      continue;
    }
    if (ts && templates.length) {
      if (c === "{") templates[templates.length - 1]++;
      if (c === "}") {
        if (templates[templates.length - 1] === 0) {
          templates.pop();
          // Si torna dentro il template, dopo la graffa che chiude l'espressione.
          let j = i + 1;
          let opened = false;
          while (j < n && code[j] !== "`") {
            if (code[j] === "\n") line++;
            if (code[j] === "\\") j++;
            else if (code[j] === "$" && code[j + 1] === "{") {
              templates.push(0);
              opened = true;
              j += 2;
              break;
            }
            j++;
          }
          i = opened ? j : j + 1;
          prev = '"';
          continue;
        }
        templates[templates.length - 1]--;
      }
    }
    if (
      c === "/" &&
      ts &&
      (prev === "" ||
        /[(,=:[!&|?{};+\-*%>~^]/.test(prev) ||
        /^(return|typeof|case|in|of|void|yield|await)$/.test(prevWord))
    ) {
      let j = i + 1;
      let cls = false;
      while (j < n && code[j] !== "\n" && (cls || code[j] !== "/")) {
        if (code[j] === "\\") j++;
        else if (code[j] === "[") cls = true;
        else if (code[j] === "]") cls = false;
        j++;
      }
      i = code[j] === "/" ? j + 1 : j;
      prev = '"';
      continue;
    }
    if (!/\s/.test(c)) {
      if (/[\w$]/.test(c)) {
        let j = i;
        while (j < n && /[\w$]/.test(code[j])) j++;
        prevWord = code.slice(i, j);
        prev = "a";
        i = j;
        continue;
      }
      prev = c;
      prevWord = "";
    }
    i++;
  }
  return out;
}

const TAG = /\b([A-GJ-N])([1-9]\d{0,2})\b/g;
// Sigle che non sono rilievi: formati di carta e il modello C4.
const NOT_TAGS = new Set(["A3", "A4", "A5", "C4"]);
const ORDINALS = "prima|seconda|terza|quarta|quinta|sesta|settima|ottava|nona|decima";
const WAVE = new RegExp(`\\bondat[ae]\\s+(?:\\d+|«)|\\b(?:${ORDINALS})\\s+ondata\\b|\\bwave\\s+\\d`, "i");
const PROPOSAL = /\bpropost[ae]\s+\d+|\bproposal\s+#?\d+/i;
const USABILITY = /\b(?:verifica|valutazione|rilievi?|giro)\s+di\s+usabilità(?![\p{L}\d])/iu;
// Un documento citato con la sua sezione («demand.md §7») o un file della cartella replica/, che non è nel repository.
const DOC_SECTION = /([\w./-]+\.md)\s*§/g;
const HANDLER_PATH = /\binternal\/api\/[\w./-]+\.go\b/g;
const REPLICA = /\breplica\/[\w./-]+/;
// Chi cita uno standard o una licenza può rimandare ai suoi paragrafi con «§».
const STANDARD = /\bRFC\s*\d+|\b(?:A?GPL|MIT|ISO|NIST|OWASP|PCI)\b/;

/**
 * Cerca nei commenti la storia interna. `docExists(path)` dice se un documento citato è nel repository.
 * I commenti di righe consecutive si leggono insieme: un «§» può rimandare a un documento nominato prima.
 */
export function findHistory(code, lang, docExists = () => true) {
  const comments = extractComments(code, lang);
  const lines = code.split("\n");
  const exempt = (n) =>
    /history-ok:/.test(lines[n - 1] ?? "") || /^\s*(\/\/|\/\*|\*)[^\n]*history-ok:/.test(lines[n - 2] ?? "");
  // Un solo risultato per riga, con tutti i motivi.
  const byLine = new Map();
  const flag = (n, kind, text) => {
    if (exempt(n)) return;
    const hit = byLine.get(n) ?? { line: n, kinds: [], text: text.trim().replace(/\s+/g, " ").slice(0, 80) };
    if (!hit.kinds.includes(kind)) hit.kinds.push(kind);
    byLine.set(n, hit);
  };

  // Blocchi di commenti su righe consecutive: un «§» può rimandare a un documento nominato prima.
  const blocks = [];
  for (const c of comments) {
    const last = blocks[blocks.length - 1];
    if (last && c.line - last.lines[last.lines.length - 1].line <= 1) last.lines.push(c);
    else blocks.push({ lines: [c] });
  }

  for (const b of blocks) {
    const blockText = b.lines.map((l) => l.text).join("\n");
    const hasStandard = STANDARD.test(blockText);
    const hasDoc = [...blockText.matchAll(DOC_SECTION)].length > 0;
    for (const { line: n, text } of b.lines) {
      if ([...text.matchAll(TAG)].some((m) => !NOT_TAGS.has(m[0]))) flag(n, "tag", text);
      if (WAVE.test(text)) flag(n, "wave", text);
      if (PROPOSAL.test(text)) flag(n, "proposal", text);
      if (USABILITY.test(text)) flag(n, "usability", text);
      if ([...text.matchAll(DOC_SECTION)].some((m) => !docExists(m[1])) || REPLICA.test(text))
        flag(n, "document", text);
      for (const [path] of text.matchAll(HANDLER_PATH)) {
        if (!docExists(path)) flag(n, "handler", text);
      }
      if (text.includes("§") && !hasStandard && !hasDoc) flag(n, "section", text);
    }
  }
  return [...byLine.values()].sort((a, b) => a.line - b.line);
}

function trackedFiles() {
  const out = execFileSync("git", ["ls-files", "-z"], { cwd: root, maxBuffer: 1 << 26 }).toString("utf8");
  return out.split("\0").filter(Boolean);
}

function langOf(file) {
  if (file.endsWith(".go")) return "go";
  if (/\.(tsx?|mjs)$/.test(file) && !file.endsWith(".d.ts")) return "ts";
  return null;
}

if (import.meta.url === `file://${process.argv[1]}`) {
  const tracked = trackedFiles();
  // Un documento esiste se il suo percorso, o la parte finale del percorso, è tra i file del repository.
  const known = new Set();
  for (const f of tracked) {
    const parts = f.split("/");
    for (let k = 0; k < parts.length; k++) known.add(parts.slice(k).join("/"));
  }
  const docExists = (ref) => known.has(ref.replace(/^\.\//, ""));
  const args = process.argv.slice(2).map((f) => relative(root, resolve(f)));
  const files = (args.length ? args : tracked).filter((f) => f !== SELF && langOf(f));
  let total = 0;
  for (const f of files) {
    const hits = findHistory(readFileSync(resolve(root, f), "utf8"), langOf(f), docExists);
    for (const h of hits) console.log(`${f}:${h.line}: [${h.kinds.join(",")}] ${h.text}`);
    total += hits.length;
  }
  if (total) {
    console.error(
      `\n${total} commenti con riferimenti interni o percorsi non validi. Togli la sigla, l'ondata o il rimando e tieni la spiegazione; ` +
        "per un caso legittimo scrivi `history-ok: motivo` sulla riga o su quella prima.",
    );
    process.exit(1);
  }
  console.log(`Commenti e riferimenti verificati (${files.length} file).`);
}
