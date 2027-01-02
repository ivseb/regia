// Configurazione → Organizzazione: un solo organigramma. Un clic su un'unità apre la sua scheda, dove si legge e si
// cambia tutto ciò che la riguarda.
import { useMemo, useState } from "react";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import { Link, useNavigate } from "@tanstack/react-router";
import { ApiError, orgApi } from "../../api";
import { reviewsApi } from "../../api/reviewsApi";
import { Altro } from "../../components/tidy";
import { ErrorNote, Loading } from "../../components/ui";
import { useT } from "../../i18n/react";
import { PageHeader, useMe } from "../../shell";
import { AdvicePanel } from "./AdvicePanel";
import { OrgChart } from "./OrgChart";
import { OrgImport } from "./OrgImport";
import { OrgSearch } from "./OrgSearch";
import { OrgTodo } from "./OrgTodo";
import { OrganizationNav } from "./OrganizationNav";
import { ancestorIds, highlighted, layoutOf } from "./orgTree";
import { SideSheet } from "./SideSheet";
import { managesAll } from "../configuration/ownersModel";
import { UnitForm } from "./UnitForms";
import { UnitPanel, type UnitAction } from "./UnitPanel";

export type OrgSearchParams = { unit?: string; show?: "advice" | "import" | "add" };

export function OrganizationPage({ unit: selected, show }: OrgSearchParams) {
  const t = useT();
  const qc = useQueryClient();
  const navigate = useNavigate();
  const me = useMe().data;
  const perms = me?.active_tenant?.permissions ?? [];
  const admin = perms.includes("*") || perms.includes("tenant.admin");
  const canEdit = managesAll(me, "organization");
  const [archived, setArchived] = useState(false);
  const [found, setFound] = useState<Set<string>>(new Set());
  const [onlyMissing, setOnlyMissing] = useState(false);
  const [action, setAction] = useState<UnitAction>();
  const units = useQuery({ queryKey: ["org", "units", archived], queryFn: () => orgApi.units({ archived }) });
  const advice = useQuery({ queryKey: ["review-config", "areas"], queryFn: reviewsApi.areas, retry: false });
  const areas = advice.data?.items ?? [];
  const items = useMemo(() => units.data?.items ?? [], [units.data]);
  const layout = useMemo(() => layoutOf(items), [items]);
  const marked = highlighted(items, onlyMissing, found);
  const unit = items.find((u) => u.id === selected);

  const go = (search: OrgSearchParams) => navigate({ to: "/settings/organization", search, replace: true });
  const open = (id: string, next?: UnitAction) => {
    setAction(next);
    go({ unit: id });
  };
  const close = () => {
    setAction(undefined);
    go({});
  };
  const refresh = () =>
    qc.invalidateQueries({ predicate: (q) => ["org", "areas", "review-config"].includes(String(q.queryKey[0])) });

  const forbidden = units.error instanceof ApiError && units.error.status === 403;
  return (
    <>
      <PageHeader
        path={t("budget.org.path")}
        title={t("organization.chart.title")}
        aiuto={t("organization.chart.intro")}
        actions={
          canEdit && (
            <>
              <button className="btn btn-primary min-h-11" onClick={() => go({ show: "add" })}>
                {t("organization.chart.add")}
              </button>
              <button className="btn min-h-11" onClick={() => go({ show: "import" })}>
                {t("organization.chart.import")}
              </button>
              <Altro>
                {admin && <Link to="/settings/organization/reorgs">{t("organization.chart.reorgs")}</Link>}
                <button type="button" aria-pressed={archived} onClick={() => setArchived(!archived)}>
                  {t(archived ? "organization.chart.hideArchived" : "budget.org.showArchived")}
                </button>
              </Altro>
            </>
          )
        }
      />
      <div className="flex min-w-0 flex-col gap-5 px-4 pb-10 md:px-7">
        <OrganizationNav current="chart" />
        {forbidden ? <p className="text-muted">{t("budget.org.forbidden")}</p> : <ErrorNote error={units.error} />}
        {units.isPending && <Loading />}
        {items.length > 0 && (
          <div className="flex flex-wrap items-start justify-between gap-3">
            <OrgSearch items={items} onSearch={() => setOnlyMissing(false)} onFound={setFound} onOpen={open} />
            <OrgTodo
              items={items}
              areas={areas}
              onlyMissing={onlyMissing}
              onMissing={() => setOnlyMissing(!onlyMissing)}
              onAdvice={admin ? () => go({ show: "advice" }) : undefined}
            />
          </div>
        )}
        {units.data && items.length === 0 && (
          <p className="m-0 max-w-[70ch] text-muted">{t(canEdit ? "organization.chart.empty" : "budget.org.empty")}</p>
        )}
        <OrgChart
          layout={layout}
          total={items.length}
          areas={areas}
          selected={selected}
          marked={marked}
          forcedOpen={ancestorIds(items, selected ? [...marked, selected] : marked)}
          onOpen={open}
          onDrop={canEdit ? (id, parent) => open(id, { kind: "move", parent }) : undefined}
        />
      </div>
      {unit && (
        <UnitPanel
          key={unit.id}
          unit={unit}
          items={items}
          areas={areas}
          admin={admin}
          canEdit={canEdit}
          action={action}
          onAction={setAction}
          onOpen={open}
          onChanged={refresh}
          onClose={close}
        />
      )}
      {show === "advice" && <AdvicePanel areas={areas} items={items} onChanged={refresh} onClose={close} />}
      {show === "import" && canEdit && (
        <SideSheet wide title={t("budget.org.import.title")} onClose={close}>
          <OrgImport />
        </SideSheet>
      )}
      {show === "add" && canEdit && (
        <SideSheet title={t("organization.chart.add")} onClose={close}>
          <UnitForm
            admin={admin}
            items={items}
            parent={layout.companies[0]?.unit ?? null}
            onDone={(saved) => {
              refresh();
              open(saved.id);
            }}
            onCancel={close}
          />
        </SideSheet>
      )}
    </>
  );
}
