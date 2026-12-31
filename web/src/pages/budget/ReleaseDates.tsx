import { useMutation } from "@tanstack/react-query";
import { fundsApi, type ReleaseDate } from "../../api/fundsApi";
import { Select } from "../../components/select";
import { ErrorNote, SectionTitle } from "../../components/ui";
import { fmtDate } from "../../i18n/format";
import { useT } from "../../i18n/react";
import { useFundsChanged } from "./Funds";

const MONTHS = Array.from({ length: 12 }, (_, i) => i + 1);

const dayText = (d: ReleaseDate) =>
  fmtDate(new Date(2027, d.month - 1, d.day), { day: "numeric", month: "long", year: undefined });

/**
 * «Periodi di sblocco»: i giorni di ogni anno in cui i progetti ricevono una rata. Si salvano appena si cambiano, perché non
 * dipendono dagli importi dell'anno che si sta scrivendo.
 */
export function ReleaseDates({ dates, canManage }: { dates: ReleaseDate[]; canManage: boolean }) {
  const t = useT();
  const changed = useFundsChanged();
  const save = useMutation({ mutationFn: fundsApi.saveDates, onSuccess: changed });
  if (!dates.length && !canManage) return null;
  const used = new Set(dates.map((d) => d.month));
  const last = dates.at(-1)?.month ?? 0;
  const next = MONTHS.find((m) => m > last && !used.has(m)) ?? MONTHS.find((m) => !used.has(m));
  return (
    <section className="flex max-w-4xl flex-col gap-3" data-testid="periodi-sblocco">
      <SectionTitle>{t("budgetFunds.dates")}</SectionTitle>
      <p className="m-0 max-w-[75ch] text-muted">
        {t(dates.length ? "budgetFunds.dates.help" : "budgetFunds.dates.none")}
      </p>
      {dates.length > 0 && (
        <ol className="m-0 flex list-none flex-wrap gap-3 p-0">
          {dates.map((d, i) => (
            <li
              key={`${d.month}-${d.day}`}
              className="flex flex-wrap items-center gap-2 border border-hair px-3 py-1.5"
            >
              {canManage ? (
                <>
                  <span>{t("budgetFunds.dates.nth", { n: i + 1, day: d.day })}</span>
                  <Select
                    className="field w-auto"
                    aria-label={t("budgetFunds.dates.month", { n: i + 1 })}
                    value={String(d.month)}
                    disabled={save.isPending}
                    onChange={(e) =>
                      save.mutate(dates.map((x, j) => (j === i ? { ...x, month: Number(e.target.value) } : x)))
                    }
                  >
                    {MONTHS.filter((m) => m === d.month || !used.has(m)).map((m) => (
                      <option key={m} value={String(m)}>
                        {fmtDate(new Date(2027, m - 1, 1), { month: "long", day: undefined, year: undefined })}
                      </option>
                    ))}
                  </Select>
                  <button
                    type="button"
                    className="text-accent underline max-md:min-h-11"
                    aria-label={t("budgetFunds.dates.removeNth", { n: i + 1 })}
                    disabled={save.isPending}
                    onClick={() => save.mutate(dates.filter((_, j) => j !== i))}
                  >
                    {t("budgetFunds.dates.remove")}
                  </button>
                </>
              ) : (
                t("budgetFunds.dates.read", { n: i + 1, day: dayText(d) })
              )}
            </li>
          ))}
        </ol>
      )}
      {canManage && next && (
        <button
          type="button"
          className="btn self-start"
          disabled={save.isPending}
          onClick={() => save.mutate([...dates, { month: next, day: 1 }])}
        >
          {t("budgetFunds.dates.add")}
        </button>
      )}
      <ErrorNote error={save.error} />
    </section>
  );
}
