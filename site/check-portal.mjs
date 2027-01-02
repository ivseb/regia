import assert from "node:assert/strict";
import fs from "node:fs";
import path from "node:path";
import { fileURLToPath } from "node:url";
import { chromium } from "@playwright/test";
import { AxeBuilder } from "@axe-core/playwright";
import { catalogs, topics, roles, scenarios } from "./catalog.mjs";
import { manualSections, manualUrl } from "../web/src/lib/manual.ts";

const dist = fileURLToPath(new URL("./dist/", import.meta.url));
const read = (file) => fs.readFileSync(path.join(dist, file), "utf8");
const origin = "https://regia.test";
const base = ("/" + (process.env.SITE_BASE ?? "regia") + "/").replace(/\/+/g, "/");
const address = origin + base;

function keys(object, prefix = "") {
  if (typeof object === "string") {
    assert.ok(object.trim(), prefix);
    return [prefix];
  }
  return Object.entries(object)
    .flatMap(([k, v]) => keys(v, prefix + "." + k))
    .sort();
}
assert.deepEqual(keys(catalogs.it), keys(catalogs.en));
assert.deepEqual(Object.keys(topics).sort(), Object.keys(manualSections).sort());
assert.deepEqual(Object.keys(catalogs.it.journeys).sort(), Object.keys({ ...roles, ...scenarios }).sort());
const anchors = new Map();
function checkResult(target) {
  assert.ok(target.startsWith(base), target);
  const [file, id] = target.slice(base.length).split("#");
  if (!anchors.has(file)) {
    const html = read(file + "index.html");
    anchors.set(file, new Set([...html.matchAll(/ id="([^"]+)"/g)].map((m) => m[1])));
  }
  if (id) assert.ok(anchors.get(file).has(id), target);
}
for (const [file, , symbols] of JSON.parse(read("go-symbols.json"))) {
  checkResult(file);
  for (const id of symbols) checkResult(file + "#" + id);
}
for (const lang of ["it", "en"]) {
  for (const [target] of JSON.parse(read("search-" + lang + ".json"))) checkResult(target);
  const prefix = lang === "en" ? "en/" : "";
  for (const [k, routes] of Object.entries(manualSections)) {
    for (const route of routes) assert.ok(manualUrl(route, lang).endsWith("/" + prefix + "manual/" + k + "/"), route);
    for (const kind of ["product", "functional", "manual"])
      assert.ok(read(prefix + kind + "/" + k + "/index.html").includes('lang="' + lang + '"'), k);
  }
  const offline = read(prefix + "manual/print/manual.html");
  assert.doesNotMatch(offline, /<img src="(?!data:)/);
  assert.equal(offline.match(/<article /g)?.length, 13);
}
for (const file of ["components/help.tsx", "lib/pipelinePieces.ts"]) {
  const src = fs.readFileSync(new URL("../web/src/" + file, import.meta.url), "utf8");
  for (const [, p] of src.matchAll(/https:\/\/ivseb\.github\.io\/regia\/(documentazione\/[^"]+)/g))
    read(p + "index.html");
}

const spec = JSON.parse(read("openapi/integration.json"));
assert.ok(!spec.paths["/api/v1/admin/groups"]);
const ids = new Set();
for (const [route, methods] of Object.entries(spec.paths)) {
  for (const op of Object.values(methods)) {
    assert.ok(op.operationId && !ids.has(op.operationId), route);
    ids.add(op.operationId);
    for (const [, name] of route.matchAll(/\{([^}]+)\}/g))
      assert.ok(
        op.parameters?.some((p) => p.name === name && p.in === "path" && p.required),
        route,
      );
    for (const auth of op.security)
      for (const key of Object.keys(auth)) assert.ok(Object.hasOwn(spec.components.securitySchemes, key), route);
  }
}
const gate = spec.paths["/api/v1/devsecops/gate"].post;
assert.deepEqual(gate.security, [{ bearer: [] }]);
assert.ok(gate.responses["409"].content["application/problem+json"].schema.properties.reasons);
const body = gate.requestBody.content["application/json"];
const model = spec.components.schemas[body.schema.$ref.split("/").pop()];
assert.ok(model.required.every((key) => Object.hasOwn(body.example, key)));
for (const [, name] of JSON.stringify(spec).matchAll(/"\$ref":"#\/components\/schemas\/([^"]+)"/g))
  assert.ok(spec.components.schemas[name], name);
const total = fs
  .readdirSync(path.join(dist, "openapi"))
  .filter((f) => f !== "integration.json")
  .reduce((n, f) => n + Object.values(JSON.parse(read("openapi/" + f)).paths).flatMap(Object.keys).length, 0);
const routes = fs
  .readFileSync(new URL("../internal/api/testdata/routes.tsv", import.meta.url), "utf8")
  .match(/^[A-Z]+ \//gm);
assert.equal(total, routes.length);

const browser = await chromium.launch();
const context = await browser.newContext({ reducedMotion: "reduce" });
const errors = [];
try {
  // Anche i test della ricerca e dei media usano soltanto ciò che pubblicherà Pages.
  await context.route("**/*", (route) => {
    const url = new URL(route.request().url());
    const rel = url.pathname.slice(base.length);
    if (url.origin !== origin || !url.pathname.startsWith(base)) return route.abort();
    const file = path.join(dist, rel, rel.endsWith("/") || !rel ? "index.html" : "");
    if (!file.startsWith(dist) || !fs.existsSync(file)) return route.fulfill({ status: 404 });
    return route.fulfill({ path: file });
  });
  const page = await context.newPage();
  page.setDefaultTimeout(5000);
  page.on("pageerror", (error) => errors.push(String(error)));
  const visit = async (target, axe = false) => {
    await page.goto(address + target);
    await page.evaluate(() => document.fonts.ready);
    assert.ok(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth), target);
    if (!axe) return;
    const analysis = await new AxeBuilder({ page }).withTags(["wcag2a", "wcag2aa", "wcag21a", "wcag21aa"]).analyze();
    for (const issue of analysis.violations)
      errors.push([target, issue.id, issue.nodes.slice(0, 2).map((n) => n.target)]);
  };
  await visit("", true);
  await page.locator('.rail [data-choose="2"]').click();
  await page.locator('[data-view="2"] .shot').click();
  await page.locator("dialog.zoom[open]").waitFor();
  await page.keyboard.press("Escape");
  await page.keyboard.press("Control+k");
  await page.locator(".lookup input").fill("POST /api/v1/devsecops/gate");
  await page.locator(".lookup a").first().click();
  await page.locator("#devsecops_gateDecide[open]").waitFor();
  await visit("resources/integrations/", true);
  await page.locator('main a[href$="#devsecops_gateDecide"]').click();
  await page.locator("#devsecops_gateDecide[open]").waitFor();
  await visit("developers/api/", true);
  await visit("manual/devsecops/", true);
  await visit("demo/", true);
  await page.locator('#voltaria [data-view="0"] .primary').click();
  await page.locator('#voltaria [data-view="1"]').waitFor();
  await page.locator(".simulator input").last().check();
  await page.locator("output.overrun").waitFor();
  await page.setViewportSize({ width: 390, height: 844 });
  await page.emulateMedia({ colorScheme: "dark" });
  await visit("en/", true);
  await page.locator(".toggle").click();
  await page.locator("#primary .drop").first().locator("summary").click();
  await page.locator('#primary a[href$="/product/portfolio/"]').click();
  await page.locator("h1").waitFor();
  await visit("en/manual/", true);
  await page.locator("[data-filter] input").fill("sprint");
  assert.ok(await page.locator(".task-grid a[data-filter-item]:visible").count());
  await visit("documentazione/guide/02-requests/", true);
  await visit("developers/database/");
  await page.locator("[data-filter] input").fill("demand_campaigns");
  await page.locator("#demand_campaigns > summary").click();
  await page.locator("#demand_campaigns table").waitFor();
  await visit("developers/typescript/");
  await page.locator("[data-filter] input").fill("manualUrl");
  await page.locator("details[data-filter-item]:visible").first().waitFor();
  assert.deepEqual(errors, []);
  console.log(`Verificati cataloghi, manuali, ${total} operazioni, navigazione e accessibilità.`);
} finally {
  await browser.close();
}
