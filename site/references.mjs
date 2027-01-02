import { modulePages, constraints } from "./modules.mjs";
import { integrationSpec } from "./integration.mjs";
import fs from "node:fs";
import path from "node:path";
import ts from "typescript";
import { topics } from "./catalog.mjs";

const root = new URL("../", import.meta.url);
const read = (f) => fs.readFileSync(new URL(f, root), "utf8");
const files = (dir) => fs.readdirSync(new URL(dir, root));
const join = (a, fn) => a.map(fn).join("");
const gate = "/api/v1/devsecops/gate";
const payload = { format: "regia.devsecops/v1", application: "PAY", environment: "prod", version: "2.5.1" };
const pipeline = new Set(
  "services service-inventories check-runs branches external-services findings lifecycles sboms vuln-reports releases deployments commits fix-attempts dependency-updates ops/requests/{id}/status gate".split(
    " ",
  ),
);

// La presenza nel mux non è un impegno di compatibilità verso i sistemi esterni.
function integration(method, route) {
  if (route.startsWith("/scim/v2/")) return "api-access";
  if (method === "GET" && ["/healthz", "/readyz", "/api/v1/health"].includes(route)) return "api";
  if (method === "GET" && route === "/api/v1/release-gate") return "devsecops-api";
  if (method === "POST" && route === "/api/v1/access/applications/{app}/accounts") return "api-access";
  if (method === "POST" && route === "/api/v1/testing/junit") return "api-test";
  if (!route.startsWith("/api/v1/devsecops/")) return;
  const key = route.slice("/api/v1/devsecops/".length);
  if (method === "POST" && /^(github|gitlab|gitea|servicenow)\/webhook\/\{integration\}$/.test(key))
    return "api-webhook";
  if (
    (method === "POST" && pipeline.has(key)) ||
    (method === "GET" && ["fix-locks", "renovate-config"].includes(key)) ||
    (method === "PATCH" && key === "services/{id}")
  )
    return "devsecops-api";
}

function operations() {
  const guard = new Map(
    read("internal/api/testdata/routes.tsv")
      .trim()
      .split("\n")
      .slice(1)
      .map((row) => {
        const [key, , check, scope] = row.split("\t");
        return [key.replace(/\.\.\.}/g, "}"), [scope, check].join(" · ")];
      }),
  );
  return files("docs/openapi")
    .filter((f) => f.endsWith(".json"))
    .map((f) => {
      const spec = JSON.parse(read("docs/openapi/" + f));
      const area = f.slice(0, -5);
      const ops = [];
      for (const [route, item] of Object.entries(spec.paths))
        for (const [verb, op] of Object.entries(item)) {
          const method = verb.toUpperCase();
          const access = guard.get(method + " " + route);
          if (!access) throw new Error(method + " " + route);
          ops.push({ route, method, op, area, access, guide: integration(method, route) });
        }
      return { area, spec, ops };
    });
}
function schemas(spec, op) {
  const found = new Set();
  function visit(o) {
    if (!o || typeof o !== "object") return;
    if (typeof o.$ref === "string") {
      const name = o.$ref.split("/").pop();
      if (found.has(name)) return;
      found.add(name);
      visit(spec.components.schemas[name]);
    } else Object.values(o).forEach(visit);
  }
  visit(op);
  return found;
}

