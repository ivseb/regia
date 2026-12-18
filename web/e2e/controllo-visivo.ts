// Controllo visivo: misure di disegno eseguite nel browser (testo schiacciato, contenuto fuori
// schermo, scorrimento orizzontale, testo tagliato, sovrapposizioni, bersagli piccoli, elenchi
// stretti). Non è un test funzionale: trova difetti che la lettura del testo delle pagine non
// rivela. Si lancia con CONTROLLO_VISIVO=1 (vedi controllo-visivo.spec.ts).
import type { Page } from "@playwright/test";
import { appendFileSync, mkdirSync } from "node:fs";
import { join, resolve } from "node:path";

export const CARTELLA = resolve(import.meta.dirname, "..", "test-results", "controllo-visivo");
export const DATI = join(CARTELLA, "dati");

export type Tipo = "a" | "b" | "c" | "d" | "e" | "f" | "g";
export type Difetto = {
  id: number;
  tipo: Tipo;
  testo: string;
  sel: string;
  rect: { x: number; y: number; w: number; h: number };
  dettaglio: string;
  /** Vero se per risalire alla pagina serve il controllo aperto. */
  aperto?: string;
};
export type Riga = Difetto & { pagina: string; larghezza: number; utente: string; schermata?: string };

/** Voci da non aprire mai: cambiano lo stato o cancellano. */
export const DA_NON_APRIRE =
  /elimin|rimuov|salva|invia|approva|rifiut|firma|pubblica|archivi|cancell|esci|logout|conferm|come funziona|visita|^\s*\?/i;

/**
 * Misura la pagina (o, dopo un'apertura, ciò che è cambiato: i difetti già visti si scartano a
 * valle). Gira nel browser. Ogni elemento segnalato riceve data-cv-d=<id> per ritrovarlo.
 */
