import { useEffect, useState } from "react";
import { useMutation, useQuery } from "@tanstack/react-query";
import { fmtDateTime } from "../../i18n/format";
import { useT } from "../../i18n/react";
import { securityWork, type WorkSummary } from "../../api/securityWorkApi";
import { ErrorNote, SectionTitle } from "../../components/ui";
import { ConfirmButton } from "../../components/adminUi";

export function SupplierWork({ member }: { member: string }) {
  const t = useT();
  const [tick, setTick] = useState(0);
  const work = useQuery({
    queryKey: ["supplier-security-work", member],
    queryFn: securityWork.portal,
    refetchInterval: 30_000,
    gcTime: 0,
    retry: false,
    refetchOnWindowFocus: "always",
  });
  // Il server decide l'accesso a ogni richiesta. Anche una scheda rimasta aperta
  // toglie i testi alla scadenza, usando l'orologio del server come riferimento.
  const now = Math.max(tick, Date.now()) - work.dataUpdatedAt + Date.parse(work.data?.now ?? "");
  const rows = work.data?.items.filter((x) => Date.parse(x.expires_at) > now) ?? [];
  const firstExpiry = rows[0]?.expires_at;
  useEffect(() => {
    if (!firstExpiry || !work.data) return;
    const wait = Date.parse(firstExpiry) - Date.parse(work.data.now) - (Date.now() - work.dataUpdatedAt);
    const timer = window.setTimeout(() => setTick(Date.now()), Math.min(2_000_000_000, Math.max(10, wait + 10)));
    return () => window.clearTimeout(timer);
  }, [firstExpiry, work.data, work.dataUpdatedAt, tick]);
  if (work.error) return <ErrorNote error={work.error} />;
  if (!rows.length) return null;
  return (
    <section
      className="flex flex-col gap-3 px-4 md:px-7"
      data-testid="supplier-security-work"
      aria-label={t("suppliers.work.mine")}
    >
      <SectionTitle>{t("suppliers.work.mine")}</SectionTitle>
      <p className="m-0 max-w-3xl text-sm text-muted">{t("suppliers.work.externalHint")}</p>
      {rows.map((row) => (
        <ExternalRecord key={row.id} row={row} refresh={() => work.refetch()} />
      ))}
    </section>
  );
}

function ExternalRecord({ row, refresh }: { row: WorkSummary; refresh: () => Promise<unknown> }) {
  const t = useT();
  const [report, setReport] = useState("");
  const action = useMutation({
    mutationFn: () => (row.taken_at ? securityWork.deliver(row.id, report) : securityWork.take(row.id)),
    onSettled: refresh,
  });
  return (
    <article className="flex min-w-0 max-w-3xl flex-col gap-2 border-l-2 border-hair pl-3 [overflow-wrap:anywhere]">
      <strong>{t("suppliers.work.until", { date: fmtDateTime(row.expires_at) })}</strong>
      <p className="m-0 whitespace-pre-wrap">{row.scope}</p>
      {row.materials && (
        <div>
          <span className="label">{t("suppliers.work.shared")}</span>
          <p className="my-1 whitespace-pre-wrap">{row.materials}</p>
        </div>
      )}
      {row.submitted_at ? (
        <details>
          <summary className="cursor-pointer">
            {t("suppliers.work.received", { date: fmtDateTime(row.submitted_at) })}
          </summary>
          <p className="whitespace-pre-wrap">{row.report}</p>
        </details>
      ) : row.taken_at ? (
        <>
          <label className="flex flex-col gap-1">
            <span className="label">{t("suppliers.work.report")}</span>
            <textarea
              className="field"
              maxLength={30000}
              rows={6}
              value={report}
              onChange={(e) => setReport(e.target.value)}
            />
          </label>
          <div>
            <ConfirmButton
              label={t("suppliers.work.deliver")}
              confirm={t("suppliers.work.confirmReturn")}
              onConfirm={() => {
                if (report.trim()) action.mutate();
              }}
              pending={action.isPending || !report.trim()}
              disabled={action.isPending || !report.trim()}
            />
          </div>
        </>
      ) : (
        <button
          type="button"
          className="btn btn-primary self-start"
          disabled={action.isPending}
          onClick={() => action.mutate()}
        >
          {t("suppliers.work.take")}
        </button>
      )}
      <ErrorNote error={action.error} />
    </article>
  );
}