function sources(ctx) {
  const { walk, ROOT } = ctx;
  const lines = new Map();
  for (const file of walk(path.join(ROOT, "internal/api"))) {
    if (!file.endsWith(".go") || file.endsWith("_test.go")) continue;
    const rel = path.relative(ROOT, file);
    const area = rel.split("/").length === 3 ? "core" : rel.split("/")[2];
    fs.readFileSync(file, "utf8")
      .split("\n")
      .forEach((line, i) => {
        const fn = line.match(/^func (?:\([^)]+\) )?(\w+)\(/)?.[1];
        if (fn) lines.set(area + "_" + fn, rel + "#L" + (i + 1));
      });
  }
  return lines;
}
function gateExamples({ esc, t }) {
  const json = JSON.stringify(payload);
  const samples = {
    curl: `curl --fail-with-body "$REGIA_URL${gate}" -H "Authorization: Bearer $REGIA_TOKEN" -H "Content-Type: application/json" -d '${json}'`,
    Python: `import os, requests

r = requests.post(os.environ["REGIA_URL"] + "${gate}",
    headers={"Authorization": "Bearer " + os.environ["REGIA_TOKEN"]},
    json=${json}, timeout=30)
print(r.text)
r.raise_for_status()`,
    TypeScript: `const response = await fetch(process.env.REGIA_URL + "${gate}", {
  method: "POST",
  headers: { Authorization: "Bearer " + process.env.REGIA_TOKEN, "Content-Type": "application/json" },
  body: JSON.stringify(${json}),
});
console.log(await response.text());
if (!response.ok) throw new Error(String(response.status));`,
    Go: `package main
import ("fmt"; "io"; "net/http"; "os"; "strings"; "time")
func main() {
    req, err := http.NewRequest("POST", os.Getenv("REGIA_URL")+"${gate}", strings.NewReader(\`${json}\`))
    if err != nil { panic(err) }
    req.Header.Set("Authorization", "Bearer "+os.Getenv("REGIA_TOKEN"))
    req.Header.Set("Content-Type", "application/json")
    res, err := (&http.Client{Timeout: 30*time.Second}).Do(req)
    if err != nil { panic(err) }
    defer res.Body.Close()
    if _, err := io.Copy(os.Stdout, res.Body); err != nil { panic(err) }
    if res.StatusCode != 200 { panic(fmt.Sprint(res.StatusCode)) }
}`,
  };
  return `<h3>${t.gate}</h3><p>${t.gateLead}</p>${join(Object.entries(samples), ([name, code]) => `<details class="row"><summary>${name}</summary><pre><code>${esc(code)}</code></pre></details>`)}<p>${t.gateResult}</p>`;
}