export function misuraNellaPagina(larghezza: number): Difetto[] {
  const w = window as unknown as { __cv?: number };
  w.__cv = w.__cv ?? 0;
  const out: Difetto[] = [];
  const vw = document.documentElement.clientWidth;
  const vh = window.innerHeight;

  const visibile = (el: Element): boolean => {
    const r = el.getBoundingClientRect();
    if (r.width <= 0 || r.height <= 0) return false;
    // checkVisibility (Chrome) segue gli antenati: display, visibility, opacity, details chiusi.
    return (el as HTMLElement).checkVisibility({ checkOpacity: true, checkVisibilityCSS: true });
  };
  const sr = (el: Element) => {
    const r = el.getBoundingClientRect();
    return r.width <= 2 || r.height <= 2;
  };
  const sel = (el: Element): string => {
    const classi = Array.from(el.classList)
      .filter((c) => !/^\d/.test(c))
      .slice(0, 5)
      .join(".");
    const ruolo = el.getAttribute("role");
    const ant = el.parentElement
      ? el.parentElement.tagName.toLowerCase() +
        (el.parentElement.classList[0] ? "." + el.parentElement.classList[0] : "")
      : "";
    return `${ant}>${el.tagName.toLowerCase()}${ruolo ? `[${ruolo}]` : ""}${classi ? "." + classi : ""}`;
  };
  const testoDi = (el: Element) =>
    ((el as HTMLElement).innerText || el.textContent || (el as HTMLElement).getAttribute?.("aria-label") || "")
      .replace(/\s+/g, " ")
      .trim()
      .slice(0, 60);
  const aggiungi = (tipo: Tipo, el: Element, dettaglio: string) => {
    const r = el.getBoundingClientRect();
    const id = ++w.__cv!;
    el.setAttribute("data-cv-d", String(id));
    out.push({
      id,
      tipo,
      testo: testoDi(el),
      sel: sel(el),
      rect: { x: Math.round(r.x), y: Math.round(r.y), w: Math.round(r.width), h: Math.round(r.height) },
      dettaglio,
    });
  };

  const tutti = Array.from(document.body.querySelectorAll("*")).filter(
    (e) => !(e instanceof SVGElement) && !e.closest("svg") && !e.closest("[data-cv-ignora]"),
  );

  // c) scorrimento orizzontale della pagina
  const de = document.documentElement;
  if (de.scrollWidth > de.clientWidth + 0)
    aggiungi("c", document.body, `scrollWidth ${de.scrollWidth} > clientWidth ${de.clientWidth}`);

  for (const el of tutti) {
    if (el.hasAttribute("data-cv-m")) continue;
    if (!visibile(el) || sr(el)) continue;
    const cs = getComputedStyle(el);
    const fs = parseFloat(cs.fontSize) || 14;
    const r = el.getBoundingClientRect();

    // a) testo in verticale o schiacciato: solo testo proprio dell'elemento
    let proprio = "";
    for (const n of Array.from(el.childNodes)) if (n.nodeType === 3) proprio += n.textContent ?? "";
    proprio = proprio.replace(/\s+/g, " ").trim();
    const lh = parseFloat(cs.lineHeight) || fs * 1.35;
    if (proprio.length >= 4 && cs.display !== "inline" && !["SCRIPT", "STYLE", "OPTION"].includes(el.tagName)) {
      // Altezza del solo testo (non della cella o del riquadro, che le righe vicine possono allungare).
      let alto = Infinity,
        basso = -Infinity;
      for (const n of Array.from(el.childNodes)) {
        if (n.nodeType !== 3 || !(n.textContent ?? "").trim()) continue;
        const range = document.createRange();
        range.selectNodeContents(n);
        for (const q of Array.from(range.getClientRects())) {
          alto = Math.min(alto, q.top);
          basso = Math.max(basso, q.bottom);
        }
      }
      const hTesto = basso > alto ? basso - alto : 0;
      // Sotto 2 volte il carattere di larghezza: schiacciato se il testo va a capo (una parola breve su una riga, come «Tutti», sta).
      if (r.width < 2 * fs && hTesto > 1.6 * lh) {
        el.setAttribute("data-cv-m", "1");
        aggiungi(
          "a",
          el,
          `larghezza ${Math.round(r.width)} px, carattere ${fs} px, testo su ${Math.round(hTesto / lh)} righe`,
        );
        continue;
      }
      if (proprio.length < 25 && hTesto > 4 * lh + 2) {
        el.setAttribute("data-cv-m", "1");
        aggiungi(
          "a",
          el,
          `testo alto ${Math.round(hTesto)} px (${Math.round(hTesto / lh)} righe) per ${proprio.length} caratteri`,
        );
        continue;
      }
    }

    // d) testo tagliato senza rimedio
    if (
      (cs.overflowX === "hidden" || cs.overflowX === "clip") &&
      el.scrollWidth > el.clientWidth + 1 &&
      (el.textContent ?? "").trim().length > 0
    ) {
      let titolo = false;
      for (let p: Element | null = el; p && p !== document.body; p = p.parentElement)
        if (p.hasAttribute("title") || (p.hasAttribute("aria-label") && p.tagName !== "DIV")) {
          titolo = true;
          break;
        }
      // Un figlio con title (tipico di .truncate dentro una cella) basta.
      if (!titolo && el.querySelector("[title]")) titolo = true;
      // Con title l'utente può leggere il testo intero al passaggio: basta. Senza title, anche con i puntini, il resto è perso.
      if (!titolo) {
        // Immagini/barre senza testo e contenitori di scorrimento voluto sono già esclusi: overflow hidden esplicito.
        aggiungi(
          "d",
          el,
          `scrollWidth ${el.scrollWidth} > clientWidth ${el.clientWidth}, text-overflow ${cs.textOverflow}, senza title`,
        );
      }
    }
  }

  // b) pannelli aperti fuori dallo schermo; g) elenchi stretti o opzioni alte
  const pannelli = Array.from(
    document.querySelectorAll(
      '[role=listbox],[role=menu],[role=dialog],[role=alertdialog],[popover],[aria-modal="true"]',
    ),
  ).filter((e) => visibile(e) && !e.hasAttribute("data-cv-b"));
  for (const p of pannelli) {
    const r = p.getBoundingClientRect();
    const cs = getComputedStyle(p);
    const scorre = p.scrollHeight > p.clientHeight + 1 && /(auto|scroll)/.test(cs.overflowY);
    const docH = Math.max(de.scrollHeight, document.body.scrollHeight);
    // Raggiungibile con lo scorrimento: della pagina o di un antenato a scorrimento (il pannello allunga lo spazio scorrevole).
    let raggiungibile = cs.position !== "fixed" && r.bottom + window.scrollY <= docH + 1;
    if (!raggiungibile && cs.position !== "fixed") {
      for (let a: Element | null = p.parentElement; a && a !== document.body; a = a.parentElement) {
        const sa = getComputedStyle(a);
        if (!/(auto|scroll)/.test(sa.overflowY)) continue;
        const ra = a.getBoundingClientRect();
        if (r.bottom - ra.top + a.scrollTop <= a.scrollHeight + 1) {
          raggiungibile = true;
          break;
        }
      }
    }
    const motivi: string[] = [];
    if (r.left < -1) motivi.push(`esce a sinistra di ${Math.round(-r.left)} px`);
    if (r.right > vw + 1) motivi.push(`esce a destra di ${Math.round(r.right - vw)} px`);
    if (r.top < -1 && cs.position === "fixed") motivi.push(`esce in alto di ${Math.round(-r.top)} px`);
    if (r.bottom > vh + 1 && !scorre && !raggiungibile) motivi.push(`esce in basso di ${Math.round(r.bottom - vh)} px`);
    if (r.bottom > vh + 1 && cs.position === "fixed" && !scorre && r.height > vh)
      motivi.push(`più alto dello schermo (${Math.round(r.height)} > ${vh}) senza scorrimento interno`);
    if (motivi.length) aggiungi("b", p, motivi.join("; "));
    if (p.getAttribute("role") === "listbox" || p.getAttribute("role") === "menu") {
      if (r.width < 160) aggiungi("g", p, `elenco largo ${Math.round(r.width)} px`);
      for (const o of Array.from(p.querySelectorAll("[role=option],[role=menuitem]"))) {
        const ro = o.getBoundingClientRect();
        if (ro.height > 120) {
          aggiungi("g", o, `opzione alta ${Math.round(ro.height)} px`);
          break;
        }
      }
    }
    p.setAttribute("data-cv-b", "1");
  }

  // e) sovrapposizioni di elementi interattivi
  const inter = Array.from(
    document.querySelectorAll(
      "button,a[href],input:not([type=hidden]),select,textarea,[role=combobox],[role=button],[role=tab],[role=menuitem],summary",
    ),
  ).filter((e) => visibile(e) && !sr(e) && !e.closest("svg"));
  // Le schede scorrevoli possono avere parte del rettangolo dietro una
  // freccia. Solo la parte effettivamente visibile può sovrapporsi.
  const visibili = new Map<Element, DOMRect>();
  const inVista = (el: Element): boolean => {
    let { left, right, top, bottom } = el.getBoundingClientRect();
    for (let p = el.parentElement; p && p !== document.body; p = p.parentElement) {
      const s = getComputedStyle(p);
      if (s.overflowX !== "visible" || s.overflowY !== "visible") {
        const pr = p.getBoundingClientRect();
        if (s.overflowX !== "visible") {
          left = Math.max(left, pr.left);
          right = Math.min(right, pr.right);
        }
        if (s.overflowY !== "visible") {
          top = Math.max(top, pr.top);
          bottom = Math.min(bottom, pr.bottom);
        }
        if (right - left < 1 || bottom - top < 1) return false;
      }
    }
    visibili.set(el, new DOMRect(left, top, right - left, bottom - top));
    return true;
  };
  const vis = inter.filter(inVista);
  // Strato: l'antenato posizionato con z-index (elenco, finestra, intestazione fissa) in cui sta l'elemento.
  const cacheStrato = new Map<Element, Element | null>();
  const strato = (el: Element): Element | null => {
    let p: Element | null = el;
    const visitati: Element[] = [];
    let trovato: Element | null = null;
    while (p && p !== document.body) {
      if (cacheStrato.has(p)) {
        trovato = cacheStrato.get(p)!;
        break;
      }
      visitati.push(p);
      const cs = getComputedStyle(p);
      if (cs.position !== "static" && cs.zIndex !== "auto") {
        trovato = p;
        break;
      }
      p = p.parentElement;
    }
    for (const v of visitati) cacheStrato.set(v, trovato);
    return trovato;
  };
  const segnalati = new Set<Element>();
  for (let i = 0; i < vis.length; i++) {
    for (let j = i + 1; j < vis.length; j++) {
      const a = vis[i],
        b = vis[j];
      if (a.contains(b) || b.contains(a)) continue;
      // Collegamenti in linea dentro un testo che va a capo: i rettangoli si sfiorano ma il testo non si sovrappone.
      if (
        (a.tagName === "A" && getComputedStyle(a).display === "inline") ||
        (b.tagName === "A" && getComputedStyle(b).display === "inline")
      )
        continue;
      // Un elenco o una finestra aperti stanno sopra la pagina apposta: si confrontano solo elementi dello stesso strato.
      if (strato(a) !== strato(b)) continue;
      if (a.hasAttribute("data-cv-e") && b.hasAttribute("data-cv-e")) continue;
      const ra = visibili.get(a)!,
        rb = visibili.get(b)!;
      const ox = Math.min(ra.right, rb.right) - Math.max(ra.left, rb.left);
      const oy = Math.min(ra.bottom, rb.bottom) - Math.max(ra.top, rb.top);
      if (ox > 4 && oy > 4) {
        // Una label che avvolge il suo campo, o un campo con la sua etichetta sovrapposta apposta (checkbox): già esclusi da contains.
        if (segnalati.has(a) || segnalati.has(b)) continue;
        segnalati.add(a);
        segnalati.add(b);
        a.setAttribute("data-cv-e", "1");
        b.setAttribute("data-cv-e", "1");
        aggiungi(
          "e",
          a,
          `si sovrappone a «${testoDi(b).slice(0, 30)}» (${sel(b)}) di ${Math.round(ox)}×${Math.round(oy)} px`,
        );
      }
    }
  }

  // f) bersagli piccoli a 375 px
  if (larghezza <= 400) {
    for (const el of vis) {
      if (el.hasAttribute("data-cv-f")) continue;
      const r = el.getBoundingClientRect();
      const cs = getComputedStyle(el);
      // Collegamenti dentro un testo scorrevole sono letti come testo.
      if (el.tagName === "A" && cs.display === "inline") continue;
      if (el.tagName === "INPUT" && /(checkbox|radio)/.test((el as HTMLInputElement).type) && el.closest("label"))
        continue;
      if (r.height < 32 || r.width < 32) {
        el.setAttribute("data-cv-f", "1");
        aggiungi("f", el, `bersaglio ${Math.round(r.width)}×${Math.round(r.height)} px`);
      }
    }
  }
  return out;
}

