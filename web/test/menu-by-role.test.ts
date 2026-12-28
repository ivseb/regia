import { test } from "node:test";
import assert from "node:assert/strict";
import { registerHooks } from "node:module";
import { setLang } from "../src/i18n/core.ts";
import type { Me } from "../src/api/index.ts";

// Gli import senza estensione trovano il file .ts (Node non li risolve da solo); il client dell'API qui non serve.
registerHooks({
  resolve(specifier, context, next) {
    if (/^\.{1,2}\/(api|http|api\/typesApi)$/.test(specifier) && context.parentURL?.includes("/src/"))
      return {
        url: "data:text/javascript,export const call = () => {}; export const q = String; export const queryString = String; export const newLabel = String;",
        shortCircuit: true,
      };
    if (specifier.startsWith(".") && !/\.[a-z]+$/.test(specifier) && context.parentURL?.includes("/src/"))
      return next(`${specifier}.ts`, context);
    return next(specifier, context);
  },
});
await setLang("it", false);
const { buildNav, menuTrimmed, navPages } = await import("../src/nav.ts");
const { configEntries, ownEntries } = await import("../src/configHub/configIndex.ts");

// Ciò che l'appartenenza alla società dà a chiunque: legge, commenta e apre richieste.
const FROM_UNITS = ["element.read", "comment.write", "request.open"];
const me = (org: string[], more: object = {}): Me =>
  ({
    active_tenant: {
      permissions: [...new Set([...org, ...FROM_UNITS])],
      org_permissions: org,
      modules: {},
      config: [],
      ...more,
    },
  }) as unknown as Me;
const names = { plural: (_k: string, f: string) => f, create: (_k: string, f: string) => f };
const COMMON = ["demand", "projects", "documents"];
const menu = (who: Me, areas: string[], all = false) =>
  buildNav(who, {}, undefined, { areas, all, path: "/todo" }).flatMap((s) => s.items.map((i) => i.to));

const finance = me(["element.read", "finance.read", "finance.write", "provider.read"], { manages_units: true });

test("la finanza vede richieste, budget e progetti; non DevSecOps, board né configurazione", () => {
  const pages = menu(finance, COMMON);
  for (const to of ["/requests", "/finance", "/projects", "/documents"]) assert.ok(pages.includes(to), to);
  for (const to of [
    "/devsecops/pipeline",
    "/devsecops",
    "/delivery/board",
    "/releases",
    "/architecture",
    "/settings",
    "/settings/proposals",
    "/settings/calendars",
  ])
    assert.ok(!pages.includes(to), to);
  // Guida un'unità: la sua pagina è lavoro suo, l'organigramma intero no.
  assert.ok(pages.includes("/my-units"));
  assert.ok(!pages.includes("/settings/organization"));
});

test("chi guida un'unità legge «Il mio reparto», chi ne guida più d'una «I miei reparti», chi gestisce tutto l'organigramma nessuna delle due", () => {
  const label = (more: object) =>
    buildNav(me(["element.read"], more), {}, undefined, { areas: COMMON, all: false, path: "/todo" })
      .flatMap((s) => s.items)
      .find((i) => i.to === "/my-units")?.label;
  assert.equal(label({ manages_units: true, led_unit_kinds: ["department"] }), "Il mio reparto");
  assert.equal(label({ manages_units: true, led_unit_kinds: ["division", "team"] }), "I miei reparti");
  assert.equal(label({ manages_units: true, led_unit_kinds: ["program"] }), "Il mio programma");
  assert.equal(label({}), undefined);
  const config = [{ area: "organization", all: true, objects: [] }];
  assert.equal(label({ manages_units: true, led_unit_kinds: ["department"], config }), undefined);
});

test("ciò che non è nel menu si trova con «Mostra tutto il menu», cercando e aprendo l'indirizzo", () => {
  assert.ok(menuTrimmed(finance, {}, names, { areas: COMMON, path: "/todo" }));
  assert.ok(menu(finance, COMMON, true).includes("/delivery/board"));
  assert.ok(navPages(finance).some((p) => p.to === "/devsecops/pipeline"));
  const open = buildNav(finance, {}, undefined, { areas: COMMON, all: false, path: "/devsecops/pipeline" });
  assert.ok(open.flatMap((s) => s.items).some((i) => i.to === "/devsecops/pipeline"));
});

test("Delivery si divide: board, test e rilasci seguono ognuno la sua area", () => {
  const tester = me(["element.read", "testing.execute"]);
  assert.deepEqual(
    menu(tester, [...COMMON, "testing"]).filter((to) => to === "/test" || to === "/delivery/board"),
    ["/test"],
  );
  assert.ok(menu(tester, [...COMMON, "releases"]).includes("/releases"));
});

test("l'indice della configurazione mostra solo ciò che si può cambiare", () => {
  assert.deepEqual(ownEntries(configEntries(me(["element.read"], { manages_units: true }))), []);
  // Le modifiche che valgono per tutti non si aprono con i permessi della propria unità.
  assert.ok(configEntries(me(["element.read"])).find((e) => e.id === "spaces")?.readOnly);
  assert.ok(!configEntries(finance).some((e) => e.id === "calendari"));
  const manager = me(["element.read"], { config: [{ area: "organization", all: true, objects: [] }] });
  assert.deepEqual(
    ownEntries(configEntries(manager))
      .filter((e) => !e.minor)
      .map((e) => e.id),
    ["org", "calendari"],
  );
  assert.ok(menu(manager, COMMON).includes("/settings"));
});
