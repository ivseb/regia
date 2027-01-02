// La scelta vive nella scheda. Il server ricontrolla l'incarico ad ogni lettura.
// La sessione simulata non deve usare la preferenza di chi l'ha aperta.
let activeMember = "";
const listeners = new Set<() => void>();
const local = new Map<string, string>();
const keyOf = (member: string) => "regia.scope." + member;

export function bindScopeMember(member: string) {
  activeMember = member;
}

export function observeScope(fn: () => void) {
  listeners.add(fn);
  return () => {
    listeners.delete(fn);
  };
}

export function readScope(member = activeMember) {
  if (!member) return "";
  const key = keyOf(member);
  if (local.has(key)) return local.get(key)!;
  try {
    return sessionStorage.getItem(key) ?? "";
  } catch {
    return "";
  }
}

export function selectScope(member: string, id: string) {
  if (!member) return;
  const key = keyOf(member);
  local.set(key, id);
  try {
    sessionStorage.setItem(key, id);
  } catch {
    /* Resta disponibile in memoria. */
  }
  for (const fn of listeners) fn();
}

// Pagine i cui elenchi il server non restringe al perimetro (`scopedCollection` in internal/api/shared/scope_focus.go):
// il nome di un programma sopra i numeri di tutta l'organizzazione direbbe una cosa falsa.
const UNSCOPED = [
  "/my-units",
  "/my-applications",
  "/settings/organization",
  "/finance",
  "/budget",
  "/campaigns",
  "/time",
  "/projects/oversight",
  "/monitoring",
  "/indicators",
  "/external-services",
  "/devsecops/actions",
  "/devsecops/applications",
  "/devsecops/map",
  "/devsecops/pipeline",
  "/devsecops/posture",
  "/devsecops/reach",
];

/** La pagina ha elenchi che il perimetro scelto restringe. */
export const isScopedPage = (path: string) => !UNSCOPED.some((p) => path === p || path.startsWith(p + "/"));

/** Dove il selettore non si vede il perimetro non si manda: un menu di scelta ristretto di nascosto sembrerebbe vuoto. */
export function scopeHeader(path = typeof location === "undefined" ? "" : location.pathname) {
  const program = readScope();
  return program && program !== "all" && isScopedPage(path) ? program : "";
}
