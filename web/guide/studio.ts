// Lo «studio» delle guide: riprende la pagina mentre uno script la usa come farebbe una persona.
//
// Che cosa fa, e perché non basta il video di Playwright:
//  - riprende i fotogrammi dal browser a doppia densità (CDP, Page.startScreencast) e li monta con
//    ffmpeg in un MP4 1920×1080 nitido; il video di Playwright è a bassa risoluzione e sfoca il testo;
//  - disegna un puntatore che si muove con una curva morbida e segna i clic, perché in una ripresa
//    senza puntatore non si capisce dove si è premuto;
//  - mostra il cartello d'apertura e di chiusura e la didascalia di ogni passo nella lingua del
//    video, e scrive le stesse didascalie in un file WebVTT (sottotitoli e trascrizione);
//  - tiene ogni didascalia a schermo il tempo che serve a leggerla.
//
// Uso (un file per capitolo in capitoli/):
//
//   film({ id: "02-richieste", title: { en: "…", it: "…" }, chapter: 2 }, async (s) => {
//     await s.login("dm");
//     await s.step({ en: "Open the request list.", it: "Apri l'elenco delle richieste." }, async () => {
//       await s.click(s.page.getByRole("link", { name: s.t("Requests", "Richieste") }));
//     });
//   });
import { test, type CDPSession, type Locator, type Page } from "@playwright/test";
import { execFileSync } from "node:child_process";
import { mkdirSync, rmSync, writeFileSync } from "node:fs";
import { join, resolve } from "node:path";
import { login } from "../e2e/fixtures";

export type Lang = "en" | "it";
export type Text = { en: string; it: string };
type Cue = { from: number; to: number; text: string };

const OUT = resolve(import.meta.dirname, "..", "..", "docs", "guide", "video");
const TMP = resolve(import.meta.dirname, "..", "test-results", "guide");
const W = 1920;
const H = 1080;
const check = process.env.GUIDE_CHECK === "1";
const sleep = (ms: number) => new Promise((r) => setTimeout(r, check ? Math.min(ms, 35) : ms));
/** Tempo di lettura: circa 16 caratteri al secondo, mai meno di due secondi e mezzo. */
const readMs = (s: string) => Math.max(2500, Math.round((s.length / 16) * 1000) + 600);

