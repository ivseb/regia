// La tabella delle quattro schede: su schermo largo ha le colonne, sul telefono ogni riga si impila con il nome della colonna.
import type { ReactNode } from "react";

const label =
  "before:block before:text-[12px] before:font-normal before:text-muted before:content-[attr(data-label)] lg:before:hidden";

export function Table({ head, testId, children }: { head: [string, string][]; testId: string; children: ReactNode }) {
  return (
    <table className="block w-full border-collapse text-left lg:table lg:table-fixed" data-testid={testId}>
      <thead className="sr-only lg:not-sr-only lg:table-header-group">
        <tr className="border-b-2 border-rule text-[12.5px] text-muted">
          {head.map(([name, width], i) => (
            <th key={i} scope="col" className={`py-1.5 pr-5 font-semibold ${width}`}>
              {name}
            </th>
          ))}
        </tr>
      </thead>
      <tbody className="block lg:table-row-group">{children}</tbody>
    </table>
  );
}

export function Row({ on, testId, children }: { on?: boolean; testId?: string; children: ReactNode }) {
  return (
    <tr className={`block border-t border-hair py-2.5 lg:table-row lg:py-0 ${on ? "bg-sel" : ""}`} data-testid={testId}>
      {children}
    </tr>
  );
}

/** La prima cella dà il nome alla riga, le altre dicono a quale colonna appartengono. */
export function Head({ children }: { children: ReactNode }) {
  return <th className="block py-0.5 font-normal lg:table-cell lg:py-2.5 lg:pr-5 lg:align-top" scope="row">{children}</th>; // prettier-ignore
}

export function Cell({ name, className = "", children }: { name?: string; className?: string; children: ReactNode }) {
  return (
    <td
      className={`block min-w-0 py-0.5 break-words lg:table-cell lg:py-2.5 lg:pr-5 lg:align-top ${name ? label : ""} ${className}`}
      data-label={name}
    >
      {children}
    </td>
  );
}

export const note = "block text-[13px] text-muted";
export const linkButton =
  "touch-44 cursor-pointer border-0 bg-transparent p-0 text-left font-semibold text-accent underline";