/** Elenca i controlli che aprono un elenco o un pannello e li marca con data-cv-t=<n>. */
export function marcaTrigger(da: string): number {
  const re = new RegExp(da, "i");
  const sel =
    '[role=combobox],button[aria-haspopup],[aria-haspopup]:not(a):not([aria-haspopup=false]),[aria-expanded="false"]:not(a),summary';
  let n = 0;
  const visti = new Set<Element>();
  for (const el of Array.from(document.querySelectorAll(sel))) {
    if (visti.has(el)) continue;
    visti.add(el);
    if (el.closest("[data-cv-ignora]")) continue;
    const r = el.getBoundingClientRect();
    if (r.width <= 2 || r.height <= 2) continue;
    const cs = getComputedStyle(el);
    if (cs.visibility === "hidden" || cs.display === "none" || cs.pointerEvents === "none") continue;
    if ((el as HTMLButtonElement).disabled || el.getAttribute("aria-disabled") === "true") continue;
    if (el.closest("[hidden],[inert]")) continue;
    const nome = ((el as HTMLElement).innerText || "") + " " + (el.getAttribute("aria-label") || "");
    if (re.test(nome)) continue;
    // Dentro un'altra finestra aperta non si apre niente: si lavora sulla pagina ferma.
    if (el.closest('[role=dialog],[aria-modal="true"]')) continue;
    el.setAttribute("data-cv-t", String(n));
    n++;
    if (n >= 40) break;
  }
  return n;
}

