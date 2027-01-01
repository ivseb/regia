// Lo sviluppatore del fornitore lavora sulle story e sui difetti dell'applicazione affidata: le vede nel
// suo portale, ne modifica titolo e descrizione, crea un difetto, e non vede il lavoro delle altre
// applicazioni (internal/api/suppliers/supplier_work.go).
import { test, expect } from "@playwright/test";
import { PASSWORD, apiAs, call, uniq } from "../fixtures";
import { createHmac } from "node:crypto";

function totp(secretB32: string) {
  const alphabet = "ABCDEFGHIJKLMNOPQRSTUVWXYZ234567";
  let bits = "";
  for (const c of secretB32.replace(/[\s=]/g, "").toUpperCase())
    bits += alphabet.indexOf(c).toString(2).padStart(5, "0");
  const key = Buffer.from(bits.match(/.{8}/g)!.map((b) => parseInt(b, 2)));
  const msg = Buffer.alloc(8);
  msg.writeBigUInt64BE(BigInt(Math.floor(Date.now() / 1000 / 30)));
  const h = createHmac("sha1", key).update(msg).digest();
  const off = h[h.length - 1] & 0x0f;
  return String((h.readUInt32BE(off) & 0x7fffffff) % 1_000_000).padStart(6, "0");
}

test("il fornitore lavora su story e difetti dell'applicazione affidata", async ({ browser, playwright, baseURL }) => {
  test.setTimeout(90_000);
  const tag = Date.now().toString(36).toUpperCase().slice(-5) + Math.floor(Math.random() * 100);
  const mob = { code: `MB${tag}`, name: uniq("App Mobile") };
  const web = { code: `WB${tag}`, name: uniq("Portale clienti") };
  const { req } = await apiAs(playwright, baseURL!, "admin");
  await call(req, "POST", "/api/v1/architecture/applications/import", {
    csv:
      "codice;nome;criticita;funzione_critica;classificazione_dati;team;asset\n" +
      `${mob.code};${mob.name};media;no;pubblici;;\n${web.code};${web.name};media;no;pubblici;;\n`,
  });
  const keyOf = async (a: { code: string; name: string }) =>
    (
      await call<{ items: { key: string; code: string }[] }>(
        req,
        "GET",
        `/api/v1/architecture/applications?q=${encodeURIComponent(a.name)}`,
      )
    ).items.find((x) => x.code === a.code)!.key;
  const mobKey = await keyOf(mob);
  const webKey = await keyOf(web);
  const spaces = await call<{ items: { key: string }[] }>(req, "GET", "/api/v1/work/spaces");
  const space = spaces.items[0].key;
  const item = async (type: string, title: string, app: string) => {
    const el = await call<{ key: string }>(req, "POST", `/api/v1/work/spaces/${space}/items`, { type, title });
    await call(req, "POST", `/api/v1/elements/${el.key}/links`, { type: "relates", direction: "out", target: app });
    return el.key;
  };
  const story = uniq("Impronta digitale");
  const hidden = uniq("Home del portale");
  await item("story", story, mobKey);
  await item("story", hidden, webKey);

  const sup = await call<{ id: string }>(req, "POST", "/api/v1/suppliers", { name: uniq("Acme") });
  const email = `${uniq("dev").replace(" ", "-")}@demo.test`;
  const inv = await call<{ link: { path: string } }>(req, "POST", `/api/v1/suppliers/${sup.id}/members`, {
    email,
    display_name: `Dev ${tag}`,
    mode: "invite",
  });
  const ends = new Date(Date.now() + 60 * 86_400_000).toISOString().slice(0, 10);
  await call(req, "POST", `/api/v1/suppliers/${sup.id}/assignments`, { application: mobKey, ends_on: ends });
  await req.dispose();

  const ctx = await browser.newContext({ baseURL });
  try {
    const sp = await ctx.newPage();
    await call(sp.request, "POST", `/api/v1/auth/invitations/${inv.link.path.split("/").pop()}/accept`, {
      display_name: `Dev ${tag}`,
      password: PASSWORD,
    });
    await call(sp.request, "POST", "/api/v1/auth/login", { email, password: PASSWORD });
    const mfa = await call<{ secret: string }>(sp.request, "POST", "/api/v1/auth/mfa/setup");
    await call(sp.request, "POST", "/api/v1/auth/mfa/setup/confirm", { code: totp(mfa.secret.replace(/\s/g, "")) });

    await sp.goto("/supplier");
    const work = sp.getByTestId("supplier-app-work");
    const rows = work.getByTestId("supplier-work-row");
    await expect(rows).toHaveCount(1);
    await expect(work).not.toContainText(hidden);
    await rows.filter({ hasText: story }).getByRole("button").first().click();

    // Modifica di titolo e descrizione.
    const renamed = `${story} v2`;
    await work.getByLabel("Titolo", { exact: true }).fill(renamed);
    await work.getByLabel("Descrizione").fill("Con il lettore del telefono");
    await work.getByRole("button", { name: "Salva", exact: true }).click();
    await expect(work.getByText("Modifiche salvate.")).toBeVisible();
    await expect(rows.filter({ hasText: renamed })).toHaveCount(1);

    // Un difetto nuovo.
    const defect = uniq("Crash all'avvio");
    await work.getByRole("button", { name: "Segnala un difetto" }).click();
    await work.getByLabel("Titolo del difetto").fill(defect);
    await work.getByRole("button", { name: "Crea il difetto" }).click();
    await expect(rows.filter({ hasText: defect })).toHaveCount(1);
    await expect(rows).toHaveCount(2);

    // Il lavoro di un'altra applicazione resta chiuso, anche per indirizzo.
    const r = await sp.request.get(`/api/v1/supplier-portal/work/${webKey}`);
    expect(r.status()).toBe(404);
  } finally {
    await ctx.close();
  }
});
