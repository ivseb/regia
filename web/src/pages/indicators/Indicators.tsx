// Pagina /indicators: le schede degli indicatori configurati, con valore, obiettivo, stato, andamento e formula.
import { useState } from "react";
import { Link } from "@tanstack/react-router";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import { indicatorsApi, type Indicator } from "../../api/indicatorsApi";
import { PageHeader } from "../../shell";
import { DashboardTabs } from "../../components/DashboardTabs";
import { ErrorNote, Loading, useSingleSubmission } from "../../components/ui";
import { WORK_AREAS } from "../../components/workAreas";
import { WithoutData } from "./WithoutData";
import { EmptyState } from "../../components/emptyState";
import { fmtDateTime } from "../../i18n/format";
import { useT } from "../../i18n/react";
import { Trend, IndicatorStatus, fmtValue, formulaInParole, objectiveInWords } from "./shared";

const hasValue = (i: Indicator) => !!i.current && i.current.status !== "nodata";
const GROUPS: typeof WORK_AREAS = [["", "indicators.forEveryone"], ...WORK_AREAS];

export function IndicatoriPage() {
  const t = useT();
  const qc = useQueryClient();
  const list = useQuery({ queryKey: ["indicators"], queryFn: indicatorsApi.list });
  const [msg, setMsg] = useState<string | null>(null);
  const starter = useSingleSubmission({
    mutationFn: indicatorsApi.starter,
    onSuccess: (r) => {
      setMsg(
        r.added.length > 0 ? t("indicators.packageAdded", { count: r.added.length }) : t("indicators.packageNothing"),
      );
      void qc.invalidateQueries({ queryKey: ["indicators"] });
    },
  });
  const items = list.data?.items ?? [];
  const canConfigure = !!list.data?.can_configure;
  const measured = items.filter(hasValue);
  const count = (s: string) => measured.filter((i) => i.current?.status === s).length;
  const groups = GROUPS.filter(([area]) => measured.some((i) => i.area === area));
  return (
    <>
      <PageHeader
        path={t("indicators.path")}
        title={t("indicators.title")}
        actions={
          canConfigure ? (
            <Link to="/settings/indicators" className="btn no-underline" data-testid="configura-indicatori">
              {t("indicators.configure")}
            </Link>
          ) : undefined
        }
      />
      <DashboardTabs />
      <div className="flex flex-col gap-5 px-4 pt-5 pb-12 md:px-7">
        <p className="m-0 max-w-3xl text-muted">{t("indicators.intro")}</p>
        {list.isLoading && <Loading />}
        <ErrorNote error={list.error ?? starter.error} />
        {msg && (
          <p role="status" className="m-0 text-[13px]">
            {msg}
          </p>
        )}
        {list.data && items.length === 0 && (
          <EmptyState
            title={t("indicators.vuoto.title")}
            text={t(canConfigure ? "indicators.vuoto.text" : "indicators.vuoto.reader")}
            action={
              canConfigure ? (
                <button
                  className="btn btn-primary"
                  data-testid="aggiungi-pacchetto"
                  disabled={starter.isPending}
                  onClick={() => starter.mutate()}
                >
                  {t("indicators.addPackage")}
                </button>
              ) : undefined
            }
          />
        )}
        {items.length > 0 && (
          <>
            {measured.length > 0 && (
              <ul
                className="m-0 flex list-none flex-wrap gap-x-6 gap-y-1 p-0 text-[13px]"
                aria-label={t("indicators.riepilogo")}
                data-testid="riepilogo-indicatori"
              >
                {(["alert", "warn", "ok"] as const).map((s) => (
                  <li key={s}>
                    <span className="font-semibold">{count(s)}</span> {t(`indicators.riepilogo.${s}`)}
                  </li>
                ))}
              </ul>
            )}
            <div className="flex flex-col gap-6" data-testid="elenco-indicatori">
              {groups.map(([area, label]) => (
                <section key={area} className="flex flex-col gap-3" aria-label={t(label)} data-area={area}>
                  {groups.length > 1 && <h2 className="label m-0 border-b-2 border-rule pb-1.5">{t(label)}</h2>}
                  <ul className="m-0 grid list-none grid-cols-1 gap-4 p-0 md:grid-cols-2 xl:grid-cols-3">
                    {measured
                      .filter((i) => i.area === area)
                      .map((i) => (
                        <Tab key={i.id} ind={i} canCompute={canConfigure} />
                      ))}
                  </ul>
                </section>
              ))}
              <WithoutData items={items.filter((i) => !hasValue(i))} canConfigure={canConfigure} />
            </div>
          </>
        )}
      </div>
    </>
  );
}