export function riga(r: Riga) {
  mkdirSync(DATI, { recursive: true });
  appendFileSync(join(DATI, `${process.pid}.jsonl`), JSON.stringify(r) + "\n");
}
export function rigaPagina(r: {
  pagina: string;
  larghezza: number;
  utente: string;
  aperture: number;
  esito: string;
  candidati?: number;
  fallite?: string[];
}) {
  mkdirSync(DATI, { recursive: true });
  appendFileSync(join(DATI, `${process.pid}.jsonl`), JSON.stringify({ _pagina: true, ...r }) + "\n");
}

/** Schermata ritagliata attorno all'elemento segnalato (e al controllo aperto, se c'è). */
export async function schermata(
  page: Page,
  id: number,
  nomeFile: string,
  aperto: boolean,
): Promise<string | undefined> {
  mkdirSync(CARTELLA, { recursive: true });
  try {
    const clip = await page.evaluate(
      ([i, ap]) => {
        const el = document.querySelector(`[data-cv-d="${i}"]`) as HTMLElement | null;
        if (!el) return null;
        const prima = el.style.outline;
        el.style.outline = "3px solid #e0115f";
        el.setAttribute("data-cv-prima", prima);
        if (!ap) el.scrollIntoView({ block: "center", inline: "nearest" });
        const r = el.getBoundingClientRect();
        const t = document.querySelector('[data-cv-t][aria-expanded="true"]') as HTMLElement | null;
        let x0 = r.left,
          y0 = r.top,
          x1 = r.right,
          y1 = r.bottom;
        if (ap && t) {
          const rt = t.getBoundingClientRect();
          x0 = Math.min(x0, rt.left);
          y0 = Math.min(y0, rt.top);
          x1 = Math.max(x1, rt.right);
          y1 = Math.max(y1, rt.bottom);
        }
        const vw = document.documentElement.clientWidth,
          vh = window.innerHeight;
        const pad = 60;
        x0 = Math.max(0, x0 - pad);
        y0 = Math.max(0, y0 - pad);
        x1 = Math.min(vw, x1 + pad);
        y1 = Math.min(vh, y1 + pad);
        // Elenchi e pannelli aperti: si mostra tutto lo schermo, per vedere dove sta il pannello.
        if (ap) return { x: 0, y: 0, width: vw, height: vh };
        if (x1 - x0 < 360) {
          const c = (x0 + x1) / 2;
          x0 = Math.max(0, c - 180);
          x1 = Math.min(vw, c + 180);
        }
        if (y1 - y0 < 200) {
          const c = (y0 + y1) / 2;
          y0 = Math.max(0, c - 100);
          y1 = Math.min(vh, c + 100);
        }
        return { x: x0, y: y0, width: Math.min(x1 - x0, 900), height: Math.min(y1 - y0, 700) };
      },
      [id, aperto] as const,
    );
    if (!clip || clip.width < 5 || clip.height < 5) return undefined;
    await page.screenshot({ path: join(CARTELLA, nomeFile), clip });
    await page.evaluate((i) => {
      const el = document.querySelector(`[data-cv-d="${i}"]`) as HTMLElement | null;
      if (el) el.style.outline = el.getAttribute("data-cv-prima") ?? "";
    }, id);
    return nomeFile;
  } catch {
    return undefined;
  }
}
