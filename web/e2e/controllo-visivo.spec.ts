// Controllo visivo di tutte le pagine (vedi controllo-visivo.ts). NON gira nella suite normale:
//   CONTROLLO_VISIVO=1 E2E_PORT=8148 pnpm exec playwright test e2e/controllo-visivo.spec.ts --workers=2 --reporter=line
//   poi: node e2e/controllo-visivo-riepilogo.mjs
// Variabili facoltative: CONTROLLO_VISIVO_LARGHEZZE=1440 (o 375), -g <testo> per una pagina sola.
// Per ogni pagina e larghezza: misura la pagina ferma, poi apre uno alla volta i controlli che
// aprono elenchi o pannelli (mai pulsanti che salvano o cambiano stato) e misura ogni apertura.
import { test, type Page } from "@playwright/test";
import { accediPerVista, pagineStatiche } from "./pagine";
import { call } from "./fixtures";
import {
  DA_NON_APRIRE,
  marcaTrigger,
  misuraNellaPagina,
  riga,
  rigaPagina,
  schermata,
  type Difetto,
} from "./controllo-visivo";

test.skip(!process.env.CONTROLLO_VISIVO, "controllo visivo: parte solo con CONTROLLO_VISIVO=1");

type Voce = { path: string | ((page: Page) => Promise<string | null>); etichetta: string; utenti: string[] };
const PERSONALI = ["/portale", "/portale/nuova", "/da-fare", "/approvazioni", "/notifiche", "/profilo", "/richieste"];
const TAB = [
  "sintesi",
  "panoramica",
  "attivita",
  "dettagli",
  "analisi",
  "valutazioni",
  "requisiti",
  "piano",
  "wp",
  "milestone",
  "stato",
  "approvazioni",
  "allegati",
  "produzione",
  "gate",
  "progetti",
  "test",
];

/** Prima chiave di un tipo di elemento (query «tipo: …»), se esiste. */
const primo = (tipo: string) => async (page: Page) => {
  const r = await call<{ items: { key: string }[] }>(
    page.request,
    "GET",
    `/api/v1/elements?q=${encodeURIComponent("tipo: " + tipo)}&limit=1`,
  ).catch(() => null);
  return r?.items?.[0]?.key ?? null;
};

const voci: Voce[] = [];
for (const p of pagineStatiche)
  voci.push({ path: p, etichetta: p, utenti: PERSONALI.includes(p) ? ["admin", "richiedente", "sponsor"] : ["admin"] });
for (const k of ["DEM-4", "DEM-5", "ARC-5"]) voci.push({ path: `/e/${k}`, etichetta: `/e/${k}`, utenti: ["admin"] });
for (const [t, e] of [
  ["project", "progetto"],
  ["story", "story"],
  ["risk", "rischio"],
  ["application", "applicazione"],
  ["control", "controllo"],
] as const) {
  voci.push({
    path: async (page) => {
      const k = await primo(t)(page);
      return k ? `/e/${k}` : null;
    },
    etichetta: `/e/<${e}>`,
    utenti: ["admin"],
  });
}
voci.push({
  path: async (page) => {
    const k = await primo("project")(page);
    return k ? `/progetti/${k}/piano` : null;
  },
  etichetta: "/progetti/<progetto>/piano",
  utenti: ["admin"],
});
voci.push({ path: "/documenti/DOC-6", etichetta: "/documenti/DOC-6", utenti: ["admin"] });
voci.push({
  path: "/change/CHG0045120/certificazione",
  etichetta: "/change/CHG0045120/certificazione",
  utenti: ["admin"],
});
voci.push({ path: "/richieste/DEM-4/piano", etichetta: "/richieste/DEM-4/piano", utenti: ["admin"] });
voci.push({
  path: "/portale/richieste/DEM-4",
  etichetta: "/portale/richieste/DEM-4",
  utenti: ["admin", "richiedente"],
});
voci.push({
  path: async (page) => {
    const r = await call<{ items: { id: string }[] }>(page.request, "GET", "/api/v1/devsecops/releases").catch(
      () => null,
    );
    return r?.items?.[0] ? `/rilasci/${r.items[0].id}` : null;
  },
  etichetta: "/rilasci/<rilascio>",
  utenti: ["admin"],
});
voci.push({
  path: async (page) => {
    const r = await call<{ items: { id: string }[] }>(page.request, "GET", "/api/v1/governance/meetings").catch(
      () => null,
    );
    return r?.items?.[0] ? `/governance/sedute/${r.items[0].id}` : null;
  },
  etichetta: "/governance/sedute/<seduta>",
  utenti: ["admin"],
});
voci.push({
  path: async (page) => {
    const r = await call<{ items: { key: string }[] }>(page.request, "GET", "/api/v1/processes").catch(() => null);
    return r?.items?.[0] ? `/processi/${r.items[0].key}` : null;
  },
  etichetta: "/processi/<processo>",
  utenti: ["admin"],
});
voci.push({
  path: async (page) => {
    const r = await call<{ items: { key: string }[] }>(page.request, "GET", "/api/v1/kb/spaces").catch(() => null);
    return r?.items?.[0] ? `/documenti/spazi/${r.items[0].key}` : null;
  },
  etichetta: "/documenti/spazi/<spazio>",
  utenti: ["admin"],
});
for (const k of ["DEM-4", "ARC-5"])
  for (const t of TAB) voci.push({ path: `/e/${k}?scheda=${t}`, etichetta: `/e/${k}?scheda=${t}`, utenti: ["admin"] });

