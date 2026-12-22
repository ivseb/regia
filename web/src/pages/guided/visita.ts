// Visita guidata «La storia di una richiesta» (docs/development/guided-tour.md): lo stato è qui,
// piccolo e caricato subito, così qualunque punto dell'app la può avviare; il fumetto e i dati
// dell'esempio stanno in pages/guided/GuidedTour.tsx, caricato solo quando la visita è aperta.
// Il passo si ricorda per la scheda del browser (sessionStorage): un ricaricamento non la perde.
import { useSyncExternalStore } from "react";

export type VisitaState = { step: number } | null;

/** I passi della visita, in ordine: qui (modulo piccolo) perché anche l'invito ne dice il numero. */
export const VISITA_STEPS = [
  "richiesta",
  "valutazioni",
  "impatti",
  "approvazione",
  "progetto",
  "lavoro",
  "codice",
  "rilascio",
  "vulnerabilita",
  "certificazione",
  "fine",
] as const;
export type VisitaStep = (typeof VISITA_STEPS)[number];

const STORE_KEY = "regia.visita";
let state: VisitaState = read();
const listeners = new Set<() => void>();

function read(): VisitaState {
  try {
    const raw = sessionStorage.getItem(STORE_KEY);
    if (!raw) return null;
    const v = JSON.parse(raw) as { step?: unknown };
    return typeof v.step === "number" && v.step >= 0 ? { step: v.step } : null;
  } catch {
    return null;
  }
}

function set(next: VisitaState) {
  state = next;
  try {
    if (next) sessionStorage.setItem(STORE_KEY, JSON.stringify(next));
    else sessionStorage.removeItem(STORE_KEY);
  } catch {
    // archiviazione non disponibile: la visita resta solo in memoria
  }
  for (const l of listeners) l();
}

/** Avvia la visita dal primo passo (o da quello indicato). */
export function startVisita(step = 0) {
  set({ step });
}

export function goVisita(step: number) {
  if (state) set({ step: Math.max(0, step) });
}

export function stopVisita() {
  set(null);
}

function subscribe(l: () => void) {
  listeners.add(l);
  return () => listeners.delete(l);
}

export function useVisita(): VisitaState {
  return useSyncExternalStore(
    subscribe,
    () => state,
    () => null,
  );
}