// Tutto ciò che lo studio disegna sulla pagina: puntatore, clic, didascalia, cartelli, evidenza.
// Sta in un solo elemento fuori dal flusso, che non riceve eventi e non entra nell'albero d'accessibilità.
const OVERLAY = `
(() => {
  if (window.__studio) return;
  const css = \`
    #studio { position: fixed; inset: 0; z-index: 2147483647; pointer-events: none; font-family: "Atkinson Hyperlegible Next", "Atkinson Hyperlegible", system-ui, sans-serif; }
    #studio * { box-sizing: border-box; }
    #studio .cur { position: absolute; left: 0; top: 0; width: 22px; height: 22px; margin: -2px 0 0 -2px; transition: opacity .2s; filter: drop-shadow(0 1px 2px rgba(0,0,0,.45)); }
    #studio .rip { position: absolute; width: 14px; height: 14px; margin: -7px 0 0 -7px; border-radius: 50%; border: 2px solid #1d3fbf; background: rgba(29,63,191,.18); animation: studio-rip .55s ease-out forwards; }
    @keyframes studio-rip { to { transform: scale(4.2); opacity: 0; } }
    #studio .cap { position: absolute; left: 50%; bottom: 34px; transform: translateX(-50%) translateY(8px); max-width: 880px; padding: 12px 20px 13px; background: rgba(14,16,22,.92); color: #fff; font-size: 19px; line-height: 1.35; text-align: center; border-left: 4px solid #5b7cff; opacity: 0; transition: opacity .25s, transform .25s; text-wrap: balance; }
    #studio .cap.on { opacity: 1; transform: translateX(-50%) translateY(0); }
    #studio .ring { position: absolute; border: 3px solid #1d3fbf; box-shadow: 0 0 0 4px rgba(29,63,191,.18), 0 0 0 9999px rgba(14,16,22,.28); opacity: 0; transition: opacity .25s; }
    #studio .ring.on { opacity: 1; }
    #studio .card { position: absolute; inset: 0; background: #0e1016; color: #fff; display: flex; flex-direction: column; justify-content: center; padding: 0 110px; opacity: 0; transition: opacity .35s; }
    #studio .card.on { opacity: 1; }
    #studio .card .brand { font-size: 17px; letter-spacing: .22em; text-transform: uppercase; color: #9fb2ff; display: flex; align-items: center; gap: 14px; }
    #studio .card .brand i { display: inline-block; width: 34px; height: 3px; background: #5b7cff; }
    #studio .card h1 { margin: 22px 0 0; font-size: 58px; line-height: 1.08; font-weight: 700; max-width: 940px; letter-spacing: -.01em; text-wrap: balance; }
    #studio .card p { margin: 20px 0 0; font-size: 23px; line-height: 1.4; color: #c9cfdd; max-width: 820px; text-wrap: pretty; }
    #studio .card ol { margin: 26px 0 0; padding: 0; list-style: none; font-size: 21px; line-height: 1.6; color: #e6e9f2; counter-reset: n; }
    #studio .card ol li { counter-increment: n; }
    #studio .card ol li::before { content: counter(n, decimal-leading-zero); color: #9fb2ff; margin-right: 16px; font-variant-numeric: tabular-nums; }
    #studio .card .foot { position: absolute; left: 110px; bottom: 56px; font-size: 16px; color: #8d95a8; }
  \`;
  const mount = () => {
    if (document.getElementById("studio")) return;
    const st = document.createElement("style"); st.textContent = css; document.head.appendChild(st);
    const root = document.createElement("div"); root.id = "studio"; root.setAttribute("aria-hidden", "true");
    root.innerHTML = '<div class="ring"></div><div class="cap"></div><svg class="cur" viewBox="0 0 22 22"><path d="M3 2l15 8.2-6.6 1.7L15 19l-2.6 1.3-3.5-7L4 17.5z" fill="#fff" stroke="#0e1016" stroke-width="1.4" stroke-linejoin="round"/></svg><div class="card"></div>';
    document.documentElement.appendChild(root);
    const s = window.__studio; const cur = root.querySelector(".cur");
    cur.style.transform = "translate(" + s.x + "px," + s.y + "px)";
    if (s.cap) { const c = root.querySelector(".cap"); c.textContent = s.cap; c.classList.add("on"); }
  };
  window.__studio = { x: Number(sessionStorage.getItem("studio-x") ?? 640), y: Number(sessionStorage.getItem("studio-y") ?? 360), cap: sessionStorage.getItem("studio-cap") || "" };
  const q = (sel) => document.querySelector("#studio " + sel);
  Object.assign(window.__studio, {
    move(x, y) { this.x = x; this.y = y; sessionStorage.setItem("studio-x", x); sessionStorage.setItem("studio-y", y); const c = q(".cur"); if (c) c.style.transform = "translate(" + x + "px," + y + "px)"; },
    ripple() { const r = document.createElement("div"); r.className = "rip"; r.style.left = this.x + "px"; r.style.top = this.y + "px"; document.getElementById("studio")?.appendChild(r); setTimeout(() => r.remove(), 700); },
    caption(t) { this.cap = t; sessionStorage.setItem("studio-cap", t); const c = q(".cap"); if (!c) return; if (t) { c.textContent = t; c.classList.add("on"); } else c.classList.remove("on"); },
    ring(b) { const r = q(".ring"); if (!r) return; if (!b) { r.classList.remove("on"); return; } r.style.left = b.x - 6 + "px"; r.style.top = b.y - 6 + "px"; r.style.width = b.width + 12 + "px"; r.style.height = b.height + 12 + "px"; r.classList.add("on"); },
    card(html) { const c = q(".card"); if (!c) return; if (html) { c.innerHTML = html; c.classList.add("on"); } else c.classList.remove("on"); },
    pointer(on) { const c = q(".cur"); if (c) c.style.opacity = on ? "1" : "0"; },
  });
  const boot = () => { mount(); new MutationObserver(mount).observe(document.documentElement, { childList: true }); };
  if (document.readyState === "loading") document.addEventListener("DOMContentLoaded", boot); else boot();
})();
`;

