import fs from "node:fs";
import path from "node:path";
import { topics } from "./catalog.mjs";

// Il README dell'area rimane la sorgente anche per l'indice di sviluppo.
// Gli elementi correlati non richiedono necessariamente lo stesso modulo attivo.
const groups = {
  discovery: "discovery guided",
  demand: "demand reviews governance todo",
  portfolio: "portfolio planning report",
  projects: "projects programs demandproject docplan sendback requirements",
  work: "work collab views importer",
  finance: "finance",
  testing: "testmgmt sectest",
  devsecops: "devsecops regulated externals",
  risk: "risk problems suppliers deadlines",
  grc: "grc privacy access",
  architecture: "architecture processmap",
  knowledge: "knowledge",
  change: "change changemodel",
  continuity: "continuity",
  ai: "guided",
  platform: "setup assignments responsibilities reorg identityrules sandbox emergency handover",
};
export function moduleLinks({ t, href }, k) {
  return `<h3>${t.extra.modules}</h3><div class="refs">${groups[k]
    .split(" ")
    .map((area) => `<a href="${href("developers/modules/" + area)}">${area} →</a>`)
    .join("")}</div>`;
}
export function modulePages(ctx, data) {
  const { t, ROOT, renderDoc, esc, href, page, lead, grid, card, wrap, button, links, url, sourceUrl, lang, A } = ctx;
  const folder = path.join(ROOT, "internal/modules");
  const names = fs
    .readdirSync(folder, { withFileTypes: true })
    .filter((entry) => entry.isDirectory())
    .map((entry) => entry.name);
  const known = new Set(data.tables.map((table) => table.name));
  const records = names.map((area) => {
    const ids = Object.keys(topics).filter((k) => groups[k].split(" ").includes(area));
    if (!ids.length) throw Error("Area senza percorso: " + area);
    const file = "internal/modules/" + area + "/README.md";
    const md = fs.readFileSync(path.join(ROOT, file), "utf8");
    const title = md.match(/^# (.+)/m)[1];
    const html = renderDoc({ md, key: "../" + file.slice(0, -3) })
      .replace(/<h1.*?<\/h1>/, "")
      .replace(/<code>(\w+)<\/code>/g, (text, name) =>
        known.has(name) ? `<a href="${href("developers/database")}#${name}">${text}</a>` : text,
      )
      .replace(/<a ([^>]+)><a [^>]+>(<code>\w+<\/code>)<\/a><\/a>/g, "<a $1>$2</a>");
    const api = data.catalog.some((c) => c.area === area);
    const actions = links(
      button(url("reference/go/internal/modules/" + area + "/"), t.go, true),
      button(sourceUrl(file), t.source),
      api ? button(href("developers/api/" + area), t.api) : "",
      ...ids.map((k) => button(href("functional/" + k), A[k].name)),
    );
    page(
      "developers/modules/" + area,
      title,
      t.extra.moduleLead,
      wrap(
        lead(t.extra.modules + " / " + area, title, lang === "en" ? t.itNote : t.extra.moduleLead) +
          actions +
          `<article lang="it" class="article">${html}</article>`,
      ),
    );
    return { area, title };
  });
  page(
    "developers/modules",
    t.extra.modules,
    t.extra.moduleLead,
    wrap(
      lead(t.dev, t.extra.modules, t.extra.moduleLead) +
        grid(records, ({ area, title }) => card(href("developers/modules/" + area), title, "", esc(area)), "four"),
    ),
  );
}

export function constraints({ t, esc }, reference, name) {
  if (!reference) return "";
  const db = reference[name];
  if (!db) throw Error(name);
  const yes = (flag) => (flag ? t.yes : t.no);
  const format = (items) => items.map((s) => `<pre>${esc(s)}</pre>`).join("");
  return `<h3>RLS</h3><p>ENABLE · ${yes(db.rls)} / FORCE · ${yes(db.forced)} ${esc(db.policies.join(", "))}</p>
  ${db.links.length ? `<div class="refs">${db.links.map((table) => `<a href="#${table}">${esc(table)} ↗</a>`).join("")}</div>` : ""}
  ${db.constraints.length ? `<details class="row"><summary>${t.extra.constraints}</summary>${format(db.constraints)}</details>` : ""}
  ${db.indexes.length ? `<details class="row"><summary>${t.extra.indexes}</summary>${format(db.indexes)}</details>` : ""}`;
}
