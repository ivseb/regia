// Un filtro scritto a mano nell'indirizzo (o rimasto in un preferito vecchio) può non valere più:
// un'unità che non c'è, un periodo sbagliato, una data storta. Il server lo rifiuta e la pagina
// resterebbe vuota con il solo errore: qui il filtro si toglie dall'indirizzo e la pagina riparte.
import { useEffect } from "react";
import { ApiError } from "../api";

const REFUSED = new Set([400, 404, 422]);

export function useDropBadSearch(error: unknown, active: boolean, clear: () => void) {
  const bad = active && error instanceof ApiError && REFUSED.has(error.status);
  useEffect(() => {
    if (bad) clear();
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [bad]);
}
