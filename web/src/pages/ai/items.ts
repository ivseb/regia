/** Quanti elementi si possono portare in una conversazione: lo stesso limite del server. */
export const MAX_ITEMS = 8;

// Le pagine che mostrano un solo elemento, con la sua chiave nell'indirizzo.
const PAGES = /^\/(?:e|requests|projects|documents|devsecops\/applications|crisis)\/([^/]+)/;
// Pagine sotto quegli indirizzi che non sono un elemento.
const NOT_ITEMS = new Set(["new", "drafts", "spaces", "print", "import"]);

/** La chiave dell'elemento mostrato da una pagina, vuota se la pagina non ne mostra uno. */
export function itemOfPath(path: string): string {
  const key = PAGES.exec(path)?.[1] ?? "";
  return NOT_ITEMS.has(key) ? "" : decodeURIComponent(key);
}

/** Aggiunge senza doppioni e senza superare il limite. */
export const addItems = (have: string[], more: string[]): string[] =>
  [...new Set([...have, ...more])].slice(0, MAX_ITEMS);