export class Studio {
  private cdp!: CDPSession;
  private frames: { file: string; at: number }[] = [];
  private cues: Cue[] = [];
  private t0 = 0;
  // Il browser invia solo le variazioni. Per i tempi di lettura prolunghiamo
  // l’ultimo fotogramma stabile, mantenendo lo stesso orologio per i WebVTT.
  private hold = 0;
  private async still(ms: number) {
    if (check) return;
    const wait = Math.min(ms, 550);
    await sleep(wait);
    this.hold += ms - wait;
  }
  private n = 0;
  private x = 640;
  private y = 360;
  private dir: string;
  constructor(
    readonly page: Page,
    readonly lang: Lang,
    readonly id: string,
  ) {
    this.dir = join(TMP, `${id}.${lang}`);
  }
  /** Il testo nella lingua del video. */
  t<T>(en: T, it: T) {
    return this.lang === "en" ? en : it;
  }
  private now() {
    return Date.now() + this.hold - this.t0;
  }
  private js(fn: string, ...args: unknown[]) {
    if (check) return Promise.resolve();
    return this.page
      .evaluate(([f, a]) => (window as any).__studio?.[f as string](...(a as unknown[])), [fn, args] as const)
      .catch(() => {});
  }

  async start() {
    if (check) return;
    rmSync(this.dir, { recursive: true, force: true });
    mkdirSync(this.dir, { recursive: true });
    await this.page.addInitScript(OVERLAY);
    this.cdp = await this.page.context().newCDPSession(this.page);
    this.cdp.on("Page.screencastFrame", (f) => {
      const file = join(this.dir, `f${String(this.n++).padStart(6, "0")}.jpg`);
      writeFileSync(file, Buffer.from(f.data, "base64"));
      this.frames.push({ file, at: Date.now() + this.hold });
      this.cdp.send("Page.screencastFrameAck", { sessionId: f.sessionId }).catch(() => {});
    });
  }
  private async roll() {
    if (check || this.t0) return;
    await this.cdp.send("Page.startScreencast", { format: "jpeg", quality: 93, everyNthFrame: 1 });
    this.t0 = Date.now();
  }

  /** Accesso con una persona dei dati di esempio (fuori ripresa) e apertura della pagina di partenza. */
  async login(who: string, path = "/") {
    await login(this.page, who); // chi ha più organizzazioni (admin) entra sempre in Demo S.p.A.
    await this.page.goto(path);
    await this.settle();
  }
  /** Attende il DOM e le animazioni iniziali. I singoli passi attendono i dati che usano. */
  async settle(ms = 500) {
    await this.page.waitForLoadState("domcontentloaded");
    await sleep(Math.min(ms, 360));
  }
  async pause(ms: number) {
    await sleep(ms);
  }

  /** Cartello a tutto schermo: apertura (titolo, sottotitolo, punti del capitolo) e chiusura. */
  async card(o: { kicker: string; title: string; text?: string; points?: string[]; foot?: string }, ms = 3800) {
    const esc = (s: string) => s.replace(/[&<>]/g, (c) => ({ "&": "&amp;", "<": "&lt;", ">": "&gt;" })[c]!);
    const html =
      `<div class="brand"><i></i>${esc(o.kicker)}</div><h1>${esc(o.title)}</h1>` +
      (o.text ? `<p>${esc(o.text)}</p>` : "") +
      (o.points?.length ? `<ol>${o.points.map((p) => `<li>${esc(p)}</li>`).join("")}</ol>` : "") +
      (o.foot ? `<div class="foot">${esc(o.foot)}</div>` : "");
    await this.js("pointer", false);
    await this.js("card", html);
    await this.roll();
    const from = this.now();
    await this.still(ms);
    this.cues.push({ from, to: this.now(), text: [o.title, o.text].filter(Boolean).join(" — ") });
    await this.js("card", "");
    await this.js("pointer", true);
    await sleep(400);
  }

