import { call } from "../http";

// Versione e sorgenti della build in esecuzione, disponibili anche senza sessione.
export type Health = { status: string; version: string; commit?: string; source?: string };

export const healthQuery = { queryKey: ["health"], queryFn: () => call<Health>("GET", "/health"), staleTime: Infinity };
