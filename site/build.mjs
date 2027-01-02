// Genera site/dist: home e installazione in italiano e inglese, e la documentazione resa
// dai file docs/**/*.md letti al momento della build (niente testo copiato a mano).
//
//   node build.mjs                 base /regia/ (GitHub Pages)
//   SITE_BASE=/ node build.mjs     base alla radice, per provare in locale
//
import { execFileSync } from "node:child_process";
import { portal, navigation } from "./portal.mjs";
import { catalogs } from "./catalog.mjs";
import { copyMedia, offlineManual, publish } from "./publish.mjs";

import fs from "node:fs";
import path from "node:path";
import { fileURLToPath } from "node:url";
import { Marked } from "marked";
import { it, en, REPO } from "./content.mjs";
import { landing, MODULE_KEYS } from "./landing.mjs";

const HERE = path.dirname(fileURLToPath(import.meta.url));
const ROOT = path.resolve(HERE, "..");
const DOCS = path.join(ROOT, "docs");
const DIST = path.join(HERE, "dist");
const STATIC = path.join(HERE, "static");

// Base dei percorsi: il sito sta sotto /regia/ su GitHub Pages.
const BASE = normalizeBase(process.env.SITE_BASE ?? "/regia/");
const ORIGIN = "https://ivseb.github.io";
const EXCLUDED_DOCS = new Set(["sso-kanidm"]);
const DOCS_DIR = "documentazione";

function normalizeBase(b) {
  if (!b.startsWith("/")) b = "/" + b;
  if (!b.endsWith("/")) b += "/";
  return b;
}
const url = (p = "") => BASE + p;
const esc = (s) => String(s).replace(/&/g, "&amp;").replace(/</g, "&lt;").replace(/>/g, "&gt;").replace(/"/g, "&quot;");
// `codice` nei testi del sito.
const inline = (s) => esc(s).replace(/`([^`]+)`/g, "<code>$1</code>");

/* ------------------------------------------------------------------ documenti */

function walk(dir) {
  const out = [];
  for (const ent of fs.readdirSync(dir, { withFileTypes: true })) {
    const p = path.join(dir, ent.name);
    if (ent.isDirectory()) out.push(...walk(p));
    else out.push(p);
  }
  return out;
}

function plainText(md) {
  return md
    .replace(/!\[([^\]]*)\]\([^)]*\)/g, "$1")
    .replace(/\[([^\]]*)\]\([^)]*\)/g, "$1")
    .replace(/[`*_>#]/g, "")
    .replace(/\s+/g, " ")
    .trim();
}

// Guide pratiche: docs/guide/ (italiano) e docs/guide/en/ (inglese), un capitolo per file «NN-nome.md».
const isHandsOn = (key) => key.startsWith("guide/");
const handsLang = (key) => (key.startsWith("guide/en/") ? "en" : "it");