function apiPages(ctx, catalog) {
  const { t, esc, href, docUrl, url, sourceUrl, wrap, button, links, page, lead, grid, card, lang } = ctx;
  const lines = sources(ctx);
  const chapters = new Map();
  for (const key of ["devsecops-api", "api-access", "api-test", "api", "api-webhook"]) {
    const html = ctx.renderDoc(ctx.docs.get(key));
    for (const [, id, htmlTitle] of html.matchAll(/<h[23] id="([^"]+)">(.*?) <a class="anchor"/g)) {
      const route = htmlTitle.match(/(GET|PATCH|POST) (\/[^<?\s]+)/)?.[0];
      if (route) chapters.set(route.replace("{OP-12}", "{id}"), "#" + id);
      if (id.startsWith("4-bis-")) chapters.set("POST " + gate, "#" + id);
    }
  }
  const ref = (area) => href("developers/api/" + area);
  const index = href("developers/api");
  const docs = (area) => url("openapi/" + area + ".json");
  const pretty = (obj) => `<pre><code>${esc(JSON.stringify(obj, null, 2))}</code></pre>`;
  const label = ({ method, route }) => `<b class="verb">${method}</b><code>${esc(route)}</code>`;
  if (lang === "it") integrationSpec({ catalog, schemas, payload, gate, DIST: ctx.DIST });
  const publicOps = catalog.flatMap((x) => x.ops.filter((o) => o.guide));
  const linksTo = (items) =>
    join(items, (o) => `<a data-filter-item class="task" href="${ref(o.area)}#${o.op.operationId}">${label(o)}</a>`);
  const browse = links(
    button(index + "#integrations", t.public, true),
    button(index + "#areas", t.internal),
    button(docUrl("api"), t.related),
  );
  page(
    "developers/api",
    t.api,
    t.publicLead,
    wrap(
      lead("OpenAPI 3.1", t.api, t.publicLead) +
        browse +
        button(docs("integration"), t.extra.integration) +
        `<section id="integrations"><h2>${t.public} · ${publicOps.length}</h2>${filter(t, linksTo(publicOps))}</section>
    <section id="areas"><h2>${t.internal}</h2><p>${t.internalLead}</p>${grid(catalog, ({ area, ops }) => card(ref(area), area, "", String(ops.length) + " HTTP"), "four")}</section>`,
    ),
  );
  for (const { area, ops, spec } of catalog) {
    const operation = ({ op, access, method, route, guide }) => {
      const source = lines.get(op.operationId) || lines.get(op.operationId.split(/_(?:get|post|patch|put|delete)_/)[0]);
      const request = op.requestBody ? `<h3>${t.request}</h3>${pretty(op.requestBody)}` : "";
      const params = op.parameters ? `<h3>${t.params}</h3>${pretty(op.parameters)}` : "";
      const responses = join(
        Object.entries(op.responses),
        ([code, r]) => `<details class="row"><summary>${code} · ${esc(r.description)}</summary>${pretty(r)}</details>`,
      );
      const refs = join([...schemas(spec, op)], (key) => `<a href="#model-${esc(key)}">${esc(key)}</a> `);
      const key = op.operationId;
      return `<details class="row op" id="${key}" data-filter-item><summary>${label({ method, route })}<small lang="it">${esc(op.summary)}</small></summary>
        <a href="#${key}"># ${key}</a> · ${guide ? `<a href="${docUrl(guide) + (chapters.get(method + " " + route) ?? "")}">${t.public}</a>` : t.internal}
        ${source ? ` · <a href="${sourceUrl(source)}">${t.source} ↗</a>` : ""}
        <p>${t.access} · <code>${esc(access)}</code></p>
        ${op.description ? `<p lang="it">${esc(op.description)}</p>` : ""}
        ${route === gate ? gateExamples(ctx) : ""}${params}${request}
        <h3>${t.response}</h3>${responses}
        ${refs ? `<h3>${t.schema}</h3><div class="refs">${refs}</div>` : ""}</details>`;
    };
    const models = join(
      Object.entries(spec.components.schemas),
      ([key, model]) =>
        `<details data-filter-item id="model-${esc(key)}" class="row"><summary>${esc(key)}</summary>${pretty(model)}</details>`,
    );
    const section = (items, title) =>
      items.length ? `<section><h2>${title} · ${items.length}</h2>${join(items, operation)}</section>` : "";
    page(
      "developers/api/" + area,
      "API · " + area,
      t.internalLead,
      wrap(
        lead("OpenAPI " + spec.openapi, "API / " + area, t.internalLead) +
          links(button(index, t.api), button(docs(area), t.download, true)) +
          `<p class="note">${t.areaNote} ${lang === "en" ? t.itNote : ""}</p>` +
          filter(
            t,
            section(
              ops.filter((o) => o.guide),
              t.public,
            ) +
              section(
                ops.filter((o) => !o.guide),
                t.internal,
              ) +
              `<section><h2>${t.schema}</h2>${models}</section>`,
          ),
      ),
    );
  }
}

function filter(t, html) {
  return `<div data-filter><input type="search" aria-label="${t.filter}" placeholder="${t.filter}">${html}<p hidden data-empty>${t.empty}</p></div>`;
}

