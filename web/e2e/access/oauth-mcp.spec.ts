// Collegamento di un'app con OAuth al server MCP (docs/ai-mcp.md «Collegare con OAuth»): l'app si
// registra da sola, apre /oauth/authorize, Regia chiede l'accesso (se manca la sessione) e poi il
// consenso nella pagina /autorizza; con «Consenti» torna all'app con il codice, che vale i token.
// L'app compare poi in Profilo → «App collegate» e si scollega da lì. Anche a 375 px, con axe.
// In un'organizzazione creata apposta: niente cambia per gli altri test.
import { test, expect, type Page } from "@playwright/test";
import { createRequire } from "node:module";
import { createHash, randomBytes } from "node:crypto";
import { PASSWORD, apiAs, call, createTenant, expectNoHorizontalScroll, login } from "../fixtures";

const axePath = createRequire(import.meta.url).resolve("axe-core/axe.min.js");
test.use({ bypassCSP: true });

async function seriousA11y(page: Page): Promise<unknown[]> {
  await page.addScriptTag({ path: axePath });
  return page.evaluate(async () => {
    // @ts-expect-error axe è globale dopo addScriptTag
    const r = await window.axe.run(document, {
      runOnly: { type: "tag", values: ["wcag2a", "wcag2aa", "wcag21a", "wcag21aa"] },
      resultTypes: ["violations"],
    });
    return r.violations
      .filter((v: { impact: string }) => v.impact === "serious" || v.impact === "critical")
      .map((v: { id: string; help: string; nodes: { target: string[] }[] }) => ({
        id: v.id,
        help: v.help,
        targets: v.nodes.slice(0, 5).map((n) => n.target),
      }));
  });
}

const REDIRECT = "http://127.0.0.1:53682/callback";
const CLIENT = "Assistente e2e";
let TENANT = "";
let CLIENT_ID = "";

function pkce() {
  const verifier = randomBytes(32).toString("base64url");
  const challenge = createHash("sha256").update(verifier).digest("base64url");
  return { verifier, challenge };
}

function authorizeURL(baseURL: string, challenge: string, state: string) {
  const q = new URLSearchParams({
    response_type: "code",
    client_id: CLIENT_ID,
    redirect_uri: REDIRECT,
    state,
    scope: "mcp:read mcp:write",
    code_challenge: challenge,
    code_challenge_method: "S256",
    resource: `${baseURL}/api/v1/mcp`,
  });
  return `/oauth/authorize?${q}`;
}

/** Intercetta il ritorno all'app (che in un test non esiste) e restituisce i parametri. */
async function catchRedirect(page: Page): Promise<URLSearchParams> {
  let seen = "";
  await page.route(`${REDIRECT}**`, (route) => {
    seen = route.request().url();
    return route.fulfill({ status: 200, contentType: "text/plain", body: "ok" });
  });
  await expect.poll(() => seen, { timeout: 10_000 }).not.toBe("");
  return new URL(seen).searchParams;
}

