// Riquadro «Resa delle proposte» nella pagina del consumo dell'AI: per funzione,
// quante proposte sono nate, quante accettate (anche dopo averle cambiate), scartate, in attesa
// o non riuscite, il tasso di accettazione e il costo per proposta accettata. Stessi permessi
// del consumo: il riquadro compare solo dove la pagina si vede già.
import { useState } from "react";
import { useQuery } from "@tanstack/react-query";
import { aiApi, usd, type YieldRow } from "../../api/aiApi";
import { ErrorNote, Loading, SectionTitle } from "../../components/ui";
import { Select } from "../../components/select";
import { useT } from "../../i18n/react";
import { lookup } from "../../i18n/core";
import { fmtNumber } from "../../i18n/format";

const featureName = (k: string) => lookup(`ai.feature.${k}`) ?? k;
const DAYS = [30, 90, 365] as const;

export function YieldPanel() {
  const t = useT();
  const [days, setDays] = useState<number>(30);
  const q = useQuery({ queryKey: ["ai-yield", days], queryFn: () => aiApi.yield(days) });
  const n = (v: number | null, show = true) => (show && v !== null ? fmtNumber(v) : "—");
  const pct = (v: number | null) => (v === null ? "—" : `${fmtNumber(Math.round(v * 100))}%`);
  const cols: { key: string; label: string; cell: (r: YieldRow) => string }[] = [
    { key: "created", label: t("ai.yield.col.created"), cell: (r) => n(r.created, r.proposes) },
    { key: "accepted", label: t("ai.yield.col.accepted"), cell: (r) => n(r.accepted, r.proposes) },
    { key: "edited", label: t("ai.yield.col.edited"), cell: (r) => n(r.edited, r.proposes) },
    { key: "discarded", label: t("ai.yield.col.discarded"), cell: (r) => n(r.discarded, r.proposes) },
    { key: "pending", label: t("ai.yield.col.pending"), cell: (r) => n(r.pending, r.proposes) },
    { key: "failed", label: t("ai.yield.col.failed"), cell: (r) => n(r.failed, r.proposes) },
    { key: "rate", label: t("ai.yield.col.rate"), cell: (r) => pct(r.acceptance_rate) },
    { key: "cost", label: t("ai.yield.col.cost"), cell: (r) => usd(r.cost_usd) },
    {
      key: "per",
      label: t("ai.yield.col.perAccepted"),
      cell: (r) => (r.cost_per_accepted === null ? "—" : usd(r.cost_per_accepted)),
    },
  ];
  const y = q.data;
  return (
    <section className="flex flex-col gap-2" aria-label={t("ai.yield.title")} data-testid="resa-proposte">
      <SectionTitle>{t("ai.yield.title")}</SectionTitle>
      <p className="m-0 text-muted">{t("ai.yield.intro")}</p>
      <div className="flex max-w-xs flex-col gap-1">
        <span className="label" id="resa-periodo">
          {t("ai.yield.period")}
        </span>
        <Select
          className="field"
          aria-labelledby="resa-periodo"
          value={String(days)}
          onChange={(e) => setDays(Number(e.target.value))}
        >
          {DAYS.map((d) => (
            <option key={d} value={String(d)}>
              {t("ai.yield.days", { n: fmtNumber(d) })}
            </option>
          ))}
        </Select>
      </div>
      {q.isPending && <Loading />}
      <ErrorNote error={q.error} />
      {y && (
        <div className="overflow-x-auto">
          <table className="w-full border-collapse text-[13px]">
            <thead>
              <tr className="border-b border-rule text-left">
                <th className="py-1.5 pr-3 font-semibold">{t("ai.usage.col.feature")}</th>
                {cols.map((c) => (
                  <th key={c.key} className="py-1.5 pr-3 text-right font-semibold whitespace-nowrap">
                    {c.label}
                  </th>
                ))}
              </tr>
            </thead>
            <tbody>
              {y.features.map((r) => (
                <tr
                  key={`${r.feature}:${r.origin ?? ""}`}
                  className="border-b border-hair"
                  data-feature={r.origin ? `${r.feature}:${r.origin}` : r.feature}
                >
                  <td className="py-1.5 pr-3 [overflow-wrap:anywhere]">
                    {featureName(r.feature)}
                    {r.origin === "mcp" && (
                      <span className="block text-[12px] text-muted">{t("ai.yield.originMcp")}</span>
                    )}
                    {!r.proposes && <span className="block text-[12px] text-muted">{t("ai.yield.noProposals")}</span>}
                  </td>
                  {cols.map((c) => (
                    <td key={c.key} className="py-1.5 pr-3 text-right tabular">
                      {c.cell(r)}
                    </td>
                  ))}
                </tr>
              ))}
              <tr className="font-semibold">
                <td className="py-1.5 pr-3">{t("ai.yield.total")}</td>
                {cols.map((c) => (
                  <td key={c.key} className="py-1.5 pr-3 text-right tabular">
                    {c.cell(y.total)}
                  </td>
                ))}
              </tr>
            </tbody>
          </table>
        </div>
      )}
      <p className="m-0 text-[12.5px] text-muted">{t("ai.yield.notes")}</p>
    </section>
  );
}
