// Funzione autonoma, eseguita da Playwright nel browser. Misura il testo effettivo:
// un contenitore largo zero può comunque mostrare il nome su una lettera per riga.
export function misuraLeggibilita() {
  const problemi: { causa: string; testo: string; larghezza: number; righe: number; y: number }[] = [];
  const root = document.documentElement;
  if (root.scrollWidth > root.clientWidth + 1) {
    problemi.push({ causa: "pagina più larga della finestra", testo: "", larghezza: root.scrollWidth, righe: 0, y: 0 });
  }
  const walker = document.createTreeWalker(document.body, NodeFilter.SHOW_TEXT);
  const range = document.createRange();
  for (let node = walker.nextNode(); node; node = walker.nextNode()) {
    const testo = node.textContent?.trim().replace(/\s+/g, " ") ?? "";
    const el = node.parentElement;
    if (testo.length < 6 || !el || el.closest("svg, option, script, style, .sr-only, [hidden], [inert]")) continue;
    range.selectNodeContents(node);
    const rects = Array.from(range.getClientRects()).filter((r) => r.width > 0 && r.height > 3);
    if (rects.length < 3) continue;
    const style = getComputedStyle(el);
    if (
      style.visibility !== "visible" ||
      style.writingMode !== "horizontal-tb" ||
      style.whiteSpace === "pre" ||
      !el.checkVisibility({ opacityProperty: true })
    )
      continue;
    // Un testo bidirezionale può avere più frammenti sulla stessa riga.
    const righe = new Map<number, number>();
    for (const rect of rects) {
      const top = Math.round(rect.top);
      righe.set(top, (righe.get(top) ?? 0) + rect.width);
    }
    const larghezza = Math.round(Math.max(...righe.values()));
    if (righe.size >= 3 && (larghezza <= 32 || (righe.size >= 4 && testo.length / righe.size < 3.6))) {
      problemi.push({
        causa: "testo compresso",
        testo: testo.slice(0, 120),
        larghezza,
        righe: righe.size,
        y: Math.round(rects[0].top + scrollY),
      });
    }
  }
  return problemi;
}