function Tab({ ind, canCompute }: { ind: Indicator; canCompute: boolean }) {
  const t = useT();
  const qc = useQueryClient();
  const [open, setOpen] = useState(false);
  const compute = useSingleSubmission({
    mutationFn: () => indicatorsApi.compute(ind.key),
    onSuccess: () => qc.invalidateQueries({ queryKey: ["indicators"] }),
  });
  const c = ind.current;
  const status = c?.status ?? "nodata";
  return (
    <li className="flex flex-col gap-3 border border-rule p-4" data-testid="scheda-indicatore" data-key={ind.key}>
      <div className="flex flex-wrap items-start justify-between gap-x-3 gap-y-1">
        <h3 className="m-0 min-w-0 text-[16px] font-bold leading-tight">{ind.name}</h3>
        <IndicatorStatus status={status} />
      </div>
      <div className="flex flex-wrap items-baseline gap-x-3 gap-y-1">
        <span className="text-[34px] font-bold leading-none tracking-[-0.02em]" data-testid="valore-indicatore">
          {fmtValue(c?.value, ind.unit, t)}
        </span>
        <span className="text-[12.5px] text-muted">{objectiveInWords(ind, t)}</span>
      </div>
      <Trend values={ind.history} unit={ind.unit} target={ind.target} />
      {ind.parts.length > 0 && (
        <div>
          <p className="label m-0 mb-1">{t("indicators.parts")}</p>
          <ul className="m-0 flex list-none flex-col gap-0.5 p-0 text-[13px]" data-testid="parti-indicatore">
            {ind.parts.map((p) => (
              <li key={p.breakdown_value ?? "_"} className="flex justify-between gap-3">
                <span className="min-w-0 break-words">
                  {!p.breakdown_value || p.breakdown_value === "_none"
                    ? t("indicators.partWithoutValue")
                    : p.breakdown_value}
                </span>
                <span className="shrink-0 font-semibold">{fmtValue(p.value, ind.unit, t)}</span>
              </li>
            ))}
          </ul>
        </div>
      )}
      <p className="m-0 text-[12.5px] text-muted" data-testid="formula-indicatore">
        {formulaInParole(ind, t)}
      </p>
      <div className="flex flex-wrap items-center gap-2">
        <button className="btn" aria-expanded={open} onClick={() => setOpen((o) => !o)}>
          {t("indicators.dettaglio")}
        </button>
        {canCompute && (
          <button className="btn" disabled={compute.isPending} onClick={() => compute.mutate()}>
            {t("indicators.recalculate")}
          </button>
        )}
      </div>
      <ErrorNote error={compute.error} />
      {open && (
        <div className="flex flex-col gap-1 border-t border-hair pt-2 text-[12.5px] text-muted">
          {ind.description && <p className="m-0">{ind.description}</p>}
          {ind.source && <p className="m-0">{t("indicators.fonte", { fonte: ind.source })}</p>}
          {c?.detail?.avg != null && (
            <p className="m-0">{t("indicators.averageDetail", { v: fmtValue(c.detail.avg, ind.unit, t) })}</p>
          )}
          {c?.detail?.count != null && <p className="m-0">{t("indicators.accountDetail", { n: c.detail.count })}</p>}
          {c && <p className="m-0">{t("indicators.calculatedOn", { data: fmtDateTime(c.computed_at) })}</p>}
        </div>
      )}
    </li>
  );
}
