import { useFilteredPages } from "../../components/Pages";
// Elenco delle BIA (/architecture/continuity/bia): l'albero delle capability con lo stato della
// BIA, RTO e MTPD in vigore, applicazioni critiche e «Avvia la BIA» dove manca.
import { useEffect, useRef } from "react";
import { Link, useNavigate } from "@tanstack/react-router";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import { ErrorNote, Loading, SectionTitle, date, useSingleSubmission } from "../../components/ui";
import { useT } from "../../i18n/react";
import { useStateName } from "../../lib/stateLabels";
import { EaPage } from "../ea/tabs";
import { continuityApi, type BiaListItem, type Can } from "../../api/continuityApi";
import { ContinuityError, ContinuityNav, Minutes } from "./ui";

export function BiaListPage({ capability }: { capability?: string }) {
  const t = useT();
  const list = useQuery({ queryKey: ["continuity", "bia"], queryFn: continuityApi.biaList });
  const items = list.data?.items ?? [];
  const withBia = items.filter((i) => i.bia).length;
  // Applicazioni critiche senza capability: la BIA si fa sulle capability, quindi non si può avviare.
  const ov = useQuery({
    queryKey: ["continuity", "overview", "", "", ""],
    queryFn: () => continuityApi.overview({}),
    enabled: list.data != null && items.length === 0,
  });
  const slice = useFilteredPages(
    items,
    (i) => [i.capability.title, i.capability.code, i.capability.key],
    25,
    items.findIndex((i) => i.capability.id === capability || i.capability.key === capability),
    capability,
  );
  const criticalOnly = (ov.data?.summary.critical_functions ?? 0) > 0;
  return (
    <EaPage active="continuity" title={t("continuity.bia.title")}>
      <ContinuityNav active="bia" />
      <p className="m-0 max-w-3xl text-muted">{t("continuity.bia.intro")}</p>
      {list.isPending && <Loading />}
      <ContinuityError error={list.error} />
      {list.data && (
        <section className="@container/bia flex min-w-0 flex-col gap-2" aria-label={t("continuity.bia.title")}>
          <SectionTitle
            aside={
              <span className="text-[12px] text-muted tabular">
                {t("continuity.bia.count", { n: withBia, total: items.length })}
              </span>
            }
          >
            {t("continuity.bia.tree")}
          </SectionTitle>
          {slice.controls}
          {items.length === 0 && <p className="m-0 text-muted">{t("continuity.bia.empty")}</p>}
          {items.length === 0 && criticalOnly && (
            <p role="status" className="m-0 max-w-3xl border-l-2 border-warn pl-3">
              {t("work.minori.bia.noCapability")}{" "}
              <Link to="/architecture/capability">{t("work.minori.bia.creaCapability")}</Link>
            </p>
          )}
          <div
            className="hidden grid-cols-[minmax(0,1fr)_9rem_6rem_6rem_7rem_8rem] gap-x-3 border-b border-hair pb-1 text-[11.5px] text-muted @min-[56rem]/bia:grid"
            aria-hidden="true"
          >
            <span>{t("continuity.bia.colCapability")}</span>
            <span>{t("continuity.bia.colState")}</span>
            <span>{t("continuity.bia.colRto")}</span>
            <span>{t("continuity.bia.colMtpd")}</span>
            <span>{t("continuity.bia.colApps")}</span>
            <span />
          </div>
          <ul className="m-0 flex list-none flex-col p-0">
            {slice.items.map((i) => (
              <BiaRow
                key={i.capability.id}
                item={i}
                can={list.data.can}
                highlight={capability === i.capability.id || capability === i.capability.key}
              />
            ))}
          </ul>
        </section>
      )}
    </EaPage>
  );
}

function BiaRow({ item, can, highlight }: { item: BiaListItem; can: Can; highlight: boolean }) {
  const t = useT();
  const stateName = useStateName();
  const nav = useNavigate();
  const qc = useQueryClient();
  const ref = useRef<HTMLLIElement>(null);
  useEffect(() => {
    if (highlight) ref.current?.scrollIntoView({ block: "center" });
  }, [highlight]);
  const start = useSingleSubmission({
    mutationFn: () => continuityApi.startBia(item.capability.key || item.capability.id),
    onSuccess: (b) => {
      void qc.invalidateQueries({ queryKey: ["continuity"] });
      nav({ to: "/e/$key", params: { key: b.key } });
    },
  });
  const c = item.capability;
  const b = item.bia;
  return (
    <li
      ref={ref}
      className={`grid grid-cols-1 items-baseline gap-x-3 gap-y-1 border-b border-hair py-2 @min-[56rem]/bia:grid-cols-[minmax(0,1fr)_9rem_6rem_6rem_7rem_8rem] ${highlight ? "bg-sel" : ""}`}
    >
      <span className="min-w-0 break-words" style={{ paddingLeft: `${Math.min(c.depth, 6) * 16}px` }}>
        <Link
          to="/e/$key"
          params={{ key: c.key }}
          className={`text-fg no-underline hover:underline ${c.depth === 0 ? "font-semibold" : ""}`}
        >
          {c.title}
        </Link>
        {c.code && <span className="ml-1.5 font-mono text-[11.5px] text-muted">{c.code}</span>}
        {b?.critical && (
          <span className="ml-2 border border-flag px-1 text-[10.5px] font-semibold text-flag">
            {t("continuity.bia.critical")}
          </span>
        )}
      </span>
      <span
        className="text-[12.5px] [overflow-wrap:anywhere]"
        style={{ paddingInlineStart: `min(${Math.min(c.depth, 6) * 16}px, 12%)` }}
      >
        {b ? (
          <Link to="/e/$key" params={{ key: b.key }} className="no-underline hover:underline">
            <span className="font-mono text-[11.5px] text-muted">{b.key}</span> {stateName(b.state)}
          </Link>
        ) : (
          <span className="text-muted">{t("continuity.bia.none")}</span>
        )}
        {b?.review_due && (
          <span className="block text-[11.5px] text-muted">
            {t("continuity.bia.reviewDue", { date: date(b.review_due) })}
          </span>
        )}
      </span>
      <span className="text-[12.5px]">
        <span className="text-muted @min-[56rem]/bia:hidden">{t("continuity.bia.colRto")} </span>
        <Minutes m={b?.rto_minutes} />
      </span>
      <span className="text-[12.5px]">
        <span className="text-muted @min-[56rem]/bia:hidden">{t("continuity.bia.colMtpd")} </span>
        <Minutes m={b?.mtpd_minutes} />
      </span>
      <span className="text-[12.5px] tabular">
        {t("continuity.bia.apps", { critical: item.critical_applications, total: item.applications })}
      </span>
      <span className="flex flex-col gap-1">
        {!b && can.write && (
          <button
            type="button"
            className="btn self-start py-1 text-[12.5px]"
            disabled={start.isPending}
            onClick={() => start.mutate()}
          >
            {t("continuity.bia.start")}
          </button>
        )}
        <ErrorNote error={start.error} />
      </span>
    </li>
  );
}