function tables() {
  const migrations = new Map();
  for (const f of files("migrations").filter((f) => f.endsWith(".sql"))) {
    const sql = read("migrations/" + f);
    for (const match of sql.matchAll(/\b[a-z][a-z0-9_]*\b/g)) {
      const key = match[0];
      if (!migrations.has(key)) migrations.set(key, new Set());
      migrations.get(key).add(f);
    }
  }
  const dir = "internal/platform/db/schema/";
  return files(dir)
    .filter((f) => f.endsWith("_gen.go"))
    .flatMap((file) => {
      return read(dir + file)
        .split(/TableName:\s+"/)
        .slice(1)
        .map((block) => {
          const name = block.split('"')[0];
          const columns = [...block.matchAll(/Column\{"(\w+)", "([^"]+)", (true|false)\}/g)];
          if (!columns.length) throw new Error(name);
          return { name, columns, sql: [...(migrations.get(name) ?? [])] };
        });
    });
}
function exportsOf({ ROOT, walk }) {
  const result = [];
  for (const file of walk(path.join(ROOT, "web/src"))) {
    if (!/\.tsx?$/.test(file) || /\/i18n\/|\.gen\.ts|\.d\.ts/.test(file)) continue;
    const src = ts.createSourceFile(file, fs.readFileSync(file, "utf8"), ts.ScriptTarget.Latest, true);
    const names = [];
    for (const node of src.statements) {
      if (!node.modifiers?.some((m) => m.kind === ts.SyntaxKind.ExportKeyword)) continue;
      const declarations = ts.isVariableStatement(node) ? node.declarationList.declarations : [node];
      for (const decl of declarations) {
        if (!decl.name) continue;
        const line = src.getLineAndCharacterOfPosition(decl.getStart()).line + 1;
        const end = decl.body?.getStart() ?? decl.initializer?.getStart() ?? decl.end;
        const signature = src.text.slice(decl.getStart(), end).trim().replace(/\s*=$/, "").slice(0, 600);
        const description = node.jsDoc?.[0]?.comment;
        names.push({
          name: decl.name.getText(),
          line,
          signature,
          description: typeof description === "string" ? description : "",
        });
      }
    }
    if (names.length) result.push({ file: path.relative(ROOT, file), names });
  }
  return result;
}
let data;
export function references(ctx) {
  data ??= { tables: tables(), symbols: exportsOf(ctx), catalog: operations() };
  const { t, A, wrap, lead, page, esc, sourceUrl, button, docUrl, href, url, chapter } = ctx;
  apiPages(ctx, data.catalog);
  modulePages(ctx, data);
  const db = join(
    data.tables,
    ({
      name,
      columns,
      sql,
    }) => `<details data-filter-item class="row" id="${name}"><summary>${name} · ${columns.length}</summary><table><thead><tr><th>${t.column}</th><th>${t.type}</th><th>${t.nullable}</th></tr></thead><tbody>${join(columns, ([, n, ty, opt]) => `<tr><td>${esc(n)}</td><td>${esc(ty)}</td><td>${opt === "true" ? t.yes : t.no}</td></tr>`)}</tbody></table>
  ${constraints(ctx, ctx.reference, name)}
  ${sql.length ? `<b>${t.migration}</b><div class="refs">${join(sql, (f) => `<a href="${sourceUrl("migrations/" + f)}">${f}</a>`)}</div>` : ""}</details>`,
  );
  page(
    "developers/database",
    t.db,
    t.databaseLead,
    wrap(lead("PostgreSQL", t.db, t.databaseLead) + button(docUrl("schema"), t.related) + filter(t, db)),
  );
  const symbols = join(
    data.symbols,
    ({ file, names }) =>
      `<details data-filter-item class="row" id="${esc(file.slice(8).replaceAll("/", "-"))}"><summary>${file.slice(8)}</summary>${join(names, ({ name, line, signature, description }) => `<a href="${sourceUrl(file) + "#L" + line}">${esc(name)} ↗</a><p>${esc(description)}</p><pre>${esc(signature)}</pre>`)}</details>`,
  );
  page("developers/typescript", t.ts, t.tsLead, wrap(lead("React", t.ts, t.tsLead) + filter(t, symbols)));
  const map = join(
    Object.entries(topics),
    ([k, [n, , area, more]]) =>
      `<tr><th><a href="${href("product/" + k)}">${A[k].name}</a></th><td><a href="${href("functional/" + k)}">${t.rules}</a></td><td><a href="${href("manual/" + k)}">${t.guide}</a> · <a href="${docUrl(chapter(n).key)}">${n}</a></td><td><a href="${href("developers/api/" + area)}">${area}</a></td><td><a href="${url("reference/go/internal/api/" + area + "/")}">Go ↗</a></td></tr>`,
  );
  page(
    "developers/map",
    t.coverage,
    t.sections,
    wrap(lead(t.dev, t.coverage, t.sections) + `<div class="table-wrap"><table>${map}</table></div>`),
  );
}
