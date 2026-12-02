// Mattoni di «Da fare» (DaFare.tsx e DaFareSezioni.tsx): sezione con titolo e numero, carta della
// voce, etichetta, ancore della barra dei salti e ricarica dopo un'azione.
import type { ReactNode } from "react";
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
} as const;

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
    <li aria-label={label} className={`flex flex-col gap-2.5 border-b border-hair py-3.5 ${className}`}>
      {children}
    </li>
  );
}

export function Chip({ children, tone = "" }: { children: ReactNode; tone?: "" | "flag" | "danger" | "ok" }) {
  const cls = tone === "flag" ? "border-flag text-flag" : tone === "danger" ? "border-danger text-danger" : tone === "ok" ? "border-ok text-ok" : "border-hair text-muted";
  return <span className={`inline-flex items-center border px-1.5 py-px text-[12px] tabular ${cls}`}>{children}</span>;
}
