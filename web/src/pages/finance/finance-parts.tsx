import { useState, type ReactNode } from "react";
import { useQueryClient } from "@tanstack/react-query";
import { useT } from "../../i18n/react";
import { statusLabel } from "../../components/finance-ui";

// Pezzi comuni alle schede di Finanza: campi, tabelle, stati.

// Pezzi comuni
export function Field({ label, children, wide }: { label: string; children: ReactNode; wide?: boolean }) {
  return (
    <label className={`flex min-w-0 flex-col gap-1 ${wide ? "sm:col-span-2" : ""}`}>
      <span className="label text-muted">{label}</span>
      {children}
    </label>
  );
}

export function Th({ children, right, hide }: { children?: ReactNode; right?: boolean; hide?: string }) {
  return (
    <th
      scope="col"
      className={`border-b-2 border-rule px-2 py-1.5 first:pl-0 ${right ? "text-right" : "text-left"} ${hide ?? ""}`}
    >
      {children}
    </th>
  );
}

export function Td({
  children,
  right,
  mono,
  hide,
  className,
  colSpan,
}: {
  children?: ReactNode;
  right?: boolean;
  mono?: boolean;
  hide?: string;
  className?: string;
  colSpan?: number;
}) {
  return (
    <td
      colSpan={colSpan}
      className={`px-2 py-1.5 align-top first:pl-0 ${right ? "text-right" : ""} ${mono ? "font-mono" : ""} ${hide ?? ""} ${className ?? ""}`}
    >
      {children}
    </td>
  );
}

export function Table({
  head,
  children,
  empty,
  cards = false,
}: {
  cards?: boolean;
  head: ReactNode;
  children: ReactNode;
  empty?: string;
}) {
  return (
    <div className="overflow-x-auto">
      <table className={`w-full border-collapse text-[13px] tabular ${cards ? "ux-budgets" : ""}`}>
        <thead>
          <tr className="label">{head}</tr>
        </thead>
        <tbody>{children}</tbody>
      </table>
      {empty && <p className="m-0 py-2 text-muted">{empty}</p>}
    </div>
  );
}

/** Elimina una voce di costo dopo una conferma in pagina: «Elimina» chiede «Eliminare la voce?», con «Sì, elimina» e «Annulla». */
export function ConfirmCostDelete({
  label,
  pending,
  onConfirm,
}: {
  label: string;
  pending: boolean;
  onConfirm: () => void;
}) {
  const t = useT();
  const [ask, setAsk] = useState(false);
  if (!ask) {
    return (
      <button
        className="text-[12px] text-muted underline hover:text-danger"
        aria-label={label}
        onClick={() => setAsk(true)}
      >
        {t("budget.fin.elimina")}
      </button>
    );
  }
  return (
    <span
      className="inline-flex flex-wrap items-center justify-end gap-x-2 gap-y-1 text-[12px]"
      role="group"
      aria-label={t("budget.plafond.costDelete.ask")}
    >
      <span className="text-muted">{t("budget.plafond.costDelete.ask")}</span>
      <button
        className="font-semibold text-danger underline"
        disabled={pending}
        onClick={() => {
          onConfirm();
          setAsk(false);
        }}
      >
        {t("budget.plafond.costDelete.yes")}
      </button>
      <button className="text-muted underline" onClick={() => setAsk(false)}>
        {t("common.cancel")}
      </button>
    </span>
  );
}

/** L'ultimo esito di una bozza (respinto, rinviato, ritirato): last_outcome non è ancora nel tipo condiviso. */
export type WithOutcome = { last_outcome?: "rejected" | "deferred" | "withdrawn" | null };

/** Accanto a «bozza»: un budget respinto, rinviato o ritirato non sembra più una bozza nuova. */
export function OutcomeTag({ b }: { b: WithOutcome }) {
  const t = useT();
  if (!b.last_outcome) return null;
  return (
    <span
      className="ml-1.5 whitespace-nowrap text-[12px] text-muted"
      data-testid="last-outcome"
      data-outcome={b.last_outcome}
    >
      ({t(`budget.tetti.outcome.${b.last_outcome}`)})
    </span>
  );
}

export function Status({ s }: { s: string }) {
  const strong = s === "approved" || s === "done";
  const weak = s === "superseded" || s === "released" || s === "rolled_back" || s === "rejected";
  return (
    <span
      className={`whitespace-nowrap ${strong ? "font-semibold" : weak ? "text-muted" : s === "submitted" || s === "pending" || s === "preview" ? "text-accent" : ""}`}
    >
      {statusLabel(s)}
    </span>
  );
}

export function useInvalidate() {
  const qc = useQueryClient();
  return () => qc.invalidateQueries({ queryKey: ["finance"] });
}

export const today = () => new Date().toISOString().slice(0, 10);
