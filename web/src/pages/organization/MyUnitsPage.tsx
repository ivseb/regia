// «Il mio reparto» (/my-units): la scheda dell'unità che la persona guida, o l'elenco se ne guida più d'una, senza il
// resto dell'organizzazione. L'organigramma intero resta a un collegamento di distanza.
import { useMemo } from "react";
import { useQuery } from "@tanstack/react-query";
import { Link, useNavigate } from "@tanstack/react-router";
import { orgApi, type OrgUnitNode } from "../../api";
import { reviewsApi, type AdviceArea } from "../../api/reviewsApi";
import { ErrorNote, Loading } from "../../components/ui";
import { useT } from "../../i18n/react";
import { PageHeader, useMe } from "../../shell";
import { ledUnits, ledUnitsLabel } from "./ledUnits";
import { OrgChart } from "./OrgChart";
import { branchesOf, subtreeIds } from "./orgTree";
import { UnitDetails, UnitKind, UnitParents } from "./UnitDetails";

const NONE = new Set<string>();

export function MyUnitsPage({ unit: selected }: { unit?: string }) {
  const t = useT();
  const navigate = useNavigate();
  const tenant = useMe().data?.active_tenant;
  const admin = !!tenant?.permissions.some((p) => p === "*" || p === "tenant.admin");
  const units = useQuery({ queryKey: ["org", "units", false], queryFn: () => orgApi.units() });
  const advice = useQuery({ queryKey: ["review-config", "areas"], queryFn: reviewsApi.areas, retry: false });
  const areas = advice.data?.items ?? [];
  const { led, within } = useMemo(() => ledUnits(units.data?.items ?? [], tenant?.member_id), [units.data, tenant]);
  const unit = within.find((u) => u.id === selected) ?? (led.length === 1 ? led[0] : undefined);
  const title = t(...ledUnitsLabel(units.data ? led.map((u) => u.kind) : (tenant?.led_unit_kinds ?? [])));
  const open = (id?: string) => navigate({ to: "/my-units", search: { unit: id } });
  return (
    <>
      <PageHeader
        path={t("todo.path")}
        title={title}
        actions={
          <Link to="/settings/organization" className="touch-44 text-[13px] text-accent underline">
            {t("organization.mine.wholeChart")}
          </Link>
        }
      />
      <div className="flex min-w-0 flex-col gap-6 px-4 pb-10 md:px-7">
        <ErrorNote error={units.error} />
        {units.isPending && <Loading />}
        {units.data && led.length === 0 && <p className="m-0 text-muted">{t("organization.mine.none")}</p>}
        {unit ? (
          <>
            <article aria-label={unit.name} className="grid max-w-3xl min-w-0 gap-6">
              <header className="grid gap-1">
                <UnitParents
                  unit={unit}
                  items={within}
                  start={led.length > 1 ? { name: title, onOpen: () => open() } : undefined}
                  onOpen={open}
                />
                <h2 className="m-0 text-lg font-bold break-words">{unit.name}</h2>
                <UnitKind unit={unit} />
              </header>
              <UnitDetails
                key={unit.id}
                unit={unit}
                items={within}
                areas={areas}
                admin={admin}
                canEdit={false}
                own={unit.manager_id === tenant?.member_id}
              />
            </article>
            <Below unit={unit} within={within} areas={areas} onOpen={open} />
          </>
        ) : (
          <Units label={title} items={within} areas={areas} onOpen={open} />
        )}
      </div>
    </>
  );
}

type ListProps = { areas: AdviceArea[]; onOpen: (id: string) => void };

function Below({ unit, within, ...rest }: ListProps & { unit: OrgUnitNode; within: OrgUnitNode[] }) {
  const t = useT();
  const below = subtreeIds(within, unit.id);
  const items = within.filter((u) => below.has(u.id) && u.id !== unit.id);
  if (items.length === 0) return null;
  const label = t("organization.mine.below", { name: unit.name });
  return (
    <div className="grid min-w-0 gap-3 border-t border-hair pt-4">
      <h3 className="m-0 text-base font-semibold">{label}</h3>
      <Units label={label} items={items} {...rest} />
    </div>
  );
}

function Units({ label, items, areas, onOpen }: ListProps & { label: string; items: OrgUnitNode[] }) {
  return (
    <OrgChart
      label={label}
      layout={{ companies: [], loose: branchesOf(items), suppliers: 0 }}
      total={items.length}
      areas={areas}
      marked={NONE}
      forcedOpen={NONE}
      onOpen={onOpen}
    />
  );
}