test.describe("Collegamento con OAuth del server MCP", () => {
  test.describe.configure({ mode: "serial" });

  test.beforeAll(async ({ playwright, baseURL }) => {
    const { req: platform } = await apiAs(playwright, baseURL!, "admin");
    const slug = `oauth-${Date.now().toString(36)}${Math.floor(Math.random() * 1e4).toString(36)}`;
    await createTenant(platform, "Org OAuth " + slug, slug);
    await platform.dispose();
    TENANT = slug;
    const { req } = await apiAs(playwright, baseURL!, "admin", slug);
    await call(req, "PUT", "/api/v1/ai/settings", { mcp_enabled: true });
    // Registrazione dinamica, come fa l'app (senza sessione).
    const reg = await req.post("/oauth/register", {
      data: { client_name: CLIENT, redirect_uris: [REDIRECT], token_endpoint_auth_method: "none" },
    });
    expect(reg.status()).toBe(201);
    CLIENT_ID = ((await reg.json()) as { client_id: string }).client_id;
    await req.dispose();
  });

  test("senza sessione: accesso, poi consenso a 375 px con axe, ritorno all'app con il codice", async ({
    page,
    baseURL,
  }) => {
    await page.setViewportSize({ width: 375, height: 812 });
    const { verifier, challenge } = pkce();
    await page.goto(authorizeURL(baseURL!, challenge, "stato-1"));
    // Niente sessione: compare l'accesso normale, sulla pagina del consenso.
    await expect(page).toHaveURL(/\/autorizza\?richiesta=/);
    await page.getByLabel("Email").fill("admin@demo.test");
    await page.getByLabel("Password").fill(PASSWORD);
    await page.getByRole("button", { name: "Accedi" }).click();

    const form = page.getByTestId("consenso");
    await expect(page.getByRole("heading", { name: `Collegare «${CLIENT}» a Regia?` })).toBeVisible();
    await expect(form.getByText("questo computer (un'app installata qui)")).toBeVisible();
    await expect(form.getByText("127.0.0.1:53682")).toBeVisible();
    // L'organizzazione si sceglie; quella creata apposta è disponibile.
    await form.getByRole("radio", { name: new RegExp(`Org OAuth ${TENANT}`) }).check();
    // L'app chiede anche di proporre modifiche: è proposto, e si può ridurre alla lettura.
    await expect(form.getByRole("radio", { name: /Leggere e proporre modifiche/ })).toBeChecked();
    await expectNoHorizontalScroll(page);
    expect(await seriousA11y(page)).toEqual([]);

    const back = catchRedirect(page);
    await form.getByRole("button", { name: "Consenti" }).click();
    const q = await back;
    expect(q.get("state")).toBe("stato-1");
    expect(q.get("iss")).toBe(baseURL);
    expect(q.get("code")).toMatch(/^myc_/);

    // Il codice vale i token una volta sola, con il verificatore PKCE.
    const tok = await page.request.post("/oauth/token", {
      form: {
        grant_type: "authorization_code",
        client_id: CLIENT_ID,
        code: q.get("code")!,
        redirect_uri: REDIRECT,
        code_verifier: verifier,
        resource: `${baseURL}/api/v1/mcp`,
      },
    });
    expect(tok.status()).toBe(200);
    const body = (await tok.json()) as { access_token: string; scope: string };
    expect(body.scope).toBe("mcp:read mcp:write");
    const mcp = await page.request.post("/api/v1/mcp", {
      headers: { Authorization: `Bearer ${body.access_token}`, Accept: "application/json, text/event-stream" },
      data: { jsonrpc: "2.0", id: 1, method: "tools/list", params: {} },
    });
    expect(mcp.status()).toBe(200);
    expect(await mcp.text()).toContain("conferma");
  });

  test("Rifiuta torna all'app con access_denied; un indirizzo di ritorno non registrato si ferma in Regia", async ({
    page,
    baseURL,
  }) => {
    await login(page, "admin", TENANT);
    const { challenge } = pkce();
    await page.goto(authorizeURL(baseURL!, challenge, "stato-2"));
    const back = catchRedirect(page);
    await page.getByTestId("consenso").getByRole("button", { name: "Rifiuta" }).click();
    const q = await back;
    expect(q.get("error")).toBe("access_denied");
    expect(q.get("state")).toBe("stato-2");

    await page.unrouteAll();
    await page.goto(
      authorizeURL(baseURL!, challenge, "stato-3").replace(
        encodeURIComponent(REDIRECT),
        encodeURIComponent("http://127.0.0.1:9/altro"),
      ),
    );
    await expect(page).toHaveURL(/\/autorizza\?errore=redirect/);
    await expect(page.getByRole("alert")).toContainText("non è tra quelli che ha registrato");
    // Senza PKCE la richiesta non torna all'app: la pagina dice il motivo.
    await page.goto(
      authorizeURL(baseURL!, challenge, "stato-4").replace("code_challenge_method=S256", "code_challenge_method=plain"),
    );
    await expect(page).toHaveURL(/\/autorizza\?errore=richiesta&motivo=pkce/);
    await expect(page.getByRole("alert")).toContainText("PKCE");
  });

  test("App collegate nel profilo e nella configurazione: si vede, a 375 px con axe, e si scollega", async ({
    page,
  }) => {
    await login(page, "admin", TENANT);
    await page.goto("/configurazione/ai");
    const org = page.getByTestId("mcp-oauth");
    await expect(org.getByRole("checkbox", { name: /Collegamento con OAuth acceso/ })).toBeChecked();
    await expect(org.getByTestId("app-collegata").filter({ hasText: CLIENT })).toHaveCount(1);

    await page.setViewportSize({ width: 375, height: 812 });
    await page.goto("/profilo");
    const box = page.getByTestId("app-collegate");
    const row = box.getByTestId("app-collegata").filter({ hasText: CLIENT });
    await expect(row).toHaveCount(1);
    await expect(row).toContainText("lettura e proposte");
    await expectNoHorizontalScroll(page);
    expect(await seriousA11y(page)).toEqual([]);

    await row.getByRole("button", { name: `Scollega ${CLIENT}` }).click();
    await row.getByRole("button", { name: "Conferma: scollega" }).click();
    await expect(box.getByTestId("app-collegata")).toHaveCount(0);
    await expect(box.getByText("Nessuna app collegata.", { exact: false })).toBeVisible();
  });
});