/** Pagina pronta: titolo visibile (o un secondo), poi un attimo perché i riquadri finiscano di disegnarsi. */
async function pronta(page: Page) {
  await page
    .locator("h1")
    .first()
    .waitFor({ state: "visible", timeout: 8000 })
    .catch(() => undefined);
  await page.waitForTimeout(700);
}

const larghezze = (process.env.CONTROLLO_VISIVO_LARGHEZZE || "1440,375")
  .split(",")
  .map((x) => ({ w: Number(x), h: Number(x) === 375 ? 812 : 900 }));
const contatore = new Map<string, number>();

for (const { w, h } of larghezze) {
  test.describe(`${w}`, () => {
    test.use({ viewport: { width: w, height: h }, ...(w === 375 ? { isMobile: true, hasTouch: true } : {}) });
    for (const v of voci) {
      for (const utente of v.utenti) {
        test(`${v.etichetta} · ${utente} · ${w}`, async ({ page }) => {
          test.setTimeout(150_000);
          await accediPerVista(page, utente, v.etichetta);
          page.setDefaultTimeout(5000);
          const path = typeof v.path === "string" ? v.path : await v.path(page);
          if (!path) {
            rigaPagina({ pagina: v.etichetta, larghezza: w, utente, aperture: 0, esito: "dato demo mancante" });
            return;
          }
          const risposte: number[] = [];
          page.on("response", (r) => {
            if (r.url().includes("/api/") && r.status() >= 500) risposte.push(r.status());
          });
          await page.goto(path, { timeout: 25000 });
          await pronta(page);
          await page.waitForTimeout(600);
          const destinazione = new URL(page.url()).pathname;
          const t0 = Date.now();
          const visti = new Set<string>();
          const nuovi = async (aperto?: string) => {
            const lista: Difetto[] = await page.evaluate(misuraNellaPagina, w);
            for (const d of lista) {
              const chiave = `${d.tipo}|${d.sel}|${d.testo}|${d.rect.x},${d.rect.y},${d.rect.w},${d.rect.h}`;
              const chiaveLasca = `${d.tipo}|${d.sel}|${d.testo}`;
              if (visti.has(chiave) || (d.tipo !== "b" && d.tipo !== "g" && visti.has(chiaveLasca) && !aperto))
                continue;
              visti.add(chiave);
              visti.add(chiaveLasca);
              const firma = `${d.tipo}|${d.sel}`;
              const n = contatore.get(firma) ?? 0;
              contatore.set(firma, n + 1);
              let file: string | undefined;
              if (n < 3)
                file = await schermata(
                  page,
                  d.id,
                  `${w}-${v.etichetta.replace(/[^a-z0-9]+/gi, "_")}-${utente}-${d.tipo}-${d.id}.png`,
                  !!aperto,
                );
              riga({
                ...d,
                aperto,
                pagina: v.etichetta + (path !== v.path ? ` (${path})` : ""),
                larghezza: w,
                utente,
                schermata: file,
              });
            }
          };
          await nuovi();
          let aperture = 0;
          const fallite: string[] = [];
          const n = await page.evaluate(marcaTrigger, DA_NON_APRIRE.source);
          for (let i = 0; i < n; i++) {
            let t = page.locator(`[data-cv-t="${i}"]`).first();
            if ((await t.count()) === 0) {
              await page.evaluate(marcaTrigger, DA_NON_APRIRE.source);
              t = page.locator(`[data-cv-t="${i}"]`).first();
            }
            if ((await t.count()) === 0) continue;
            const nome = (
              (await t.innerText({ timeout: 1000 }).catch(() => "")) ||
              (await t.getAttribute("aria-label", { timeout: 500 }).catch(() => null)) ||
              (await t.getAttribute("aria-haspopup", { timeout: 500 }).catch(() => null)) ||
              "controllo"
            )
              .replace(/\s+/g, " ")
              .slice(0, 40);
            const apreFinestra =
              (await t.getAttribute("aria-haspopup", { timeout: 500 }).catch(() => null)) === "dialog";
            let cliccato = false;
            for (let giro = 0; giro < 2 && !cliccato; giro++) {
              try {
                await t.scrollIntoViewIfNeeded({ timeout: 2000 });
                await t.click({ timeout: 2000 });
                cliccato = true;
              } catch (e) {
                const msg = (
                  String(e)
                    .split("\n")
                    .find((x) => /intercept|not visible|outside|unstable/.test(x)) ?? String(e).split("\n")[0]
                )
                  .replace(/\u001b\[[0-9;]*m/g, "")
                  .slice(0, 160);
                if (giro === 1 || !/intercept/.test(msg)) {
                  fallite.push(`${nome}: ${msg}`);
                  break;
                }
                // Qualcosa copre la pagina (finestra rimasta aperta dopo l'apertura precedente): si riparte dalla pagina ricaricata.
                await page.goto(path, { timeout: 25000 });
                await pronta(page);
                await page.evaluate(marcaTrigger, DA_NON_APRIRE.source);
                t = page.locator(`[data-cv-t="${i}"]`).first();
              }
            }
            if (!cliccato) continue;
            // Alla prima apertura React può ancora dover caricare il dialogo.
            // Inviare Esc prima che sia comparso salta la misura e lo lascia aperto.
            if (apreFinestra) {
              const visibile = await page
                .locator(
                  'dialog[open]:visible,[role="dialog"]:visible,[role="alertdialog"]:visible,[aria-modal="true"]:visible',
                )
                .first()
                .waitFor({ state: "visible", timeout: 4000 })
                .then(
                  () => true,
                  () => false,
                );
              if (!visibile) {
                fallite.push(`${nome}: finestra non comparsa`);
                await page.goto(path, { timeout: 25000 });
                await pronta(page);
                await page.evaluate(marcaTrigger, DA_NON_APRIRE.source);
                continue;
              }
            }
            aperture++;
            console.log(`[${v.etichetta}] ${aperture}/${n} ${nome} ${Math.round((Date.now() - t0) / 1000)}s`);
            await page.waitForTimeout(180);
            await nuovi(nome);
            await page.keyboard.press("Escape");
            await page.waitForTimeout(80);
            // Un'apertura che non si chiude con Esc (riquadro a fisarmonica) si richiude con un secondo clic.
            if ((await t.getAttribute("aria-expanded", { timeout: 500 }).catch(() => null)) === "true")
              await t.click({ timeout: 1500 }).catch(() => undefined);
            // Una finestra che resta aperta dopo Esc: si annota (difetto d'uso) e si riparte dalla pagina ricaricata.
            const finestre = page.locator(
              '[role=dialog]:visible,[aria-modal="true"]:visible,.fixed.inset-0.z-\\[60\\]:visible',
            );
            await finestre
              .first()
              .waitFor({ state: "hidden", timeout: 1500 })
              .catch(() => undefined);
            let resta = await finestre.count();
            if (resta > 0) {
              // Seconda chance: il pulsante di chiusura della finestra (non è un Esc ignorato se il pulsante c'è).
              const chiudi = finestre
                .first()
                .getByRole("button", { name: /chiudi|annulla|salta|×/i })
                .first();
              if (await chiudi.count()) {
                await chiudi.click({ timeout: 1500 }).catch(() => undefined);
                await page.waitForTimeout(300);
                resta = await finestre.count();
                if (resta === 0) fallite.push(`${nome}: Esc non chiude la finestra, il pulsante sì`);
              }
            }
            if (resta > 0) {
              fallite.push(
                `${nome}: la finestra resta aperta dopo Esc ${await finestre
                  .first()
                  .evaluate((e) => e.outerHTML.slice(0, 160), undefined, { timeout: 500 })
                  .catch(() => "")}`,
              );
              await page.goto(path, { timeout: 25000 });
              await pronta(page);
              await page.evaluate(marcaTrigger, DA_NON_APRIRE.source);
              continue;
            }
            if (new URL(page.url()).pathname !== destinazione) {
              await page.goto(path, { timeout: 25000 });
              await pronta(page);
              await page.evaluate(marcaTrigger, DA_NON_APRIRE.source);
            }
          }
          rigaPagina({
            pagina: v.etichetta,
            larghezza: w,
            utente,
            aperture,
            esito: risposte.length ? `errori server ${risposte.join(",")}` : "ok",
            candidati: n,
            fallite,
          });
        });
      }
    }
  });
}
