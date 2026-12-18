// Pagina /monitoraggio: solo ciò che è fuori tolleranza (indicatori in attenzione o allarme, progetti con un semaforo rosso).
import { Link } from "@tanstack/react-router";
import { useQuery } from "@tanstack/react-query";
import { indicatoriApi, type MonitoredProject } from "../../indicatoriApi";
import { PageHeader } from "../../shell";
import { DashboardTabs } from "../portafoglio-ui";
import { ErrorNote, Loading, SectionTitle } from "../../ui";
import { lookup } from "../../i18n/core";
import { useT } from "../../i18n/react";
import { RagMark } from "../StatusReports";
import { Andamento, StatoIndicatore, fmtValue, formulaInParole, obiettivoInParole } from "../indicatori/shared";

export function MonitoraggioPage() {
  const t = useT();
  const q = useQuery({ queryKey: ["monitoring"], queryFn: indicatoriApi.monitoring });
  const d = q.data;
  const nothing = !!d && d.indicators.length === 0 && d.projects.length === 0;
  return (
    <>
      <PageHeader path={t("monitoraggio.path")} title={t("monitoraggio.title")} />
      <DashboardTabs />
      <div className="flex flex-col gap-6 px-4 pt-5 pb-12 md:px-7">
        <p className="m-0 max-w-3xl text-muted">{t("monitoraggio.intro")}</p>
        {q.isLoading && <Loading />}
        <ErrorNote error={q.error} />
        {nothing && (
          <p className="m-0 font-semibold" data-testid="tutto-bene">
            {t("monitoraggio.tuttoBene")}
          </p>
        )}
        {d && (
          <>
            <section className="flex flex-col gap-3" aria-labelledby="mon-ind">
              <SectionTitle>
                <span id="mon-ind">{t("monitoraggio.indicatori")}</span>
              </SectionTitle>
              {d.indicators.length === 0 ? (
                <p className="m-0 text-muted">{t("monitoraggio.indicatori.vuoto")}</p>
              ) : (
                <ul
                  className="m-0 grid list-none grid-cols-1 gap-3 p-0 md:grid-cols-2 xl:grid-cols-3"
                  data-testid="monitoraggio-indicatori"
                >
                  {d.indicators.map((i) => (
                    <li
                      key={i.id}
                      className="flex flex-col gap-2 border border-rule p-3"
                      data-testid="monitoraggio-indicatore"
                    >
                      <div className="flex flex-wrap items-start justify-between gap-x-3 gap-y-1">
                        <span className="min-w-0 font-bold">{i.name}</span>
                        <StatoIndicatore status={i.current?.status ?? "nodata"} />
                      </div>
                      <div className="flex flex-wrap items-baseline gap-x-3">
                        <span className="text-[26px] font-bold leading-none">
                          {fmtValue(i.current?.value, i.unit, t)}
                        </span>
                        <span className="text-[12.5px] text-muted">{obiettivoInParole(i, t)}</span>
                      </div>
                      <Andamento values={i.history} unit={i.unit} target={i.target} />
                      <p className="m-0 text-[12px] text-muted">{formulaInParole(i, t)}</p>
                    </li>
                  ))}
                </ul>
              )}
            </section>
            <section className="flex flex-col gap-3" aria-labelledby="mon-prj">
              <SectionTitle>
                <span id="mon-prj">{t("monitoraggio.progetti")}</span>
              </SectionTitle>
              <p className="m-0 text-[12.5px] text-muted">
                {t("monitoraggio.progetti.di", { count: d.projects_total })}
              </p>
              {d.projects.length === 0 ? (
                <p className="m-0 text-muted">{t("monitoraggio.progetti.vuoto")}</p>
              ) : (
                <ul className="m-0 flex list-none flex-col gap-3 p-0" data-testid="monitoraggio-progetti">
                  {d.projects.map((p) => (
                    <Progetto key={p.id} p={p} />
                  ))}
                </ul>
              )}
            </section>
          </>
        )}
      </div>
    </>
  );
}

function Progetto({ p }: { p: MonitoredProject }) {
  const t = useT();
  const sig = (a: "schedule" | "budget" | "scope" | "quality") => p.signals[a] as string;
  return (
    <li className="flex flex-col gap-2 border border-rule p-3" data-testid="monitoraggio-progetto" data-key={p.key}>
      <div className="flex flex-wrap items-baseline gap-x-3 gap-y-1">
        <Link to="/progetti/$key/piano" params={{ key: p.key }} className="font-bold">
          {p.title}
        </Link>
        <span className="font-mono text-[11.5px] text-muted">{p.key}</span>
      </div>
      <ul className="m-0 flex list-none flex-wrap gap-x-5 gap-y-1 p-0 text-[13px]">
        {p.out.map((a) => {
          const s = sig(a);
          return (
            <li key={a} className="inline-flex items-center gap-1.5">
              <RagMark value={s === "red" ? "red" : s === "amber" ? "amber" : "green"} />
              <span className="font-semibold">{t(`monitoraggio.ambito.${a}`)}</span>
              <span className="text-muted">{lookup(`monitoraggio.segnale.${s}`) ?? s}</span>
            </li>
          );
        })}
      </ul>
      {p.out.includes("quality") && p.quality_reasons.length > 0 && (
        <p className="m-0 text-[12.5px] text-muted">
          {p.quality_reasons.map((r) => lookup(`monitoraggio.qualita.${r}`) ?? r).join(" · ")}
        </p>
      )}
    </li>
  );
}
