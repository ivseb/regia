// Ciò che le schede di «Persone» hanno in comune: il pannello di dettaglio accanto all'elenco e i dati da rileggere
// dopo una modifica.
import { useEffect, useRef } from "react";
import type { QueryClient } from "@tanstack/react-query";

export function invalidateAll(qc: QueryClient) {
  for (const k of [
    "areas",
    "org",
    "admin-members",
    "admin-member",
    "admin-member-access",
    "admin-roles",
    "admin-groups",
    "admin-stakeholder",
    "admin-security",
    "admin-idp",
  ]) {
    qc.invalidateQueries({ queryKey: [k] });
  }
}

/**
 * Porta in vista il pannello di dettaglio. Sul telefono scorre la pagina fino al pannello; sullo
 * schermo largo il pannello sta fermo accanto all'elenco (PANEL_WRAP, con lo scorrimento suo) e a
 * ogni scelta riparte dalla cima: a 1400 px si apriva a metà, all'altezza dell'ultima riga cliccata.
 */
export function useScrollOnMobile(dep: string | undefined) {
  const ref = useRef<HTMLDivElement>(null);
  useEffect(() => {
    if (!dep) return;
    if (window.innerWidth >= 768) {
      ref.current?.scrollTo({ top: 0 });
      return;
    }
    // Dopo il ripristino dello scroll del router, che riporta la pagina in cima.
    const t = setTimeout(() => ref.current?.scrollIntoView({ block: "start" }), 80);
    return () => clearTimeout(t);
  }, [dep]);
  return ref;
}

/** Il valore di «sel» per un elemento da creare. */
export const NEW = "nuovo";

/** Il contenitore del pannello di dettaglio: fermo in vista sullo schermo largo, con lo scorrimento suo. */
export const PANEL_WRAP =
  "flex min-w-0 scroll-mt-14 md:sticky md:top-0 md:max-h-screen md:self-start md:overflow-y-auto";
