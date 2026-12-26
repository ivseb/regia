// Dove una persona ha trascinato i riquadri della mappa. Resta nel suo browser: è una comodità, non un dato
// dell'organizzazione.
import { useCallback, useMemo, useState } from "react";
import type { Pos } from "./graphModel";
import type { PlacedBox } from "./landscapeModel";

type Places = Record<string, Pos>;

function read(key: string): Places {
  try {
    return JSON.parse(localStorage.getItem(key) ?? "{}") as Places;
  } catch {
    return {};
  }
}

export function useBoxPlaces(member: string, boxes: PlacedBox[]) {
  const key = `regia.map.${member}`;
  const [places, setPlaces] = useState<Places>(() => read(key));
  const write = useCallback(
    (next: Places) => {
      try {
        if (Object.keys(next).length) localStorage.setItem(key, JSON.stringify(next));
        else localStorage.removeItem(key);
      } catch {
        // Senza memoria del browser il trascinamento vale fino alla chiusura della pagina.
      }
    },
    [key],
  );
  const move = useCallback(
    (id: string, p: Pos, done: boolean) =>
      setPlaces((old) => {
        const next = { ...old, [id]: { x: Math.round(p.x), y: Math.round(p.y) } };
        if (done) write(next);
        return next;
      }),
    [write],
  );
  const reset = useCallback(() => {
    write({});
    setPlaces({});
  }, [write]);
  const placed = useMemo(() => boxes.map((b) => (places[b.id] ? { ...b, ...places[b.id] } : b)), [boxes, places]);
  return { boxes: placed, move, reset, moved: Object.keys(places).length > 0 };
}
