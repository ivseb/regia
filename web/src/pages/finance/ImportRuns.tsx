import { useMutation, useQuery } from "@tanstack/react-query";
import { financeApi, type FinOverview, type ImportTarget } from "../../api";
import { useT } from "../../i18n/react";
import { Collapsible } from "../../components/Collapsible";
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
              {r.status === "done" && ov.can_write && (
                <button
                  className="text-[12px] text-muted underline hover:text-danger max-md:min-h-9"
                  disabled={rollback.isPending}
                  onClick={() => rollback.mutate(r.id)}
                >
                  {t("budget.fin.annulla")}
                </button>
              )}
            </Td>
          </tr>
        ))}
      </Table>
    </Collapsible>
  );
}
