import { Fragment } from "react";
import { Link } from "@tanstack/react-router";
import { useQuery } from "@tanstack/react-query";
import { useT } from "../../i18n/react";
import { moneyExact, moneyShort } from "../../lib/money";
import { useStateName } from "../../lib/stateLabels";
import { ErrorNote, Loading, SectionTitle } from "../../components/ui";
import { campagnaApi, type CampagnaPagina, type InventoryEntry } from "../../api/campagnaApi";
import { deadlineStatus } from "./campaign-ui";

// Censimento: le richieste della campagna nell'ordine della graduatoria (obbligatorie prima), l'importo di ciascuna,
// il cumulato contro il plafond dell'esercizio e la linea tracciata tra l'ultima richiesta dentro e la prima oltre.
// Non è una tabella: ogni richiesta è una scheda che sul telefono va a capo e sullo schermo largo si dispone a colonne.

const COLONNE =
  "md:grid md:grid-cols-[2.5rem_minmax(0,2.2fr)_minmax(0,1.1fr)_8.5rem_8.5rem_6.5rem] md:items-center md:gap-3";

export function CampaignCensus({ c }: { c: CampagnaPagina }) {
  const t = useT();
  const q = useQuery({ queryKey: ["campagne", c.id, "censimento"], queryFn: () => campagnaApi.census(c.id) });
  if (q.isLoading) return <Loading />;
  if (q.error) return <ErrorNote error={q.error} />;
  const cen = q.data;
  if (!cen) return null;
  const inRanking = cen.items.filter((i) => i.ranked);
  const fuori = cen.items.filter((i) => !i.ranked);
  // La linea sta dopo l'ultima richiesta dentro, solo se c'è un plafond e qualcosa resta oltre.
  const lineAfter = cen.envelope_cents != null && cen.over_count > 0 ? cen.inside_count : -1;
  return (
    <>
      <section aria-label={t("campaign.census.riepilogo")} className="flex flex-col gap-3">
        {cen.items.length > 0 && (
          <dl className="m-0 grid grid-cols-2 gap-3 md:grid-cols-5" data-testid="riepilogo-censimento">
            <Cifra
              label={t("campaign.census.plafond")}
              value={cen.envelope_cents == null ? t("campaign.plafond.nessuno") : moneyShort(cen.envelope_cents)}
              title={cen.envelope_cents == null ? undefined : moneyExact(cen.envelope_cents)}
              testid="cifra-plafond"
            />
            <Cifra
              label={t("campaign.census.inside")}
              value={moneyShort(cen.inside_cents)}
              sub={t("campaign.richieste", { count: cen.inside_count })}
              title={moneyExact(cen.inside_cents)}
              testid="cifra-dentro"
            />
            <Cifra
              label={t("campaign.census.beyond")}
              value={moneyShort(cen.over_cents)}
              sub={t("campaign.richieste", { count: cen.over_count })}
              title={moneyExact(cen.over_cents)}
              tone={cen.over_count > 0 ? "flag" : undefined}
              testid="cifra-oltre"
            />
            <Cifra
              label={t("campaign.census.resta")}
              value={cen.remaining_cents == null ? "—" : moneyShort(cen.remaining_cents)}
              title={cen.remaining_cents == null ? undefined : moneyExact(cen.remaining_cents)}
              tone={cen.remaining_cents != null && cen.remaining_cents < 0 ? "danger" : undefined}
              testid="cifra-resta"
            />
            <Cifra
              label={t("campaign.census.noEstimate")}
              value={String(cen.without_estimate)}
              sub={t("campaign.census.noEstimateHelp")}
              tone={cen.without_estimate > 0 ? "flag" : undefined}
              testid="cifra-senza-stima"
            />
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
          {t("campaign.census.elenco")}
        </SectionTitle>
        {inRanking.length === 0 && (
          <p className="m-0 text-[13.5px] text-muted">
            {t(c.can_manage && c.status !== "closed" ? "campaign.census.vuoto" : "campaign.census.none")}
          </p>
        )}
        {inRanking.length > 0 && (
          <div className={`label hidden px-3 text-muted ${COLONNE}`} aria-hidden="true">
            <span>#</span>
            <span>{t("campaign.census.richiesta")}</span>
            <span>{t("campaign.census.gruppo")}</span>
            <span className="text-right">{t("campaign.census.importo")}</span>
            <span className="text-right">{t("campaign.census.cumulative")}</span>
            <span>{t("campaign.census.esito")}</span>
          </div>
        )}
        <ol className="m-0 flex list-none flex-col gap-2 p-0" data-testid="censimento">
          {inRanking.map((it, i) => (
            <Fragment key={it.id}>
              <Riga it={it} />
              {i + 1 === lineAfter && (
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
            </Fragment>
          ))}
        </ol>
      </section>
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
  title,
  testid,
}: {
  label: string;
  value: string;
  sub?: string;
  tone?: "flag" | "danger";
  title?: string;
  testid?: string;
}) {
  const color = tone === "danger" ? "text-danger" : tone === "flag" ? "text-flag" : "text-fg";
  return (
    <div className="flex min-w-0 flex-col gap-0.5 border border-hair p-3" data-testid={testid}>
      <dt className="label text-muted">{label}</dt>
      <dd className={`m-0 text-[22px] leading-tight font-bold tabular ${color}`} title={title}>
        {value}
      </dd>
      {sub && <dd className="m-0 text-[12px] text-muted">{sub}</dd>}
    </div>
  );
}

function Riga({ it }: { it: InventoryEntry }) {
  const t = useT();
  const stateName = useStateName();
  const gruppo = [it.group_label, it.subgroup_label].filter(Boolean).join(" / ");
  const origine =
    it.amount_source === "approved_budget"
      ? t("campaign.census.budgetSource")
      : it.amount_source === "estimate_high"
        ? t("campaign.census.estimateSource")
        : t("campaign.census.sourceNone");
  return (
    <li
      data-testid="riga-censimento"
      data-inside={it.inside ? "si" : "no"}
      className={`flex flex-col gap-1.5 border p-3 ${COLONNE} ${it.inside ? "border-hair" : "border-hair bg-hair/20"}`}
    >
      <span className="tabular text-[13px] font-semibold text-muted">
        <span className="md:hidden">{t("campaign.census.posizione", { n: it.position })}</span>
        <span className="hidden md:inline">{it.position}</span>
      </span>
      <span className="flex min-w-0 flex-col gap-0.5">
        <span className="break-words">
          <Link to="/e/$key" params={{ key: it.key }} className="font-mono text-[12px]">
            {it.key}
          </Link>{" "}
          <span className="font-medium">{it.title}</span>
          {it.mandatory && (
            <span className="ml-2 border border-flag px-1 text-[10.5px] font-semibold text-flag">
              {t("campaign.census.obbligatoria")}
            </span>
          )}
        </span>
        <span className="text-[12px] text-muted">{stateName(it.state)}</span>
      </span>
      <span className="min-w-0 text-[12.5px] break-words text-muted">{gruppo || t("campaign.cand.noGroup")}</span>
      <span className="flex flex-col md:items-end">
        <span className="tabular text-[13.5px] font-medium" title={moneyExact(it.amount_cents)}>
          {it.amount_source === "none" ? "—" : moneyShort(it.amount_cents)}
        </span>
        <span className={`text-[11.5px] ${it.amount_source === "none" ? "font-semibold text-flag" : "text-muted"}`}>
          {origine}
        </span>
      </span>
      <span className="tabular text-[12.5px] text-muted md:text-right" title={moneyExact(it.cumulative_cents)}>
        <span className="md:hidden">
          {t("campaign.census.cumulativeOf", { value: moneyShort(it.cumulative_cents) })}
        </span>
        <span className="hidden md:inline">{moneyShort(it.cumulative_cents)}</span>
      </span>
      <span>
        <span
          className={`inline-block border px-1.5 text-[11.5px] font-semibold ${it.inside ? "border-accent text-accent" : "border-danger text-danger"}`}
        >
          {it.inside ? t("campaign.census.insideTag") : t("campaign.census.beyondTag")}
        </span>
      </span>
    </li>
  );
}
