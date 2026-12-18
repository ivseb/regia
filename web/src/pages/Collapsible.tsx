// Gruppo chiuso con titolo e conteggio (scheda corta): il resto della pagina sta sopra, questo si apre a richiesta.
// È un <details> non controllato: una volta aperto dall'utente resta aperto finché la pagina non cambia.
import type { ReactNode } from "react";

export function Collapsible({
  title,
  count,
  open = false,
  testId,
  children,
}: {
  title: string;
  count?: number | string;
  open?: boolean;
  testId?: string;
  children: ReactNode;
}) {
  return (
    <details open={open} className="group flex min-w-0 flex-col" data-testid={testId}>
      <summary className="flex min-h-[44px] cursor-pointer list-none items-baseline justify-between border-b border-hair pb-1.5 md:min-h-0 [&::-webkit-details-marker]:hidden">
        <h3 className="label m-0">
          <span aria-hidden="true" className="mr-1.5 inline-block w-2 text-muted group-open:rotate-90">
            ›
          </span>
          {title}
        </h3>
        {count !== undefined && count !== 0 && count !== "" && (
          <span className="font-mono text-[11.5px] text-muted tabular">{count}</span>
        )}
      </summary>
      <div className="flex min-w-0 flex-col gap-3 pt-3">{children}</div>
    </details>
  );
}
