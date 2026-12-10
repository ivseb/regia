// Mattoni di «Da fare» (DaFare.tsx e DaFareSezioni.tsx): sezione con titolo e numero, carta della
// voce, etichetta, ancore della barra dei salti e ricarica dopo un'azione.
import type { ReactNode } from "react";
import { Link } from "@tanstack/react-router";
import { useQueryClient } from "@tanstack/react-query";
import { ModuleChip, type UiModule } from "../moduleIcon";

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
        <Link to={msg.link.to as never} params={msg.link.params as never} className="font-semibold text-accent underline">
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
    for (const k of [["todo"], ["inbox"], ["reviews"], ["requirements"], ["tempo"], ["notifications"], ["work"], ["element"], ["elements"], ["projects"], ["testing"]])
      qc.invalidateQueries({ queryKey: k });
  };
}

export function Section({ id, title, count, hint, module, children }: { id: string; title: string; count: number; hint?: string; module?: UiModule; children: ReactNode }) {
  if (count === 0) return null;
  return (
    <section id={id} aria-labelledby={`${id}-t`} className="flex scroll-mt-16 flex-col gap-2">
      <h2 id={`${id}-t`} className="m-0 flex items-baseline gap-2 border-b-2 border-rule pb-1.5 text-[17px] font-bold">
        {module && <ModuleChip module={module} size="sm" className="self-center" />}
        {title}
        <span className="font-mono text-[12px] font-normal text-muted tabular">{count}</span>
      </h2>
      {hint && <p className="m-0 text-[12.5px] text-muted">{hint}</p>}
      <ul className="m-0 flex list-none flex-col p-0">{children}</ul>
    </section>
  );
}

export function Card({ children, label, className = "" }: { children: ReactNode; label?: string; className?: string }) {
  return (
    <li aria-label={label} className={`flex flex-col gap-1.5 border-b border-hair py-2.5 ${className}`}>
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
    <div className="flex flex-col gap-1.5 md:flex-row md:items-start md:justify-between md:gap-4">
      <div className="flex min-w-0 flex-1 flex-col gap-0.5">{main}</div>
      {actions && <div className="min-w-0 max-md:[&_.btn]:min-h-11 md:max-w-[55%] md:shrink-0">{actions}</div>}
    </div>
  );
}

export function Chip({ children, tone = "" }: { children: ReactNode; tone?: "" | "flag" | "danger" | "ok" }) {
  const cls = tone === "flag" ? "border-flag text-flag" : tone === "danger" ? "border-danger text-danger" : tone === "ok" ? "border-ok text-ok" : "border-hair text-muted";
  return <span className={`inline-flex items-center border px-1.5 py-px text-[12px] tabular ${cls}`}>{children}</span>;
}
