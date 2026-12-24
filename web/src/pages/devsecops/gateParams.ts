// I parametri di una regola del gate letti con un valore di ripiego: il server li manda come oggetto libero.

export const asNum = (v: unknown, d: number) => (typeof v === "number" ? v : d);

export const asStr = (v: unknown, d = "") => (typeof v === "string" ? v : d);

export function asList<T>(v: unknown): T[] {
  return Array.isArray(v) ? (v as T[]) : [];
}
