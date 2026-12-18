// Mattoni di «Da fare» (DaFare.tsx e DaFareSezioni.tsx): sezione con titolo e numero, carta della
// voce, etichetta, ancore della barra dei salti e ricarica dopo un'azione.
import { Children, useEffect, useState, type ReactNode } from "react";
import { Link } from "@tanstack/react-router";
import { useQueryClient } from "@tanstack/react-query";
import { useT } from "../i18n/react";
import { useSpiega } from "../pulizia";

export const SECTION_ID = {
  decisions: "da-fare-decisioni",
  requests: "da-fare-richieste",
  reviews: "da-fare-valutazioni",
  verify: "da-fare-verifiche",
  impacts: "da-fare-impatti",
  projects: "da-fare-progetti",
  time: "da-fare-tempo",
  tests: "da-fare-test",
  security: "da-fare-sicurezza",
  deadlines: "da-fare-scadenze",
  audit: "da-fare-auditor",
  checks: "da-fare-controlli",
  setup: "da-fare-configurazione-da-sistemare",
  readings: "da-fare-letture",
  mentions: "da-fare-menzioni",
  config: "da-fare-configurazione",
  today: "da-fare-oggi",
  // Verifica per compiti (DaFareSezioni.tsx).
  risks: "da-fare-rischi",
  meetings: "da-fare-sedute",
  auditWatch: "da-fare-auditor-perimetro",
  waiting: "da-fare-in-attesa",
  stalled: "da-fare-progetti-fermi",
} as const;

/**
 * La conferma dopo un'azione di «Da fare»: il testo e, quando il lavoro continua altrove, il link a
 * dove si continua (verifica per compiti: «DEM-67: fatto.» senza link lasciava la persona senza strada).
 */
export type DoneMsg = string | { text: string; link?: { label: string; to: string; params?: Record<string, string> } };

export function DoneNote({ msg }: { msg: DoneMsg }) {
  if (!msg) return null;
  if (typeof msg === "string") return <span className="ml-3 font-semibold text-ok">{msg}</span>;
  return (
    <span className="ml-3 inline-flex flex-wrap items-baseline gap-x-2" data-testid="dafare-fatto">
      <span className="font-semibold text-ok">{msg.text}</span>
      {msg.link && (
        <Link
          to={msg.link.to as never}
          params={msg.link.params as never}
          className="font-semibold text-accent underline"
        >
          {msg.link.label}
        </Link>
      )}
    </span>
  );
}

/** Dopo un'azione si ricaricano la pagina, i numeri del menu e le code collegate. */
export function useRefreshTodo() {
  const qc = useQueryClient();
  return () => {
    for (const k of [
      ["todo"],
      ["inbox"],
      ["reviews"],
      ["requirements"],
      ["tempo"],
      ["notifications"],
      ["work"],
      ["element"],
      ["elements"],
      ["projects"],
      ["testing"],
    ])
      qc.invalidateQueries({ queryKey: k });
  };
}

/** Quante voci di una sezione stanno in vista; le altre dietro «Mostra tutte (N)». */
export const VOCI_IN_VISTA = 5;

/**
 * La sezione di «Da fare»: titolo e numero, al massimo `limit` voci in vista (le più urgenti stanno già
 * in testa, le ordina chi la usa) e «Mostra tutte (N)» che apre il resto sul posto. Con `closed` parte
 * chiusa, con il numero nel titolo; si apre dal titolo e anche dal salto della barra delle sezioni.
 */
export function Section({
  id,
  title,
  count,
  hint,
  children,
  limit = VOCI_IN_VISTA,
  closed = false,
  keep = false,
}: {
  id: string;
  title: string;
  count: number;
  hint?: string;
  children: ReactNode;
  limit?: number;
  closed?: boolean;
  /** Resta anche senza voci: c'è ancora un esito da leggere (L18). */ keep?: boolean;
}) {
  const t = useT();
  const [open, setOpen] = useState(!closed);
  const [all, setAll] = useState(false);
  const spiega = useSpiega(`da-fare.${id}`, hint, title);
  useEffect(() => {
    if (!closed) return;
    const sync = () => {
      if (window.location.hash === `#${id}`) setOpen(true);
    };
    sync();
    window.addEventListener("hashchange", sync);
    return () => window.removeEventListener("hashchange", sync);
  }, [closed, id]);
  if (count === 0 && !keep) return null;
  const items = Children.toArray(children);
  const shown = all || items.length <= limit ? items : items.slice(0, limit);
  const heading = (
    <>
      {title}
      <span className="font-mono text-[12px] font-normal text-muted tabular">{count}</span>
    </>
  );
  return (
    <section id={id} aria-labelledby={`${id}-t`} className="flex scroll-mt-16 flex-col gap-1.5">
      <div className="flex items-center gap-1 border-b border-hair">
        <h2 id={`${id}-t`} className={`label m-0 ${closed ? "min-w-0 flex-1" : "flex items-baseline gap-2 py-1"}`}>
          {closed ? (
            <button
              type="button"
              aria-expanded={open}
              aria-controls={`${id}-l`}
              className="touch-44 flex w-full items-center gap-2 py-1 text-left font-bold md:min-h-0 md:items-baseline"
              onClick={() => setOpen(!open)}
            >
              {heading}
              <span className="ml-auto text-[12.5px] font-normal text-accent underline">
                {open ? t("dafare.sec.hide") : t("dafare.sec.show")}
              </span>
            </button>
          ) : (
            heading
          )}
        </h2>
        {spiega.bottone}
      </div>
      {open && (
        <>
          {spiega.testo}
          <ul id={`${id}-l`} className="m-0 flex list-none flex-col p-0">
            {shown}
          </ul>
          {items.length > limit && (
            <button
              type="button"
              aria-expanded={all}
              className="touch-44 self-start text-[13px] text-accent underline md:min-h-0"
              onClick={() => setAll(!all)}
            >
              {all ? t("dafare.sec.fewer") : t("dafare.sec.all", { count: items.length })}
            </button>
          )}
        </>
      )}
    </section>
  );
}

export function Card({ children, label, className = "" }: { children: ReactNode; label?: string; className?: string }) {
  return (
    <li aria-label={label} className={`flex flex-col gap-1 border-b border-hair py-2 ${className}`}>
      {children}
    </li>
  );
}

/**
 * La voce compatta: a sinistra ciò che è (titolo, riga piccola con etichetta, attesa e fase), a destra
 * i pulsanti sulla stessa riga dai 768 px in su; sotto, a tutta larghezza, sul telefono (pulsanti alti
 * almeno 44 px). Niente è tolto: cambia solo dove sta.
 */
export function CardRow({ main, actions }: { main: ReactNode; actions?: ReactNode }) {
  return (
    <div className="flex flex-col gap-1.5 md:flex-row md:items-center md:justify-between md:gap-4">
      <div className="flex min-w-0 flex-1 flex-col gap-0.5">{main}</div>
      {actions && <div className="min-w-0 max-md:[&_.btn]:min-h-11 md:max-w-[55%] md:shrink-0">{actions}</div>}
    </div>
  );
}

export function Chip({ children, tone = "" }: { children: ReactNode; tone?: "" | "flag" | "danger" | "ok" }) {
  return <span className={`pillola ${tone ? `pillola-${tone}` : ""}`}>{children}</span>;
}
