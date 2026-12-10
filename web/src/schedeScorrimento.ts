// Le barre delle schede che scorrono (telefono, molte schede) portano in vista la scheda attiva (verifica di
// usabilità, L42): «In che scheda sono?» restava senza risposta quando la scheda aperta (da indirizzo o dopo un
// clic) era fuori dallo schermo. Un solo osservatore per tutta l'applicazione: ogni elenco di schede
// (role="tablist") che compare o cambia la scheda selezionata scorre, in orizzontale e solo se serve, fino a
// mostrarla. Non tocca la posizione verticale della pagina.

const SEL = '[role="tablist"]';

/** Porta la scheda selezionata dentro la barra, al centro se c'è spazio. */
export function mostraSchedaAttiva(bar: HTMLElement): void {
  if (bar.scrollWidth <= bar.clientWidth + 1) return;
  const on = bar.querySelector<HTMLElement>('[role="tab"][aria-selected="true"]');
  if (!on) return;
  const left = on.getBoundingClientRect().left - bar.getBoundingClientRect().left + bar.scrollLeft;
  const visibleFrom = bar.scrollLeft;
  const visibleTo = visibleFrom + bar.clientWidth;
  if (left >= visibleFrom && left + on.offsetWidth <= visibleTo) return;
  bar.scrollLeft = Math.max(0, left - (bar.clientWidth - on.offsetWidth) / 2);
}

let installato = false;

/** Da chiamare una volta all'avvio (main.tsx). */
export function installaScorrimentoSchede(): void {
  if (installato || typeof MutationObserver === "undefined") return;
  installato = true;
  const da = new Set<HTMLElement>();
  let pianificato = false;
  const pianifica = (bar: HTMLElement | null) => {
    if (!bar) return;
    da.add(bar);
    if (pianificato) return;
    pianificato = true;
    // Dopo il disegno: la larghezza della barra e la posizione delle schede sono quelle vere.
    requestAnimationFrame(() => {
      pianificato = false;
      const barre = [...da];
      da.clear();
      barre.forEach((b) => b.isConnected && mostraSchedaAttiva(b));
    });
  };
  new MutationObserver((records) => {
    for (const r of records) {
      if (r.type === "attributes") {
        pianifica((r.target as Element).closest<HTMLElement>(SEL));
      } else {
        r.addedNodes.forEach((n) => {
          if (!(n instanceof HTMLElement)) return;
          if (n.matches(SEL)) pianifica(n);
          else n.querySelectorAll<HTMLElement>(SEL).forEach(pianifica);
        });
      }
    }
  }).observe(document.body, { subtree: true, childList: true, attributes: true, attributeFilter: ["aria-selected"] });
  document.querySelectorAll<HTMLElement>(SEL).forEach(pianifica);
}
