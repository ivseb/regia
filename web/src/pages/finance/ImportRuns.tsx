import { useMutation, useQuery } from "@tanstack/react-query";
import { financeApi, type FinOverview, type ImportRun, type ImportTarget } from "../../api";
import { useT } from "../../i18n/react";
import { Collapsible } from "../../components/Collapsible";
import { ConfirmStep } from "../../components/ConfirmStep";
import { money } from "../../components/finance-ui";
import { ErrorNote, date } from "../../components/ui";
import { Status, Table, Td, Th, useInvalidate } from "./finance-parts";

/** Le importazioni fatte, con «Annulla» per toglierne le voci. Senza importazioni non si mostra. */
export function ImportRuns({ ov, target }: { ov: FinOverview; target: ImportTarget }) {
  const t = useT();
  const invalidate = useInvalidate();
  const runs = useQuery({ queryKey: ["finance", "imports", target], queryFn: () => financeApi.imports(target) });
  const rollback = useMutation({ mutationFn: financeApi.rollbackImport, onSuccess: invalidate });
  // Una prova non confermata non ha cambiato niente: nell'elenco sarebbe solo rumore.
  const done = runs.data?.items.filter((r) => r.status !== "preview") ?? [];
  if (!runs.error && done.length === 0) return null;
  return (
    <Collapsible title={t("budget.fin.recentImports")} count={done.length} testId="importazioni-fatte">
      <ErrorNote error={runs.error ?? rollback.error} />
      <Table
        head={
          <>
            <Th>{t("budget.fin.data")}</Th>
            <Th>{t("budget.fin.file")}</Th>
            <Th>{t("budget.fin.stato")}</Th>
            <Th right>{t("budget.fin.imported")}</Th>
            <Th />
          </>
        }
      >
        {done.map((r) => (
          <tr key={r.id} className="border-b border-hair">
            <Td className="whitespace-nowrap">{date(r.created_at)}</Td>
            <Td>
              <span className="block max-w-72 [overflow-wrap:anywhere]">{r.file_name}</span>
            </Td>
            <Td>
              <Status s={r.status} />
            </Td>
            <Td right>{r.rows_ok}</Td>
            <Td right>
              {r.status === "done" &&
                ov.can_write &&
                (r.undo?.blocked ? (
                  <span className="text-[12px] text-muted">
                    {t("budget.fin.undoImportClosed", { periods: r.undo.closed_periods.join(", ") })}
                  </span>
                ) : (
                  <ConfirmStep
                    link
                    danger
                    className="text-left text-[12px]"
                    label={t("budget.fin.annulla")}
                    question={t("budget.fin.undoImportAsk", { file: r.file_name })}
                    confirmLabel={t("budget.fin.undoImportYes")}
                    cancelLabel={t("common.leaveAsIs")}
                    disabled={rollback.isPending}
                    effects={undoEffects(t, r, ov.settings.base_currency)}
                    testId={`annulla-importazione-${r.id}`}
                    onConfirm={() => rollback.mutate(r.id)}
                  />
                ))}
            </Td>
          </tr>
        ))}
      </Table>
    </Collapsible>
  );
}

/** Che cosa toglie annullare l'importazione: quante voci, quanto valgono, in quali giorni e quali periodi chiusi cambiano. */
function undoEffects(t: ReturnType<typeof useT>, r: ImportRun, cur: string): string[] {
  const u = r.undo;
  if (!u) return [];
  const p = {
    count: u.rows,
    amount: money(u.amount_cents, cur, true),
    from: date(u.first_day),
    to: date(u.last_day),
  };
  return [
    t(r.target === "work_logs" ? "budget.fin.undoImportHours" : "budget.fin.undoImportCosts", p),
    u.closed_periods.length > 0 ? t("budget.fin.closedChange", { periods: u.closed_periods.join(", ") }) : "",
  ];
}
