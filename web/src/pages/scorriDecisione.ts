// Chi arriva sulla scheda per decidere trova i pulsanti in vista, senza perdere il titolo (verifica di
// usabilità: sul telefono la pagina partiva già scorsa e il titolo non si vedeva). Provato da `pnpm test`
// (web/test/scorri-decisione.test.ts).

/**
 * Lo scorrimento verticale con cui la decisione si vede intera, il meno possibile e mai oltre il titolo.
 * Le misure sono quelle di getBoundingClientRect (relative alla finestra) più lo scorrimento attuale.
 */
export function decisionScroll(p: {
  scrollY: number;
  viewport: number;
  titleTop: number;
  decisionTop: number;
  decisionBottom: number;
  margin?: number;
}): number {
  const margin = p.margin ?? 16;
  // Già in vista tutta: non si muove nulla.
  if (p.decisionTop >= 0 && p.decisionBottom + margin <= p.viewport) return p.scrollY;
  const needed = p.scrollY + p.decisionBottom + margin - p.viewport;
  const titleLimit = p.scrollY + p.titleTop - 8;
  return Math.max(0, Math.min(needed, titleLimit));
}

/** Scorre la pagina sulla decisione dentro `root`, tenendo in vista il titolo (h1) della scheda. */
export function scrollToDecision(root: HTMLElement | null) {
  const box = root?.querySelector("[data-decision]");
  if (!box) return;
  const title = document.querySelector("main h1");
  const r = box.getBoundingClientRect();
  const top = decisionScroll({
    scrollY: window.scrollY,
    viewport: window.innerHeight,
    titleTop: title ? title.getBoundingClientRect().top : r.top,
    decisionTop: r.top,
    decisionBottom: r.bottom,
  });
  if (top !== window.scrollY) window.scrollTo({ top, behavior: "auto" });
}

/**
 * Come scrollToDecision, ma ripetuto finché la pagina si assesta (le parti sopra la decisione arrivano dopo e
 * la spingono in basso), al massimo per `ms` e mai dopo che la persona ha scorso da sé. Restituisce lo stop.
 */
export function scrollToDecisionSettled(root: HTMLElement | null, ms = 1500): () => void {
  let moved = false;
  const mine = () => {
    moved = true;
  };
  const run = () => {
    if (!moved) scrollToDecision(root);
  };
  const opts: AddEventListenerOptions = { passive: true };
  window.addEventListener("wheel", mine, opts);
  window.addEventListener("touchstart", mine, opts);
  window.addEventListener("keydown", mine, opts);
  run();
  const ro = typeof ResizeObserver === "undefined" ? null : new ResizeObserver(run);
  ro?.observe(document.body);
  let timer = 0;
  const stop = () => {
    window.clearTimeout(timer);
    ro?.disconnect();
    window.removeEventListener("wheel", mine);
    window.removeEventListener("touchstart", mine);
    window.removeEventListener("keydown", mine);
  };
  timer = window.setTimeout(stop, ms);
  return stop;
}
