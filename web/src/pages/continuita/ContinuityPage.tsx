// Architettura → Continuità (docs/sviluppo/continuita.md, «Interfaccia»): riepilogo e il «cosa
// manca» con le incoerenze raggruppate per gravità, ognuna con la frase, l'azione diretta e il
// lavoro da creare nel team. Filtri per capability, team e tipo nella query string.
import { useState } from "react";
import { useQuery } from "@tanstack/react-query";
import { useNavigate } from "@tanstack/react-router";
import { EntitySelect, Select } from "../../select";
import { Loading, SectionTitle } from "../../ui";
import { useT } from "../../i18n/react";
import { EaPage } from "../ea/tabs";
import { ISSUE_CODES, continuityApi, groupBySeverity, type Summary } from "../../continuityApi";
import { ContinuityError, ContinuityNav, IssueRow, NotReady, SeverityLabel } from "./ui";
import { ChiPuoFarlo } from "../ChiPuoFarlo";

export type ContinuitySearch = { capability?: string; team?: string; tipo?: string };

export function ContinuityPage({ search }: { search: ContinuitySearch }) {
  const t = useT();
  const nav = useNavigate();
  const ov = useQuery({
    queryKey: ["continuity", "overview", search.capability ?? "", search.team ?? "", search.tipo ?? ""],
    queryFn: () => continuityApi.overview({ capability: search.capability, team: search.team, code: search.tipo }),
  });
  const set = (patch: Partial<ContinuitySearch>) =>
    nav({
      to: "/architettura/continuita",
      search: (s: ContinuitySearch) => ({ ...s, ...patch }) as ContinuitySearch,
      replace: true,
    });
  const d = ov.data;
  const caps = useQuery({
    queryKey: ["continuity", "bia"],
    queryFn: continuityApi.biaList,
    enabled: !!d?.ready && d.summary.critical_functions > 0,
    staleTime: 60000,
  });
  const blocked = !!d?.summary?.critical_functions && caps.data?.items?.length === 0;
  const [high, setHigh] = useState(false);
  const issues = (d?.issues ?? []).filter((issue) => !high || issue.severity === "high");
  const filtered = high || !!(search.capability || search.team || search.tipo);
  return (
    <EaPage active="continuita" title={t("continuita.title")}>
      <ContinuityNav active="panoramica" />
      <p className="m-0 max-w-3xl text-muted">{t("continuita.intro")}</p>
      {/* Chi guarda senza poter compilare BIA e test: chi lo fa e a chi chiedere il ruolo. */}
      {d?.ready && !d.can.write && <ChiPuoFarlo perm="continuity.write" what={t("chifacosa.what.continuity")} />}
      {ov.isPending && <Loading />}
      <ContinuityError error={ov.error} />
      {d && !d.ready && <NotReady can={d.can} />}
      {d?.ready && (
        <>
          {blocked && (
            <p role="status" className="m-0 border-l-2 border-flag pl-3">
              {t("altro.regia.blocked")}
            </p>
          )}
          <SummaryBlock s={d.summary} blocked={blocked} />
          <section className="flex flex-col gap-3" aria-label={t("continuita.missing.title")}>
            <SectionTitle
              aside={
                <span className="text-[12px] text-muted tabular">
                  {t("continuita.missing.count", { count: issues.length })}
                </span>
              }
            >
              {t("continuita.missing.title")}
            </SectionTitle>
            <label className="inline-flex min-h-11 w-fit items-center gap-2 font-semibold">
              <input type="checkbox" checked={high} onChange={(e) => setHigh(e.target.checked)} />
              {t("ux.highOnly")}
            </label>
            <div className="flex flex-wrap items-end gap-3">
              <label className="flex w-full flex-col gap-1 sm:w-56">
                <span className="label">{t("continuita.filter.capability")}</span>
                <EntitySelect
                  kind="element"
                  types={["capability"]}
                  className="field"
                  noneLabel={t("continuita.filter.all")}
                  value={search.capability ?? ""}
                  onChange={(v: string) => set({ capability: v || undefined })}
                  aria-label={t("continuita.filter.capability")}
                />
              </label>
              <label className="flex w-full flex-col gap-1 sm:w-48">
                <span className="label">{t("continuita.filter.team")}</span>
                <EntitySelect
                  kind="team"
                  className="field"
                  noneLabel={t("continuita.filter.all")}
                  value={search.team ?? ""}
                  onChange={(v: string) => set({ team: v || undefined })}
                  aria-label={t("continuita.filter.team")}
                />
              </label>
              <label className="flex w-full flex-col gap-1 sm:w-64">
                <span className="label">{t("continuita.filter.code")}</span>
                <Select
                  className="field"
                  value={search.tipo ?? ""}
                  onChange={(e) => set({ tipo: e.target.value || undefined })}
                >
                  <option value="">{t("continuita.filter.all")}</option>
                  {ISSUE_CODES.map((c) => (
                    <option key={c} value={c}>
                      {t(`continuita.code.${c}`)}
                    </option>
                  ))}
                </Select>
              </label>
              {filtered && (
                <button
                  type="button"
                  className="btn"
                  onClick={() => {
                    setHigh(false);
                    void nav({ to: "/architettura/continuita", search: {}, replace: true });
                  }}
                >
                  {t("continuita.filter.clear")}
                </button>
              )}
            </div>
            {issues.length === 0 && (
              <p className="m-0 text-muted">
                {filtered ? t("continuita.missing.noneFiltered") : t("continuita.missing.none")}
              </p>
            )}
            {groupBySeverity(issues).map((g) => (
              <div key={g.severity} className="flex flex-col">
                <h4 className="label m-0 mt-2 flex items-baseline gap-2">
                  <SeverityLabel severity={g.severity} />
                  <span className="font-mono text-muted tabular">{g.items.length}</span>
                </h4>
                <ul className="m-0 flex list-none flex-col p-0">
                  {g.items.map((i) => (
                    <IssueRow key={i.ref} issue={i} />
                  ))}
                </ul>
              </div>
            ))}
          </section>
        </>
      )}
    </EaPage>
  );
}

function SummaryBlock({ s, blocked }: { s: Summary; blocked: boolean }) {
  const t = useT();
  const cells: { label: string; value: number | string; warn: boolean }[] = [
    { label: t("continuita.summary.issues"), value: s.issues, warn: s.high > 0 },
    { label: t("continuita.summary.high"), value: s.high, warn: s.high > 0 },
    { label: t("continuita.summary.criticalFunctions"), value: s.critical_functions, warn: false },
    { label: t("continuita.summary.biaApproved"), value: s.bia_approved, warn: false },
    {
      label: t("continuita.summary.biaMissing"),
      value: blocked ? "—" : s.bia_missing,
      warn: blocked || s.bia_missing > 0,
    },
    { label: t("continuita.summary.testsDue"), value: s.tests_due, warn: s.tests_due > 0 },
    { label: t("continuita.summary.plansMissing"), value: s.plans_missing, warn: s.plans_missing > 0 },
  ];
  return (
    <dl className="m-0 grid grid-cols-3 gap-2 sm:grid-cols-4 xl:grid-cols-7">
      {cells.map((c) => (
        <div key={c.label} className={`ux-metric flex flex-col justify-between gap-2 ${c.warn ? "ux-wait" : ""}`}>
          <dt className="label">{c.label}</dt>
          <dd className="m-0 text-[22px] leading-none font-bold tabular">{c.value}</dd>
        </div>
      ))}
    </dl>
  );
}
