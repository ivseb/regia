// Bozze dei moduli nella sessione del browser (difetti di interazione, seconda ondata): ciò che si sta
// scrivendo resta quando si cambia scheda o si rimonta la sezione, finché si salva, si annulla o si
// esce dalla pagina confermando. Gli aiuti React stanno in ui.tsx (useBozzaModulo, useAvvisoUscita).

const PREFISSO = "regia.modulo.";

export function leggiBozza<T>(chiave: string | null | undefined): T | null {
  if (!chiave) return null;
  try {
    const raw = sessionStorage.getItem(PREFISSO + chiave);
    return raw ? (JSON.parse(raw) as T) : null;
  } catch {
    return null;
  }
}

/** Scrive la bozza; null la toglie. */
export function scriviBozza(chiave: string | null | undefined, valore: unknown) {
  if (!chiave) return;
  try {
    if (valore === null || valore === undefined) sessionStorage.removeItem(PREFISSO + chiave);
    else sessionStorage.setItem(PREFISSO + chiave, JSON.stringify(valore));
  } catch {
    /* memoria del browser non disponibile: la bozza resta solo in pagina */
  }
}

// Più moduli con modifiche nella stessa pagina chiedono una volta sola: la risposta vale per lo
// stesso tentativo di uscita (i controlli di una navigazione girano di fila, senza cedere il passo
// al browser); il tentativo dopo chiede di nuovo.
let ultima: { dove: string; ok: boolean } | null = null;

/** Chiede se uscire con modifiche non salvate (window.confirm); true = si esce. */
export function confermaUscita(dove: string, domanda: string): boolean {
  if (ultima && ultima.dove === dove) return ultima.ok;
  const ok = window.confirm(domanda);
  const risposta = { dove, ok };
  ultima = risposta;
  setTimeout(() => {
    if (ultima === risposta) ultima = null;
  }, 0);
  return ok;
}

/** JSON con le chiavi in ordine: due oggetti uguali danno la stessa firma, in qualunque ordine siano scritti. */
export function firma(v: unknown): string {
  return JSON.stringify(v, (_k, x: unknown) =>
    x && typeof x === "object" && !Array.isArray(x)
      ? Object.fromEntries(
          Object.entries(x as Record<string, unknown>).sort(([a], [b]) => (a < b ? -1 : a > b ? 1 : 0)),
        )
      : x,
  );
}
