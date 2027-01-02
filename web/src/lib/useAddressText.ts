import { useEffect, useRef, useState } from "react";
import { useDebounced } from "./useDebounced";

/**
 * Il testo di una ricerca che sta nell'indirizzo. In pagina si scrive subito, l'indirizzo segue dopo una
 * pausa; se l'indirizzo cambia da fuori (un link, «togli i filtri», indietro) il campo lo segue.
 */
export function useAddressText(value: string, commit: (text: string) => void, ms = 250) {
  const [text, setText] = useState(value);
  const last = useRef(value);
  const late = useDebounced(text, ms);
  useEffect(() => {
    if (value === last.current) return;
    last.current = value;
    setText(value);
  }, [value]);
  useEffect(() => {
    if (late === last.current) return;
    last.current = late;
    commit(late);
    // commit cambia a ogni disegno: conta solo il testo, non la funzione.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [late]);
  return [text, setText] as const;
}