function loadDocs() {
  const docs = new Map(); // chiave -> { key, file, md, title, description }
  const assets = []; // file non markdown di docs/ (immagini)
  for (const file of walk(DOCS)) {
    const rel = path.relative(DOCS, file).split(path.sep).join("/");
    if (!rel.endsWith(".md")) {
      if (/\.(png|jpe?g|gif|svg|webp|mp4|vtt)$/i.test(rel)) assets.push(rel);
      continue;
    }
    const key = rel.slice(0, -3);
    if (EXCLUDED_DOCS.has(key)) continue;
    const md = fs.readFileSync(file, "utf8");
    const h1 = md.match(/^#\s+(.+?)\s*$/m);
    const title = plainText(h1 ? h1[1] : key);
    const para = md
      .split(/\n{2,}/)
      .map((b) => b.trim())
      .find((b) => b && !/^(#|\||```|>|[-*]\s|\d+\.\s)/.test(b) && !(isHandsOn(key) && /^(\*[^*]|\[!\[)/.test(b)));
    // Descrizione: il primo paragrafo, tagliato a fine parola entro 180 caratteri (con «…»).
    const full = para ? plainText(para) : "";
    const cut = full.length > 180 ? full.slice(0, 180).replace(/\s+\S*$/, "").replace(/[,;:.\s]+$/, "") + "…" : full;
    const description = cut;
    docs.set(key, { key, file, rel, md, title, description });
  }
  return { docs, assets };
}

const { docs, assets: docAssets } = loadDocs();

// Guide raggruppate per argomento, nell'ordine in cui si mostrano (menu laterale e indice). Una guida
// nuova che non è in nessun gruppo finisce in «Altre guide», in fondo: va aggiunta qui.
const GUIDE_GROUPS = [
  ["start", ["how-it-works", "whats-new", "operations", "import"]],
  ["access", ["organization-chart", "corporate-identity", "access-review", "config-owners", "four-eyes", "admin-ex-officio", "impersonate-user", "changelog", "confidentiality"]],
  ["ai", ["ai", "ai-mcp"]],
  ["process", ["approvals", "assessments", "automations", "ready-actions", "restore-version", "org-notices", "company-calendar"]],
  ["devsecops", ["devsecops", "security-posture", "releases", "test-management", "vulnerabilities", "vulnerability-prep", "pipeline-integration", "renovate-integration", "devsecops-api"]],
  ["connectors", ["devsecops-github", "devsecops-gitlab", "devsecops-gitea", "devsecops-servicenow", "devsecops-alm", "devsecops-sonar", "kanidm-integration"]],
  ["grc", ["continuity"]],
  ["reference", ["api", "api-test", "api-access", "api-webhook", "budget-api", "benchmark", "license", "dependency-licenses"]],
];
const GUIDE_ORDER = GUIDE_GROUPS.flatMap(([, keys]) => keys);
// Una riga per guida nell'indice (il primo paragrafo di alcune guide è tecnico). Chi non è qui usa
// la descrizione presa dal documento.
const GUIDE_BLURB = {
  "how-it-works": "Lo schema degli oggetti, chi li usa e il glossario dei termini.",
  novita: "Che cosa è cambiato, dal più recente.",
  operativo: "Backup, ripristino, aggiornamenti, chiavi e controlli di salute.",
  import: "Portare in Regia progetti da Jira, YouTrack o un foglio di calcolo.",
  "organization-chart": "Reparti, responsabili e chi dà i pareri: a mano o da un file.",
  "corporate-identity": "Accesso con il login aziendale, gruppi dell'IdP e SCIM.",
  "access-review": "Campagne di revisione, scadenze e accessi alle applicazioni.",
  "config-owners": "Chi configura cosa: responsabili per area e per oggetto, permessi dei requisiti e di DevSecOps.",
  "four-eyes": "Modifiche sensibili che un secondo responsabile approva prima che entrino in vigore.",
  "admin-ex-officio": "Chi amministra può fare tutto, d'ufficio: con la motivazione, l'avviso e l'audit.",
  "impersonate-user": "Chi amministra entra nei panni di un'altra persona per mostrare che cosa vede e che cosa può fare.",
  "changelog": "Chi ha cambiato cosa nella configurazione, in frasi, e le ultime modifiche di ogni pagina.",
  riservatezza: "Richieste riservate: chi le vede e dove restano nascoste.",
  ai: "Fornitori, livelli, budget, assistente e funzioni dell'AI.",
  "ai-mcp": "Collegare Claude Desktop, Claude Code o un IDE con il server MCP.",
  approvazioni: "Chi approva cosa, sostituti per assenza e passi fermi da riassegnare.",
  automazioni: "Regole che scattano su un campo, su una data o a calendario.",
  "ready-actions": "Poche domande per le modifiche più frequenti, con l'anteprima prima di confermare.",
  "restore-version": "Tornare a una versione precedente di un processo, di chi approva o di un'impostazione.",
  "org-notices": "Avvisare un gruppo quando una richiesta entra in una fase.",
  "company-calendar": "Chiusure aziendali, santo patrono per sede e giorni lavorativi diversi.",
  valutazioni: "Valutazioni sulla richiesta o sul progetto, e come passare da un modello all'altro.",
  devsecops: "Le pagine, una per domanda: il cruscotto, i rami, i rilasci, gli ambienti e le vulnerabilità.",
  rilasci: "Pagina del rilascio, note, «In produzione dal…» e certificazione.",
  "test-management": "Piano dei test, cicli, esecuzione e migrazione da ALM.",
  vulnerabilita: "Triage, correzioni giudicate, azioni consentite, Renovate e campagne.",
  "security-posture": "Che cosa sapere e decidere sulla sicurezza delle applicazioni, in una pagina.",
  "vulnerability-prep": "Cosa manca, applicazione per applicazione, perché Regia veda le vulnerabilità.",
  "pipeline-integration": "Il workflow riusabile, il gate di rilascio e le azioni avviate da Regia nel CI.",
  "renovate-integration": "Renovate con le regole della sicurezza e le pull request dei robot.",
  "devsecops-api": "Inviare rilasci, controlli, SBOM e commit da qualunque pipeline.",
  "devsecops-github": "Leggere rilasci, deployment e controlli da GitHub.",
  "devsecops-gitlab": "Leggere rilasci e artefatti da GitLab.",
  "devsecops-gitea": "Leggere rilasci e commit da Gitea o Forgejo.",
  "devsecops-servicenow": "Incidenti e change da ServiceNow, in sola lettura.",
  "devsecops-alm": "Test set e difetti da ALM/Quality Center, in sola lettura.",
  "devsecops-sonar": "Quality gate e metriche da SonarQube, in sola lettura.",
  "kanidm-integration": "Accesso unico con Kanidm via OIDC, con i gruppi.",
  continuita: "BIA, RTO e RPO, incoerenze sul grafo e test di resilienza.",
  api: "Le API per i sistemi esterni: token, ruoli macchina, errori e indice per area.",
  "api-test": "Mandare i risultati JUnit dei test automatici.",
  "api-access": "SCIM e import degli account delle applicazioni.",
  "api-webhook": "Webhook in uscita firmati e webhook in arrivo dai connettori.",
  "budget-api": "L'API del budget gerarchico.",
  benchmark: "Tempi misurati con un milione di elementi per organizzazione.",
  licenza: "La licenza di Regia (AGPL-3.0).",
  "dependency-licenses": "Le licenze delle librerie usate.",
};
// Note per sviluppatori raggruppate per area (stesso principio: una nota nuova va aggiunta qui).
const DEV_GROUPS = [
  ["d_base", ["development", "fiscal-year", "interface", "texts-and-languages", "language-labels", "test", "organizations", "first-setup", "guided-tour", "single-person-model", "sandbox"]],
  ["d_access", ["access", "corporate-identity", "access-review", "confidentiality"]],
  ["d_demand", ["demand", "request-path", "governance", "portfolio-control-room", "portal-catalog", "scorecard-catalog", "budget-link"]],
  ["d_process", ["guided-processes", "sentence-rules", "automations", "involve-team", "guided-path-map", "versions-in-force", "delegated-configuration", "who-approves", "substitutes", "reassign-step", "config-owners", "four-eyes", "ready-actions", "restore-version", "config-log", "org-notices"]],
  ["d_work", ["projects", "project-assessments", "work", "board-team", "work-types", "timesheet-approvals", "company-calendar"]],
  ["d_devsecops", ["devsecops", "element-commits", "requirements", "test-management"]],
  ["d_grc", ["grc", "living-controls", "dpo-view", "auditor-space", "continuity"]],
  ["d_arch", ["enterprise-architecture", "knowledge", "knowledge-blocks"]],
  ["d_ai", ["ai"]],
];
function ordered() {
  const guides = [], dev = [];
  for (const d of docs.values()) {
    if (isHandsOn(d.key)) continue; // le guide pratiche hanno il loro elenco (HANDS)
    (d.key === "development" || d.key.startsWith("development/") ? dev : guides).push(d);
  }
  const gi = (k) => { const i = GUIDE_ORDER.indexOf(k); return i < 0 ? 999 : i; };
  guides.sort((a, b) => gi(a.key) - gi(b.key) || a.title.localeCompare(b.title, "it"));
  // «Per sviluppatori»: prima l'indice (development.md), poi gli argomenti nell'ordine in cui lo stesso indice li elenca.
  const index = docs.get("development");
  const seen = new Map();
  if (index) {
    let n = 0;
    for (const m of index.md.matchAll(/\]\((sviluppo\/[^)#\s]+)\.md/g)) if (!seen.has(m[1])) seen.set(m[1], n++);
  }
  const di = (k) => (k === "development" ? -1 : seen.has(k) ? seen.get(k) : 999);
  dev.sort((a, b) => di(a.key) - di(b.key) || a.title.localeCompare(b.title, "it"));
  return { guides, dev };
}
const { guides: GUIDES, dev: DEVDOCS } = ordered();
// Documenti divisi nei gruppi (vuoti esclusi), più «Altre…» per quelli non assegnati.
function sections(list, groups, prefix, otherId) {
  const byKey = new Map(list.map((d) => [d.key, d]));
  const all = new Set(groups.flatMap(([, keys]) => keys.map((k) => prefix + k)));
  const out = groups.map(([id, keys]) => ({ id, docs: keys.map((k) => byKey.get(prefix + k)).filter(Boolean) })).filter((g) => g.docs.length);
  const rest = list.filter((d) => !all.has(d.key));
  if (rest.length) out.push({ id: otherId, docs: rest });
  return out;
}
const GUIDE_SECTIONS = sections(GUIDES, GUIDE_GROUPS, "", "other");
// Le chiavi delle note sono «sviluppo/<nome>»; l'indice per sviluppatori è «sviluppo».
const DEV_SECTIONS = sections(DEVDOCS, DEV_GROUPS.map(([id, keys]) => [id, keys.map((k) => (k === "development" ? k : "development/" + k))]), "", "d_other");


// Guide pratiche: capitoli in italiano sotto documentazione/guide/, in inglese sotto en/documentation/guides/.
const HANDS_DIR = { it: `${DOCS_DIR}/guide/`, en: "en/documentation/guides/" };
const isReadme = (key) => /^guide\/(en\/)?README$/.test(key);
const docPath = (key) => {
  if (isReadme(key)) return P[handsLang(key)].docs;
  if (isHandsOn(key)) return HANDS_DIR[handsLang(key)] + key.replace(/^guide\/(en\/)?/, "") + "/";
  return `${DOCS_DIR}/${key}/`;
};
const docUrl = (key) => url(docPath(key)) + (isReadme(key) ? (handsLang(key) === "en" ? "#hands-on" : "#guide-pratiche") : "");

// Capitoli delle guide pratiche per lingua, in ordine di numero.
const HANDS = { it: [], en: [] };
for (const d of docs.values()) {
  if (!isHandsOn(d.key) || isReadme(d.key)) continue;
  const m = path.posix.basename(d.key).match(/^(\d+)-/);
  d.num = m ? Number(m[1]) : 999;
  d.meta = (d.md.match(/^#\s+.*\n+\*([^*\n][^\n]*)\*\s*$/m) ?? [])[1] ?? "";
  d.slug = d.key.replace(/^guide\/(en\/)?/, "");
  const img = d.md.match(/!\[[^\]]*\]\(([^)\s]+\.jpe?g)\)/i);
  d.cover = img ? img[1] : "";
  HANDS[handsLang(d.key)].push(d);
}
for (const l of ["it", "en"]) HANDS[l].sort((a, b) => a.num - b.num || a.key.localeCompare(b.key));
const sourceUrl = (rel) => `${REPO}/blob/main/${rel}`;

// Risolve un link o un'immagine di un documento. Restituisce { kind, href }.
function resolveHref(href, fromKey) {
  if (/^[a-z][a-z0-9+.-]*:/i.test(href)) return { kind: "external", href };
  if (href.startsWith("#")) return { kind: "anchor", href };
  const [p, hash] = splitHash(href);
  const fromDir = path.posix.dirname(`docs/${fromKey}.md`);
  const target = path.posix.normalize(path.posix.join(fromDir, decodeURI(p)));
  if (target.startsWith("..")) return { kind: "none" };
  if (target === "replica" || target.startsWith("replica/")) return { kind: "none" };
  if (target.startsWith("docs/") && target.endsWith(".md")) {
    const key = target.slice(5, -3);
    return docs.has(key) ? { kind: "page", href: docUrl(key) + hash } : { kind: "none" };
  }
  if (target.startsWith("docs/")) {
    const rel = target.slice(5);
    if (rel==="openapi/") return {kind:"page",href:url("developers/api/")};
    if (/^openapi\/[\w-]+\.json$/.test(rel)) return {kind:"page",href:url("developers/api/"+path.basename(rel,".json")+"/")};
    if (docAssets.includes(rel)) return { kind: "asset", href: url(`${DOCS_DIR}/${rel}`) };
    return { kind: "none" };
  }
  const isDir = p.endsWith("/") || (fs.existsSync(path.join(ROOT, target)) && fs.statSync(path.join(ROOT, target)).isDirectory());
  return { kind: "repo", href: `${REPO}/${isDir ? "tree" : "blob"}/main/${target.replace(/\/$/, "")}${hash}` };
}
function splitHash(h) {
  const i = h.indexOf("#");
  return i < 0 ? [h, ""] : [h.slice(0, i), h.slice(i)];
}

// Identificativo di un titolo, come lo fa GitHub: così i rimandi `file.md#sezione` restano validi.
function slugify(text) {
  return text.toLowerCase().replace(/[^\p{L}\p{N}\s_-]/gu, "").trim().replace(/\s/g, "-");
}

// Lettore del video di un capitolo. Senza il file mp4 resta il testo «video in arrivo»; la copertina
// e i sottotitoli si usano solo se i file esistono.
function videoPlayer(doc, mp4, img) {
  const lang = handsLang(doc.key);
  const alt = img.text || "";
  if (mp4.kind !== "asset") return `<p class="video-soon">${esc((lang === "en" ? en : it).docsIndex.videoSoon)}: ${esc(alt.replace(/^[^:]*:\s*/, ""))}</p>`;
  const poster = resolveHref(img.href, doc.key);
  const vtt = resolveHref(splitHash(img.href)[0].replace(/\.jpe?g$/i, ".vtt"), doc.key);
  const track = vtt.kind === "asset" ? `<track kind="captions" srclang="${lang}" label="${lang === "en" ? "English" : "Italiano"}" src="${esc(vtt.href)}">` : "";
  return `<figure class="guide-video"><video controls preload="none" playsinline${poster.kind === "asset" ? ` poster="${esc(poster.href)}"` : ""}><source src="${esc(mp4.href)}" type="video/mp4">${track}</video><figcaption>${esc(alt)}</figcaption></figure>`;
}

function renderDoc(doc) {
  const used = new Map();
  const m = new Marked({ gfm: true });
  m.use({
    renderer: {
      html({ text }) { return esc(text); }, // l'HTML dei documenti è testo
      heading({ tokens, depth }) {
        const inner = this.parser.parseInline(tokens);
        const plain = inner.replace(/<[^>]+>/g, "").replace(/&amp;/g, "&").replace(/&lt;/g, "<").replace(/&gt;/g, ">").replace(/&quot;/g, '"').replace(/&#39;/g, "'");
        let id = slugify(plain) || "sezione";
        const n = used.get(id) ?? 0;
        used.set(id, n + 1);
        if (n) id = `${id}-${n}`;
        const anchor = depth > 1 ? ` <a class="anchor" href="#${id}" aria-label="Link a questa sezione">#</a>` : "";
        return `<h${depth} id="${id}">${inner}${anchor}</h${depth}>\n`;
      },
      link({ href, title, tokens }) {
        const r = resolveHref(href, doc.key);
        // Schema del video: un link a un .mp4 che contiene solo l'immagine di copertina.
        if (/\.mp4$/i.test(splitHash(href)[0]) && tokens.length === 1 && tokens[0].type === "image") return videoPlayer(doc, r, tokens[0]);
        const inner = this.parser.parseInline(tokens);
        if (r.kind === "none") return inner; // niente pagina pubblicata: solo testo
        const t = title ? ` title="${esc(title)}"` : "";
        const ext = r.kind === "external" || r.kind === "repo" ? ' rel="noopener"' : "";
        return `<a href="${esc(r.href)}"${t}${ext}>${inner}</a>`;
      },
      image({ href, title, text }) {
        const r = resolveHref(href, doc.key);
        if (r.kind !== "asset" && r.kind !== "external") return esc(text);
        const t = title ? ` title="${esc(title)}"` : "";
        return `<img src="${esc(r.href)}" alt="${esc(text)}"${t} loading="lazy">`;
      },
    },
  });
  let html = m.parse(doc.md);
  if (isHandsOn(doc.key)) {
    let n=0;
    html=html.replace(/<p><strong>((?:Passo|Step) \d+[^<]*)<\/strong>/gi, (_,label)=>`<p id="step-${++n}"><strong>${label}</strong>`);
  }
  // Il lettore è un blocco: fuori dal paragrafo in cui il markdown lo mette. La riga in corsivo sotto il
  // titolo (capitolo, durata, per chi) è la scheda del capitolo.
  html = html.replace(/<p>(<figure class="guide-video">[\s\S]*?<\/figure>)<\/p>/g, "$1");
  if (isHandsOn(doc.key)) html = html.replace(/(<\/h1>\s*)<p>(<em>[\s\S]*?<\/em>)<\/p>/, '$1<p class="guide-meta">$2</p>');
  html = html
    .replace(/<table>/g, '<div class="table-wrap" tabindex="0" role="region" aria-label="Tabella scorrevole"><table>')
    .replace(/<\/table>/g, "</table></div>")
    .replace(/<pre>/g, '<pre tabindex="0">');
  return html;
}

/* ------------------------------------------------------------------ schermate */

/* ------------------------------------------------------------------ disegni */

// Icone dei moduli: tratti da 2 px, angoli vivi, griglia 24×24.
const ICONS = {
  demand: `<path d="M3 4h18l-7 8.5V19l-4 2v-8.5z"/>`,
  projects: `<path d="M3 4h10v4H3zM8 10h9v4H8zM13 16h8v4h-8z"/>`,
  work: `<path d="M3 3h5v18H3zM10 3h5v11h-5zM17 3h4v7h-4z"/>`,
  budget: `<path d="M11 4a8 8 0 1 0 8 8h-8z"/><path d="M14 2v7h7a7 7 0 0 0-7-7z"/>`,
  knowledge: `<path d="M3 4h6a3 3 0 0 1 3 3v14a2.5 2.5 0 0 0-2.5-2.5H3zM21 4h-6a3 3 0 0 0-3 3v14a2.5 2.5 0 0 1 2.5-2.5H21z"/>`,
  devsecops: `<path d="M12 2.5l8 3v6c0 5-3.4 8.6-8 10-4.6-1.4-8-5-8-10v-6z"/><path d="M8.5 12l2.5 2.5 4.5-5"/>`,
  grc: `<circle cx="12" cy="12" r="9"/><circle cx="12" cy="12" r="4.5"/><path d="M12 12h.01"/>`,
  arch: `<path d="M4 4h5v5H4zM15 4h5v5h-5zM9.5 15h5v5h-5z"/><path d="M6.5 9v3h11V9M12 12v3"/>`,
  platform: `<path d="M12 3l9 4.5-9 4.5-9-4.5z"/><path d="M3 12l9 4.5 9-4.5M3 16.5l9 4.5 9-4.5"/>`,
};
const icon = (m, cls = "ico") =>
  `<svg class="${cls}" viewBox="0 0 24 24" aria-hidden="true" focusable="false"><g fill="none" stroke="currentColor" stroke-width="2" stroke-linejoin="miter" stroke-linecap="square">${ICONS[m]}</g></svg>`;

// Curve di livello (come su una carta topografica) generate in modo deterministico.
function contours({ cx, cy, rings, step, seed, cls = "topo" }) {
  const out = [];
  for (let k = 1; k <= rings; k++) {
    const r = k * step;
    const pts = [];
    for (let i = 0; i < 72; i++) {
      const t = (i / 72) * Math.PI * 2;
      const w = 1 + 0.13 * Math.sin(3 * t + seed) + 0.07 * Math.sin(5 * t + seed * 2 + k * 0.35) + 0.04 * Math.cos(2 * t + k * 0.6);
      pts.push(`${(cx + Math.cos(t) * r * w * 1.35).toFixed(1)},${(cy + Math.sin(t) * r * w).toFixed(1)}`);
    }
    out.push(`<path d="M${pts.join("L")}Z"/>`);
  }
  return `<g class="${cls}">${out.join("")}</g>`;
}


// Schema dell'architettura: il binario al centro, gli altri sistemi intorno.
function archDiagram(A) {
  const box = (x, y, w, h, t, cls = "") => `<g class="ad-box ${cls}"><rect x="${x}" y="${y}" width="${w}" height="${h}"/><text x="${x + w / 2}" y="${y + h / 2 + 5}" text-anchor="middle">${esc(t)}</text></g>`;
  const arrow = (x1, y1, x2, y2) => `<path class="ad-arrow" d="M${x1} ${y1} H${x2}" marker-end="url(#ad-tip)"/>`;
  const left = A.left.map((t, i) => box(10, 95 + i * 90, 170, 50, t, "ad-ext")).join("");
  const right = A.right.map((t, i) => box(640, 70 + i * 70, 210, 50, t, "ad-ext")).join("");
  const inside = A.inside.map((t, i) => box(270, 110 + i * 52, 280, 40, t, i === 3 ? "ad-pg" : "ad-in")).join("");
  return `<svg class="archd" viewBox="0 0 860 400" role="img" aria-label="${esc(A.aria)}">
      <defs><marker id="ad-tip" viewBox="0 0 10 10" refX="9" refY="5" markerWidth="7" markerHeight="7" orient="auto-start-reverse"><path d="M0 0L10 5L0 10z" class="ad-tipm"/></marker></defs>
      <rect class="ad-main" x="250" y="40" width="320" height="290"/>
      <text class="ad-title" x="270" y="78">${esc(A.box)}</text><text class="ad-sub" x="550" y="78" text-anchor="end">${esc(A.boxSub)}</text>
      ${inside}
      ${left}${right}
      ${arrow(180, 120, 246)}${arrow(180, 210, 246)}
      ${[95, 165, 235].map((y) => `<path class="ad-arrow" d="M574 ${y} H636" marker-start="url(#ad-tip)" marker-end="url(#ad-tip)"/>`).join("")}
      <path class="ad-arrow" d="M410 330 V352" marker-end="url(#ad-tip)"/>
      <g class="ad-disk"><rect x="150" y="356" width="520" height="40"/><text x="410" y="381" text-anchor="middle">${esc(A.bottom)}</text></g>
    </svg>`;
}

/* ------------------------------------------------------------------ modello di pagina */

const LOGO = (cls = "") =>
  `<svg class="${cls}" xmlns="http://www.w3.org/2000/svg" viewBox="0 0 32 32" aria-hidden="true" focusable="false"><rect class="logo-bg" width="32" height="32"/><path class="logo-r" fill-rule="evenodd" d="M8 6h14v13h-10v7h-4zM12 10v5h6v-5z"/><path class="logo-leg" d="M14 19h5l5 7h-5z"/></svg>`;

const PAGES = []; // { file, html }
function emit(relPath, html) {
  PAGES.push({ file: relPath, html });
}

// Percorsi (senza base) delle tre pagine tradotte.
const P = {
  it: { home: "", install: "installazione/", docs: `${DOCS_DIR}/` },
  en: { home: "en/", install: "en/installation/", docs: "en/documentation/" },
};

function layout({ L, kind, path: pagePath, title, description, body, bodyClass = "", ogImage, alt }) {

  const here = L.lang;
  const F = landing[here].footer;
  const sw = (lang) => {
    const target = alt?.[lang] ?? (kind === "doc" ? P[lang].docs : P[lang][kind] ?? P[lang].home);
    return lang === here
      ? `<span lang="${lang}" aria-current="true">${lang}</span>`
      : `<a href="${url(target)}" lang="${lang}" hreflang="${lang}" aria-label="${lang.toUpperCase()} · ${lang === "it" ? "Italiano" : "English"}">${lang}</a>`;
  };
  const pageUrl = ORIGIN + url(pagePath);
  const altLinks = (kind === "doc" && !alt && pagePath !== P[here].docs ? [here] : ["it", "en"])
    .map((l) => {
      const target = alt?.[l] ?? (kind === "doc" && pagePath !== P[here].docs ? pagePath : undefined) ?? (kind === "doc" ? P[l].docs : P[l][kind] ?? P[l].home);
      return `<link rel="alternate" hreflang="${l}" href="${ORIGIN + url(target)}">`;
    })
    .join("\n  ");

  const fullTitle = title === L.name ? `${L.name}: ${L.tagline}` : `${title} · ${L.name}`;
  const og = ogImage ? `<meta property="og:image" content="${ORIGIN + url(ogImage)}">\n  <meta name="twitter:card" content="summary_large_image">` : `<meta name="twitter:card" content="summary">`;

  return `<!doctype html>
<html lang="${L.htmlLang}">
<head>
  <meta charset="utf-8">
  <meta name="viewport" content="width=device-width, initial-scale=1">
  <title>${esc(fullTitle)}</title>
  <meta name="description" content="${esc(description)}">
  <meta name="color-scheme" content="light dark">
  <meta name="theme-color" content="#0b0c14">
  <link rel="icon" href="${url("logo.svg")}" type="image/svg+xml">
  <link rel="canonical" href="${pageUrl}">
  ${altLinks}
  <meta property="og:type" content="website">
  <meta property="og:site_name" content="Regia">
  <meta property="og:title" content="${esc(fullTitle)}">
  <meta property="og:description" content="${esc(description)}">
  <meta property="og:url" content="${pageUrl}">
  <meta property="og:locale" content="${L.lang === "it" ? "it_IT" : "en_US"}">
  ${og}
  <link rel="preload" href="${url("fonts/atkinson-hyperlegible-next-latin-wght-normal.woff2")}" as="font" type="font/woff2" crossorigin>
  <link rel="stylesheet" href="${url("site.css")}">
  <link rel="stylesheet" href="${url("portal.css")}">
  <script defer src="${url("portal.js")}"></script>
</head>
<body class="${bodyClass}">
  <a class="skip-link" href="#contenuto">${esc(L.skip)}</a>
  ${navigation({lang:here,sw,url,P,logo:LOGO(),esc,menu:L.menu,repo:REPO})}
  <main id="contenuto" tabindex="-1">
${body}
  </main>
  <footer class="site-footer">
    <div class="wrap">
      <div class="foot-brand">
        <a class="brand" href="${url(P[here].home)}" aria-label="${L.name}">${LOGO()}<span>${L.name}</span></a>
        <p>${esc(L.tagline)}</p>
        <div class="foot-stripes" aria-hidden="true">${MODULE_KEYS.map((m) => `<i class="bg-${m}"></i>`).join("")}</div>
      </div>
      <div class="foot-cols">
        <div><h2>${esc(F.product)}</h2><ul>
          <li><a href="${url(P[here].home)}#funzionalita">${esc(F.features)}</a></li>
          <li><a href="${url(P[here].install)}">${esc(F.install)}</a></li>
        </ul></div>
        <div><h2>${esc(F.docs)}</h2><ul>
          <li><a href="${url(P[here].docs)}">${esc(F.guides)}</a></li>
          ${docs.has("operations") ? `<li><a href="${docUrl("operations")}" lang="it">${esc(F.ops)}</a></li>` : ""}
        </ul></div>
        <div><h2>${esc(F.project)}</h2><ul>
          <li><a href="${REPO}" rel="noopener">${esc(F.code)}</a></li>
          <li><a href="${REPO}/blob/main/LICENSE" rel="noopener">${esc(F.license)}</a></li>
          <li><a href="${REPO}/issues" rel="noopener">${esc(F.issues)}</a></li>
        </ul></div>
      </div>
      <p class="foot-line">${esc(F.line)}</p>
    </div>
  </footer>
</body>
</html>
`;
}

// Fascia scura in cima alle pagine interne (installazione, documentazione).
function pageBand({ label, title, lead = "", crumbs = "" }) {
  return `<div class="band"><div class="band-bg" aria-hidden="true"><svg viewBox="0 0 1440 260" preserveAspectRatio="xMidYMid slice">${contours({ cx: 1240, cy: 40, rings: 7, step: 30, seed: 2.4 })}<path class="hl hl-demand" d="M-20 230 H900 L980 150 H1460" pathLength="1"/><path class="hl hl-grc" d="M600 290 L700 190 H1460" pathLength="1" style="--d:.3s"/></svg></div>
    <div class="wrap">${crumbs}${label ? `<p class="label">${esc(label)}</p>` : ""}<h1>${title}</h1>${lead ? `<p class="lead">${lead}</p>` : ""}</div></div>`;
}

/* ------------------------------------------------------------------ installazione */

function installPage(L) {
  const I = L.install;
  const here = L.lang;
  const isIt = here === "it";
  const code = (s) => `<pre tabindex="0"><code>${esc(s)}</code></pre>`;
  const DOCKER_BUILD = `git clone https://github.com/ivseb/regia && cd regia
docker build -f deploy/Dockerfile -t regia .`;
  const DOCKER_RUN = `docker run -d --name regia -p 8080:8080 \\
  -v regia-data:/data --stop-timeout 60 ghcr.io/ivseb/regia:latest`;
  const BIN_BUILD = `git clone https://github.com/ivseb/regia && cd regia
make web build`;
  const BIN_RUN = `./bin/regia serve --data ./data`;
  const BIN_PG = `REGIA_PG_BIN=/usr/lib/postgresql/18/bin ./bin/regia serve --data ./data`;
  const FIRST_DOCKER = `docker exec -it regia regia tenant create --data /data \\
  --slug acme --name "ACME S.p.A." --admin-email nome@azienda.it --platform-admin`;
  const FIRST_BIN = `./bin/regia tenant create --data ./data \\
  --slug acme --name "ACME S.p.A." --admin-email nome@azienda.it --platform-admin`;
  const next = I.next.items
    .filter(([, key]) => docs.has(key))
    .map(([t, key, d]) => `<li><a href="${docUrl(key)}" lang="it">${esc(t)}</a><span>${inline(d)}</span></li>`)
    .join("");
  const noteHttp = isIt
    ? "Il cookie di sessione è `Secure`: in produzione metti Regia dietro HTTPS. Per una prova locale su http con un nome diverso da `localhost` si può avviare con `--dev` (o `REGIA_DEV=true`), che toglie anche le protezioni verso le reti interne dei webhook: solo per le prove."
    : "The session cookie is `Secure`: in production put Regia behind HTTPS. For a local trial over http with a name other than `localhost` you can start it with `--dev` (or `REGIA_DEV=true`), which also lifts the webhook protections towards internal networks: for trials only.";
  const body = `
    ${pageBand({ label: I.label, title: esc(I.title), lead: esc(I.lead) })}
    <div class="wrap page"><div class="narrow steps">

      <h2 id="docker">${esc(I.docker.title)}</h2>
      <p>${esc(I.docker.intro)}</p>${code(DOCKER_RUN)}
      <p>${esc(I.docker.build)}</p>${code(DOCKER_BUILD)}
      <p>${esc(I.docker.run)}</p>
      <ul>${I.docker.opts.map((o) => `<li>${inline(o)}</li>`).join("")}</ul>
      <h3>${esc(I.docker.health)}</h3>
      <p>${inline(I.docker.healthText)}</p>${code("curl -fsS http://localhost:8080/healthz")}
      <p>${inline(I.docker.pgvector)}</p>

      <h2 id="binario">${esc(I.binary.title)}</h2>
      <p>${esc(I.binary.intro)}</p>
      <p>${esc(I.binary.build)}</p>${code(BIN_BUILD)}
      <p>${esc(I.binary.run)}</p>${code(BIN_RUN)}
      <h3>${esc(I.binary.pg)}</h3>
      <p>${inline(I.binary.pgText)}</p>${code(BIN_PG)}
      <p>${inline(I.binary.external)}</p>

      <h2 id="primo-accesso">${esc(I.first.title)}</h2>
      <p>${esc(catalogs[here].t.extra.setup)}</p>${code("docker exec -it regia cat /data/keys/setup.code")}
      <p><a href="${docUrl("first-setup")}">${catalogs[here].t.extra.start}</a></p>
      <p>${inline(I.first.text)}</p>
      <p>${esc(I.first.docker)}</p>${code(FIRST_DOCKER)}
      <p>${esc(I.first.binary)}</p>${code(FIRST_BIN)}
      <p>${inline(I.first.after)}</p>
      <p class="note">${inline(noteHttp)}</p>

      <h2 id="produzione">${esc(I.systemd.title)}</h2>
      <p>${inline(I.systemd.text)}</p>

      <h2 id="dopo">${esc(I.next.title)}</h2>
      ${isIt ? "" : `<p class="note">${esc(I.next.docsNote)}</p>`}
      <ul class="rel-list">${next}</ul>
    </div></div>`;
  emit(P[here].install + "index.html", layout({ L, kind: "install", path: P[here].install, title: I.title, description: I.description, body }));
}

/* ------------------------------------------------------------------ documentazione */

// Etichetta corta per menu e sommario: il titolo fino a «:» o «(» (la pagina tiene il titolo intero).
const shortTitle = (t) => t.split(/:\s|\s\(/)[0].trim();
// Etichette scritte a mano per i titoli che non si accorciano bene.
const NAV_LABEL = {
  "ai-mcp": "Collegare un client MCP",
  rilasci: "Rilasci e certificazione",
  "devsecops-github": "Connettore GitHub",
  "development/knowledge-blocchi": "Knowledge: editor a blocchi",
  "development/ai": "Intelligenza artificiale",
  sviluppo: "Indice per sviluppatori",
};
// Doppioni dentro lo stesso elenco (guide o note): lì si usa il titolo senza la parentesi finale.
const dupsOf = (list) => {
  const n = new Map();
  for (const d of list) n.set(shortTitle(d.title), (n.get(shortTitle(d.title)) ?? 0) + 1);
  return new Set([...n].filter(([, c]) => c > 1).map(([t]) => t));
};
const DUP_GUIDES = dupsOf(GUIDES), DUP_DEV = dupsOf(DEVDOCS);
function navTitle(d) {
  if (NAV_LABEL[d.key]) return NAV_LABEL[d.key];
  const dev = d.key === "development" || d.key.startsWith("development/");
  return (dev ? DUP_DEV : DUP_GUIDES).has(shortTitle(d.title)) ? d.title.replace(/\s\(.*\)$/, "") : shortTitle(d.title);
}

// Menu laterale: schede (Guide pratiche, Guide, Sviluppatori) e, sotto, solo i gruppi della scheda della
// pagina in cui si è; per le guide pratiche, l'elenco dei capitoli. Sul telefono il menu parte chiuso.
function docNav(currentKey, L = it) {
  const D = L.docsIndex;
  const isHands = isHandsOn(currentKey);
  const isDev = currentKey === "development" || currentKey.startsWith("development/");
  const item = (d) => {
    const s = navTitle(d);
    return `<li><a href="${docUrl(d.key)}"${d.key === currentKey ? ' aria-current="page"' : ""}${s !== d.title ? ` title="${esc(d.title)}"` : ""}>${esc(s)}</a></li>`;
  };
  const chapter = (d) => `<li><a href="${docUrl(d.key)}"${d.key === currentKey ? ' aria-current="page"' : ""}><span class="nav-num">${d.num}</span> ${esc(d.title)}</a></li>`;
  const groups = isHands
    ? `<div class="nav-group"><h2>${esc(D.handsOn)}</h2><ul class="nav-chapters">${HANDS[L.lang].map(chapter).join("")}</ul></div>`
    : (isDev ? DEV_SECTIONS : GUIDE_SECTIONS).map((g) => `<div class="nav-group"><h2>${esc(D.groups[g.id])}</h2><ul>${g.docs.map(item).join("")}</ul></div>`).join("");
  const tab = (on, label, href) => `<a href="${href}"${on ? ' aria-current="true"' : ""}>${esc(label)}</a>`;
  const idx = url(P[L.lang].docs);
  const tabs = [
    HANDS[L.lang].length ? tab(isHands, D.handsShort, idx + (L.lang === "en" ? "#hands-on" : "#guide-pratiche")) : "",
    tab(!isHands && !isDev, D.guides, idx + "#guide"),
    tab(isDev, D.devShort, docUrl("development")),
  ].join("");
  return `<nav class="docs-nav" aria-label="${esc(D.nav)}">
      <details open id="docs-menu"><summary>${esc(D.nav)}</summary>
        <div class="nav-tabs">${tabs}</div>
        ${groups}
      </details>
    </nav>
    <script>if (window.matchMedia("(max-width: 1000px)").matches) document.getElementById("docs-menu").removeAttribute("open");</script>`;
}

// Modulo (e quindi colore e icona) a cui appartiene un documento, dal suo nome.
function docModule(key) {
  const rules = [
    [/devsecops|pipeline|sbom|rilasci|test-management|commit/, "devsecops"], [/budget|finanz/, "budget"],
    [/continuita/, "grc"], [/automazioni/, "demand"],
    [/import|lavoro|board|timesheet|coinvolgi|delivery/, "work"], [/knowledge|licen/, "knowledge"],
    [/grc|rischi|conformit|controlli|auditor|dpo|requisiti|versioni/, "grc"],
    [/demand|percorso|processi|scorecard|regole|cabina|governance|catalogo/, "demand"], [/architett/, "arch"],
  ];
  for (const [re, m] of rules) if (re.test(key)) return m;
  return "platform";
}

function docPage(doc) {
  const hands = isHandsOn(doc.key);
  const L = hands && handsLang(doc.key) === "en" ? en : it;
  // Il titolo va nella fascia in alto: si toglie il primo h1 del documento.
  const html = renderDoc(doc).replace(/<h1[^>]*>[\s\S]*?<\/h1>/, "");
  const isDev = doc.key === "development" || doc.key.startsWith("development/");
  const crumbs = `<p class="crumbs"><a href="${url(P[L.lang].docs)}">${esc(L.docsIndex.nav)}</a> / ${esc(hands ? L.docsIndex.handsOn : isDev ? L.docsIndex.dev : L.docsIndex.guides)}</p>`;
  const m = hands ? "demand" : docModule(doc.key);
  let pager = "";
  if (hands) {
    const list = HANDS[L.lang];
    const i = list.indexOf(doc);
    const link = (d, cls, label) => (d ? `<a class="${cls}" href="${docUrl(d.key)}"><span>${esc(label)}</span><strong>${d.num}. ${esc(d.title)}</strong></a>` : "");
    pager = `<nav class="guide-pager" aria-label="${esc(L.docsIndex.handsOn)}">${link(list[i - 1], "prev", L.docsIndex.prev)}${link(list[i + 1], "next", L.docsIndex.next)}</nav>`;
  }
  const toc = [...html.matchAll(/<h2 id="([^"]+)">(.*?) <a class="anchor"/g)];
  const index = toc.length > 1 ? `<details class="toc"><summary>${catalogs[L.lang].t.index}</summary>${toc.map(([,id,title])=>`<a href="#${id}">${title.replace(/<[^>]+>/g,"")}</a>`).join("")}</details>` : "";
  const body = `
    ${pageBand({ label: "", title: `<span class="band-ico m-${m}">${icon(m)}</span>${esc(doc.title)}`, crumbs })}
    <div class="wrap docs-layout">
    ${docNav(doc.key, L)}
    <article class="article">
${index}
${html}
      ${pager}
      <p class="source-link"><a href="${sourceUrl("docs/" + doc.rel)}" rel="noopener">${esc(L.docsIndex.source)}</a> · <code>docs/${esc(doc.rel)}</code></p>
    </article>
    </div>`;
  // Un capitolo delle guide pratiche ha lo stesso capitolo nell'altra lingua: il selettore porta lì.
  let alt;
  if (hands) {
    const twin = docs.get(handsLang(doc.key) === "en" ? `guide/${doc.slug}` : `guide/en/${doc.slug}`);
    alt = { [L.lang]: docPath(doc.key), [L.lang === "en" ? "it" : "en"]: twin ? docPath(twin.key) : P[L.lang === "en" ? "it" : "en"].docs };
  }
  emit(`${docPath(doc.key)}index.html`, layout({ L, kind: "doc", path: docPath(doc.key), title: doc.title, description: doc.description || L.docsIndex.description, body, alt }));
}

// Indice della documentazione: un sommario. In alto da dove partire, poi le guide in colonne per
// argomento (titolo e una riga), poi le note per sviluppatori per area (solo i titoli).
function docsIndexPage(L, tiles) {
  const D = L.docsIndex;
  const isIt = L.lang === "it";
  const lang = isIt ? "" : ' lang="it"';
  const oneLine = (t) => (t.length > 110 ? t.slice(0, 110).replace(/\s+\S*$/, "").replace(/[,;:.\s]+$/, "") + "…" : t);
  const guide = (d) => {
    const blurb = GUIDE_BLURB[d.key] ?? (d.description ? oneLine(d.description) : "");
    return `<li><a href="${docUrl(d.key)}">${esc(navTitle(d))}</a>${blurb ? `<span class="desc">${esc(blurb)}</span>` : ""}</li>`;
  };
  const dev = (d) => `<li><a href="${docUrl(d.key)}"${navTitle(d) !== d.title ? ` title="${esc(d.title)}"` : ""}>${esc(navTitle(d))}</a></li>`;
  const toc = (secs, fn, cls) => `<div class="doc-toc ${cls}"${lang}>${secs.map((g) => `<section><h3>${esc(D.groups[g.id])}</h3><ul>${g.docs.map(fn).join("")}</ul></section>`).join("")}</div>`;
  const start = [
    { href: url(P[L.lang].install), title: L.nav.install, text: D.startInstall },
    { href: docUrl("whats-new"), title: D.startNewsTitle, text: D.startNews },
    { href: docUrl("operations"), title: D.startOpsTitle, text: D.startOps },
  ].map((c) => `<li><a href="${c.href}"><strong>${esc(c.title)}</strong><span>${esc(c.text)}</span></a></li>`).join("");
  const chapter = (d) => {
    const cover = d.cover ? resolveHref(d.cover, d.key) : { kind: "none" };
    const thumb = cover.kind === "asset" ? `<img class="gc-thumb" src="${esc(cover.href)}" alt="" width="320" height="180" loading="lazy">` : `<span class="gc-thumb gc-empty" aria-hidden="true"></span>`;
    return `<li><a href="${docUrl(d.key)}">${thumb}<span class="gc-text"><span class="gc-num">${d.num}</span><strong>${esc(d.title)}</strong>${d.meta ? `<em>${esc(d.meta)}</em>` : ""}</span></a></li>`;
  };
  const hands = HANDS[L.lang].length
    ? `<h2 id="${isIt ? "guide-pratiche" : "hands-on"}" class="h-plain">${esc(D.handsOn)}</h2>
      <p class="muted">${esc(D.handsText)}</p>
      <ol class="guide-list">${HANDS[L.lang].map(chapter).join("")}</ol>`
    : "";
  const notice = isIt ? "" : `<div class="notice" role="note"><strong>${esc(D.lead)}</strong>${esc(D.leadMore)}</div>`;
  const body = `
    ${pageBand({ label: D.nav, title: esc(D.title), lead: isIt ? esc(D.lead) : "" })}
    <div class="wrap page"><div>
      ${tiles}
      ${notice}
      <h2 class="h-plain">${esc(D.startTitle)}</h2>
      <ul class="doc-start">${start}</ul>
      ${hands}
      <h2 id="guide" class="h-plain">${esc(D.guides)}</h2>
      <p class="muted">${esc(D.guidesText)}</p>
      ${toc(GUIDE_SECTIONS, guide, "doc-toc-guides")}
      <h2 id="sviluppatori" class="h-plain">${esc(D.dev)}</h2>
      <p class="muted">${esc(D.devText)} <a href="${docUrl("development")}">${esc(D.devIndex)}</a> <a href="${url("reference/go/")}">${esc(D.devGo)}</a></p>
      ${toc(DEV_SECTIONS.map((g) => ({ ...g, docs: g.docs.filter((d) => d.key !== "development") })).filter((g) => g.docs.length), dev, "doc-toc-dev")}
    </div></div>`;
  emit(P[L.lang].docs + "index.html", layout({ L, kind: "doc", path: P[L.lang].docs, title: D.title, description: D.description, body }));
}

/* ------------------------------------------------------------------ 404 */

function notFoundPage() {
  const body = `
    ${pageBand({ label: "404", title: `${esc(it.notFound.title)} · ${esc(en.notFound.title)}` })}
    <div class="wrap page"><div class="narrow">
      <p>${esc(it.notFound.text)}</p>
      <p><a href="${url(P.it.home)}">${esc(it.notFound.home)}</a> · <a href="${url(P.en.home)}">${esc(en.notFound.home)}</a></p>
    </div></div>`;
  emit("404.html", layout({ L: it, kind: "home", path: "404.html", title: it.notFound.title, description: it.description, body }));
}

/* ------------------------------------------------------------------ scrittura */

fs.rmSync(DIST, { recursive: true, force: true });
fs.mkdirSync(DIST, { recursive: true });
fs.cpSync(STATIC, DIST, { recursive: true });
for (const rel of docAssets) {
  const dest = path.join(DIST, DOCS_DIR, rel);
  fs.mkdirSync(path.dirname(dest), { recursive: true });
  copyMedia(path.join(DOCS, rel), dest);
}

fs.cpSync(path.join(DOCS,"openapi"),path.join(DIST,"openapi"),{recursive:true});
execFileSync("go",["run","./scripts/godocs","-out",path.join(DIST,"reference/go")],{cwd:ROOT,stdio:"inherit"});
const pdf=process.argv.includes("--pdf");
let reference;
if (process.argv.includes("--schema")) {
  const file=path.join(DIST,"schema.json");
  execFileSync("go",["run","./scripts/schema","-check","-reference",file],{cwd:ROOT,stdio:"inherit"});
  reference=JSON.parse(fs.readFileSync(file,"utf8"));
}
const versions=execFileSync("git", ["tag","--sort=-version:refname","--list","v*"], {cwd:ROOT,encoding:"utf8"}).trim().split("\n").filter(v=>/^v\d+\.\d+\.\d+$/.test(v));
const offline=offlineManual({DIST,BASE,ORIGIN});
for (const L of [it, en]) {
  const tiles=portal({L,P,emit,layout,url,docUrl,docs,HANDS,esc,renderDoc,icon,landing,REPO,archDiagram,offline,sourceUrl,ROOT,walk,versions,pdf,DIST,reference});
  installPage(L);
  docsIndexPage(L, tiles);
}
for (const d of docs.values()) if (!isReadme(d.key)) docPage(d);
notFoundPage();
publish({PAGES,DIST,ORIGIN,url});

for (const { file, html } of PAGES) {
  const out = path.join(DIST, file);
  fs.mkdirSync(path.dirname(out), { recursive: true });
  fs.writeFileSync(out, html);
}
if(pdf)await (await import("./books.mjs")).books(DIST);
// Il sito non usa Jekyll: i file che iniziano per «_» devono servirsi tali e quali.
fs.writeFileSync(path.join(DIST, ".nojekyll"), "");

console.log(`sito generato in ${path.relative(process.cwd(), DIST) || "."}: ${PAGES.length} pagine (${docs.size} documenti, ${docAssets.length} immagini), base ${BASE}`);
