import { useEffect, useState } from "react";

/**
 * Il valore dopo `ms` millisecondi di quiete: le ricerche e le anteprime non partono a ogni tasto.
 * Con `ms` a zero il valore passa subito, senza attese.
 */
export function useDebounced<T>(v: T, ms = 400): T {
  const [d, setD] = useState(v);
  useEffect(() => {
    if (ms === 0) return setD(v);
    const t = setTimeout(() => setD(v), ms);
    return () => clearTimeout(t);
  }, [v, ms]);
  return ms === 0 ? v : d;
}
