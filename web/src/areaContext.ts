// La scelta vive nella scheda. Il server ricontrolla l'incarico ad ogni lettura.
// La sessione simulata non deve usare la preferenza di chi l'ha aperta.
let activeMember = "";
const listeners = new Set<() => void>();
const local = new Map<string, string>();
const keyOf = (member: string) => "regia.work-area." + member;

export function bindAreaMember(member: string) {
  activeMember = member;
}

export function observeArea(fn: () => void) {
  listeners.add(fn);
  return () => {
    listeners.delete(fn);
  };
}

export function readArea(member = activeMember) {
  if (!member) return "";
  const key = keyOf(member);
  if (local.has(key)) return local.get(key)!;
  try {
    return sessionStorage.getItem(key) ?? "";
  } catch {
    return "";
  }
}

export function selectArea(member: string, id: string) {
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

export function areaHeader() {
  const area = readArea();
  return area && area !== "all" ? area : "";
}