  /** Un passo: la didascalia entra, lo script agisce, e la didascalia resta il tempo di leggerla. */
  async step(text: Text, act?: () => Promise<void>) {
    const cap = text[this.lang];
    if (check) console.log(this.id, cap.slice(0, 40));
    await this.roll();
    await this.js("caption", cap);
    const from = this.now();
    await sleep(350);
    if (act) await act();
    await this.settle(300);
    await this.js("caption", cap); // dopo un cambio di pagina la didascalia torna dov'era
    const left = readMs(cap) - (this.now() - from);
    if (left > 0) await this.still(left);
    this.cues.push({ from, to: this.now(), text: cap });
    await this.js("ring", null);
  }

  /** Scatta le schermate solo durante la prova dei percorsi, senza cartelli né puntatore. */
  async photo(suffix = "") {
    if (!check || process.env.GUIDE_PHOTOS !== "1") return;
    const dir = join(OUT, "..", "img");
    mkdirSync(dir, { recursive: true });
    await this.page.screenshot({
      path: join(dir, `${this.id}${suffix}.${this.lang}.jpg`),
      quality: 87,
      scale: "css",
      animations: "disabled",
      style: "#studio { display:none !important }",
    });
  }

  /** Porta il puntatore su un elemento con un movimento morbido (senza premere). */
  async hover(target: Locator) {
    // Nella prova veloce Playwright ritrova anche le opzioni ridisegnate durante la ricerca.
    if (check) return target.hover();
    await target.scrollIntoViewIfNeeded();
    await sleep(80);
    const b = await target.boundingBox();
    if (!b) throw new Error("elemento non visibile");
    const tx = b.x + Math.min(b.width / 2, 160);
    const ty = b.y + b.height / 2;
    const dist = Math.hypot(tx - this.x, ty - this.y);
    const steps = Math.max(12, Math.min(45, Math.round(dist / 22)));
    const [x0, y0] = [this.x, this.y];
    for (let i = 1; i <= steps; i++) {
      const k = i / steps;
      const e = k < 0.5 ? 4 * k * k * k : 1 - Math.pow(-2 * k + 2, 3) / 2; // dentro e fuori, cubica
      const x = x0 + (tx - x0) * e;
      const y = y0 + (ty - y0) * e;
      await this.page.mouse.move(x, y);
      await this.js("move", x, y);
      await sleep(10);
    }
    this.x = tx;
    this.y = ty;
    await sleep(90);
  }
  /** Clic come lo farebbe una persona: il puntatore arriva, si ferma un attimo, preme. */
  async click(target: Locator) {
    await this.hover(target);
    await this.js("ripple");
    await sleep(120);
    await target.click();
    await this.settle(350);
  }
  /** Scrive in un campo, un carattere alla volta. */
  async type(target: Locator, text: string) {
    await this.click(target);
    await target.pressSequentially(text, { delay: check ? 5 : 33 });
    await sleep(250);
  }
  async press(key: string) {
    await this.page.keyboard.press(key);
    await this.settle(300);
  }
  /** Mette in evidenza un elemento (riquadro e resto della pagina attenuato) fino alla fine del passo. */
  async spot(target: Locator) {
    await target.scrollIntoViewIfNeeded();
    await sleep(150);
    const b = await target.boundingBox();
    if (b) await this.js("ring", b);
    await sleep(220);
  }
  /** Scorre la pagina (o un contenitore sotto il puntatore) con dolcezza. */
  async scroll(dy: number) {
    const n = Math.max(8, Math.round(Math.abs(dy) / 40));
    for (let i = 0; i < n; i++) {
      await this.page.mouse.wheel(0, dy / n);
      await sleep(18);
    }
    await sleep(350);
  }

