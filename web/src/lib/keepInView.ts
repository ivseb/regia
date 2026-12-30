const LONG_ENOUGH = 5_000;
const HANDS = ["wheel", "touchstart", "pointerdown", "keydown"] as const;

/**
 * Porta un elemento in vista e ce lo tiene mentre la pagina finisce di caricarsi: ciò che compare sopra lo spingerebbe
 * fuori dallo schermo. Smette appena chi legge tocca la pagina, o dopo qualche secondo. Restituisce come smettere prima.
 */
export function keepInView(el: Element): () => void {
  const go = () => el.scrollIntoView();
  const watch = new ResizeObserver(go);
  const stop = () => {
    watch.disconnect();
    window.clearTimeout(timer);
    for (const h of HANDS) window.removeEventListener(h, stop);
  };
  const timer = window.setTimeout(stop, LONG_ENOUGH);
  for (const h of HANDS) window.addEventListener(h, stop, { passive: true });
  go();
  watch.observe(document.body);
  return stop;
}
