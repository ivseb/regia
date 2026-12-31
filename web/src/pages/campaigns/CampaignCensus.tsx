import { Fragment } from "react";
import { Link } from "@tanstack/react-router";
import { useQuery } from "@tanstack/react-query";
import { useT } from "../../i18n/react";
import { moneyExact } from "../../lib/money";
import { ErrorNote, Loading, SectionTitle } from "../../components/ui";
import { campagnaApi, type CampagnaPagina } from "../../api/campagnaApi";
import { deadlineStatus } from "./campaign-ui";
import { CENSUS_GRID, RaceRow } from "./RaceRow";

// Censimento: chi riceve i soldi. Le richieste in gara nell'ordine della graduatoria (obbligatorie prima), quanto chiede e
// quanto si propone di dare a ciascuna, e la linea dove i soldi del fondo (o dell'anno) finiscono.

export function CampaignCensus({ c }: { c: CampagnaPagina }) {
  const t = useT();
  const q = useQuery({ queryKey: ["campagne", c.id, "censimento"], queryFn: () => campagnaApi.census(c.id) });
  if (q.isLoading) return <Loading />;
  if (q.error) return <ErrorNote error={q.error} />;
  const cen = q.data;
  if (!cen) return null;
  const inRanking = cen.items.filter((i) => i.ranked);
  const byUnit = cen.items.filter((i) => !i.ranked && i.paid_by);
  const fuori = cen.items.filter((i) => !i.ranked && !i.paid_by);
  // La linea sta prima della prima richiesta che non ci sta; quelle a cui non si dà niente non la spostano.
  const firstOver = cen.envelope_cents == null ? undefined : inRanking.find((i) => !i.inside && !i.not_now)?.id;
  const editable = c.can_manage && c.status !== "closed";
  return (
    <>
      <section aria-label={t("campaign.census.riepilogo")} className="flex flex-col gap-3">
        {cen.items.length > 0 && (
          <dl className="m-0 flex flex-wrap gap-x-10 gap-y-3" data-testid="riepilogo-censimento">
            <Cifra
              label={c.fund ? t("campaign.census.inRace", { fund: c.fund }) : t("campaign.census.plafond")}
              value={cen.envelope_cents == null ? t("campaign.plafond.nessuno") : moneyExact(cen.envelope_cents)}
              testid="cifra-plafond"
            />
            <Cifra label={t("campaign.census.asked")} value={moneyExact(cen.asked_cents)} testid="cifra-chiesto" />
            <Cifra
              label={t("campaign.census.insideCount", { count: cen.inside_count })}
              value={moneyExact(cen.inside_cents)}
              testid="cifra-dentro"
            />
            <Cifra
              label={t("campaign.census.resta")}
              value={cen.remaining_cents == null ? "—" : moneyExact(cen.remaining_cents)}
              tone={cen.remaining_cents != null && cen.remaining_cents < 0 ? "danger" : undefined}
              testid="cifra-resta"
            />
            {cen.without_estimate > 0 && (
              <Cifra
                label={t("campaign.census.noEstimate")}
                value={String(cen.without_estimate)}
                sub={t("campaign.census.noEstimateHelp")}
                tone="flag"
                testid="cifra-senza-stima"
              />
            )}
          </dl>
        )}
        {cen.overdue.length > 0 && (
          <div role="alert" className="flex flex-col gap-1 border-2 border-danger p-3" data-testid="scadenze-superate">
            <h3 className="m-0 text-[14px] font-semibold text-danger">
              {t("campaign.census.exceeded_many", { count: cen.overdue.length })}
            </h3>
            <ul className="m-0 flex list-none flex-col gap-0.5 p-0 text-[13px]">
              {cen.overdue.map((s) => (
                <li key={s.id}>
                  <span className="font-medium">
                    {s.group_value
                      ? [s.group_label, s.subgroup_label].filter(Boolean).join(" / ")
                      : t("campaign.scad.tutti")}
                  </span>{" "}
                  · {s.phase_label} · {deadlineStatus(t, s)}
                </li>
              ))}
            </ul>
          </div>
        )}
      </section>
      <section aria-label={t("campaign.census.elenco")} className="flex flex-col gap-2">
        <SectionTitle aside={<span className="text-[12.5px] text-muted">{t("campaign.census.ordine")}</span>}>
          {c.fund ? t("campaign.census.whoGets", { fund: c.fund }) : t("campaign.census.elenco")}
        </SectionTitle>
        {inRanking.length === 0 && (
          <p className="m-0 text-[13.5px] text-muted">
            {t(c.can_manage && c.status !== "closed" ? "campaign.census.vuoto" : "campaign.census.none")}
          </p>
        )}
        {inRanking.length > 0 && (
          <div className={`label hidden text-muted ${CENSUS_GRID}`} aria-hidden="true">
            <span />
            <span>{t("campaign.census.richiesta")}</span>
            <span className="text-right">{t("campaign.census.askedIn", { year: c.fiscal_year })}</span>
            <span className="text-right">{t("campaign.census.proposal")}</span>
            <span>{t("campaign.census.esito")}</span>
          </div>
        )}
        <ol className="m-0 list-none p-0" data-testid="censimento">
          {inRanking.map((it) => (
            <Fragment key={it.id}>
              {it.id === firstOver && (
                <li
                  role="separator"
                  aria-label={t("campaign.census.linea", { plafond: moneyExact(cen.envelope_cents) })}
                  data-testid="linea-plafond"
                  className="flex items-center gap-3 py-1"
                >
                  <span className="h-0.5 flex-1 bg-danger" aria-hidden="true" />
                  <span className="text-[12.5px] font-semibold text-danger">
                    {t("campaign.census.linea", { plafond: moneyExact(cen.envelope_cents) })}
                  </span>
                  <span className="h-0.5 flex-1 bg-danger" aria-hidden="true" />
                </li>
              )}
              <RaceRow it={it} campaign={c.id} editable={editable} />
            </Fragment>
          ))}
        </ol>
        {editable && inRanking.length > 0 && (
          <p className="m-0 text-[13px] text-muted">{t("campaign.census.becomes")}</p>
        )}
      </section>
      {byUnit.length > 0 && (
        <section aria-label={t("campaign.census.byUnit")} className="flex flex-col gap-1" data-testid="paga-il-reparto">
          <SectionTitle>{t("campaign.census.byUnit")}</SectionTitle>
          <ul className="m-0 list-none p-0">
            {byUnit.map((it) => (
              <li key={it.id} className="flex flex-wrap items-baseline gap-x-4 border-b border-hair py-2">
                <span className="min-w-0 flex-1 basis-60 break-words">
                  <Link to="/e/$key" params={{ key: it.key }} className="text-accent">
                    {it.title}
                  </Link>{" "}
                  <span className="text-[13px] text-muted">· {it.paid_by}</span>
                </span>
                <span className="tabular">{moneyExact(it.asked_cents)}</span>
              </li>
            ))}
          </ul>
        </section>
      )}
      {fuori.length > 0 && (
        <section
          aria-label={t("campaign.census.outside", { count: fuori.length })}
          className="flex flex-col gap-2"
          data-testid="fuori-graduatoria"
        >
          <SectionTitle>{t("campaign.census.outside", { count: fuori.length })}</SectionTitle>
          <p className="m-0 max-w-3xl text-[13px] text-muted">{t("campaign.census.outsideHelp")}</p>
          <ul className="m-0 flex list-none flex-col gap-1.5 p-0">
            {fuori.map((it) => (
              <li key={it.id} className="flex flex-wrap gap-x-3 border border-hair p-2 text-[13px]">
                <Link to="/e/$key" params={{ key: it.key }} className="font-mono text-[12px]">
                  {it.key}
                </Link>
                <span className="min-w-0 flex-1 break-words">{it.title}</span>
                <span className="text-muted">{it.state}</span>
              </li>
            ))}
          </ul>
        </section>
      )}
    </>
  );
}

function Cifra({
  label,
  value,
  sub,
  tone,
  testid,
}: {
  label: string;
  value: string;
  sub?: string;
  tone?: "flag" | "danger";
  testid?: string;
}) {
  const color = tone === "danger" ? "text-danger" : tone === "flag" ? "text-flag" : "text-fg";
  return (
    <div className="flex min-w-0 flex-col gap-0.5" data-testid={testid}>
      <dt className="text-[13px] text-muted">{label}</dt>
      <dd className={`m-0 text-[22px] leading-tight font-bold tabular ${color}`}>{value}</dd>
      {sub && <dd className="m-0 text-[12px] text-muted">{sub}</dd>}
    </div>
  );
}