  /** Chiude la ripresa: monta i fotogrammi, scrive il video, la copertina e i sottotitoli. */
  async finish() {
    await this.js("caption", "");
    await sleep(500);
    await this.cdp.send("Page.stopScreencast").catch(() => {});
    const end = Date.now() + this.hold;
    if (this.frames.length < 2) throw new Error("nessun fotogramma ripreso");
    // Ogni fotogramma dura fino al successivo: il browser ne manda uno solo quando la pagina cambia.
    const list =
      this.frames
        .map((f, i) => `file '${f.file}'\nduration ${(((this.frames[i + 1]?.at ?? end) - f.at) / 1000).toFixed(3)}`)
        .join("\n") + `\nfile '${this.frames.at(-1)!.file}'\n`;
    const concat = join(this.dir, "frames.txt");
    writeFileSync(concat, list);
    mkdirSync(OUT, { recursive: true });
    const base = join(OUT, `${this.id}.${this.lang}`);
    execFileSync("ffmpeg", [
      "-y",
      "-loglevel",
      "error",
      "-f",
      "concat",
      "-safe",
      "0",
      "-i",
      concat,
      "-vf",
      `scale=${W}:${H}:flags=lanczos,fps=25,format=yuv420p`,
      "-c:v",
      "libx264",
      "-preset",
      "veryfast",
      "-crf",
      "30",
      "-tune",
      "animation",
      "-movflags",
      "+faststart",
      "-an",
      `${base}.mp4`,
    ]);
    // Copertina: un fotogramma poco dopo il cartello d'apertura, quando si vede il prodotto.
    const poster = this.frames.find((f) => f.at - this.t0 > (this.cues[0]?.to ?? 0) + 1500) ?? this.frames.at(-1)!;
    execFileSync("ffmpeg", [
      "-y",
      "-loglevel",
      "error",
      "-i",
      poster.file,
      "-vf",
      "scale=1280:720:flags=lanczos",
      "-q:v",
      "3",
      `${base}.jpg`,
    ]);
    const off = this.frames[0].at - this.t0; // il video comincia dal primo fotogramma
    const ts = (ms: number) => {
      const v = Math.max(0, ms - off);
      const p = (n: number, l = 2) => String(Math.floor(n)).padStart(l, "0");
      return `${p(v / 3600000)}:${p((v / 60000) % 60)}:${p((v / 1000) % 60)}.${p(v % 1000, 3)}`;
    };
    writeFileSync(
      `${base}.vtt`,
      "WEBVTT\n\n" + this.cues.map((c, i) => `${i + 1}\n${ts(c.from)} --> ${ts(c.to)}\n${c.text}\n`).join("\n"),
    );
    rmSync(this.dir, { recursive: true, force: true });
  }
}

export type Film = {
  id: string;
  chapter: number;
  title: Text;
  intro: Text;
  points: { en: string[]; it: string[] };
  next?: Text;
};

/** Dichiara un capitolo: lo studio lo riprende una volta per lingua (i progetti «en» e «it»). */
export function film(f: Film, run: (s: Studio) => Promise<void>) {
  test(`${f.id} ${f.title.it}`, async ({ page }, info) => {
    const lang = info.project.name as Lang;
    const s = new Studio(page, lang, f.id);
    await s.start();
    (s as any).film = f;
    page.setDefaultTimeout(10_000);
    await run(s);
    await s.card(
      {
        kicker: "Regia",
        title: s.t("That's it for this chapter.", "Fine del capitolo."),
        text: f.next?.[lang],
        foot: "github.com/ivseb/regia",
      },
      3200,
    );
    if (!check) await s.finish();
  });
}

/** Cartello d'apertura del capitolo, da chiamare dopo l'accesso. */
export async function opening(s: Studio, f: Film) {
  await s.card(
    {
      kicker: s.t(`Regia · Hands-on guides · Chapter ${f.chapter}`, `Regia · Guide pratiche · Capitolo ${f.chapter}`),
      title: f.title[s.lang],
      text: f.intro[s.lang],
      points: f.points[s.lang],
    },
    5200,
  );
}
