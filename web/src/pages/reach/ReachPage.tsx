// «Che cosa si raggiunge da Internet» (/devsecops/reach): la mappa del rischio e, accanto, ciò che serve a tenerla
// vera: che cosa manca, dove girano le applicazioni, che cosa le protegge.
import { keepPreviousData, useQuery } from "@tanstack/react-query";
import { Link } from "@tanstack/react-router";
import { PageHeader } from "../../shell";
import { Select } from "../../components/select";
import { TabRail } from "../../components/TabRail";
import { subTabClass } from "../../components/portfolio-ui";
import { ErrorNote, Loading } from "../../components/ui";
import { crumbs } from "../../lib/crumbs";
import { reachFiltered, toReachFilter, VIEWS, type ReachSearch, type ReachView } from "../../lib/reach";
import { reachApi, type ReachMap as Map } from "../../api/reachApi";
import { useT } from "../../i18n/react";
import { usePlatforms } from "./data";
import { EmptyFleet, useNoApplications } from "../fleet/EmptyFleet";
import { Missing } from "./Missing";
import { Platforms } from "./Platforms";
import { Protections } from "./Protections";
import { ReachMap } from "./ReachMap";
import { Labelled } from "./parts";

type Props = { search: ReachSearch; onSearch: (s: ReachSearch) => void };
const TABS: ("map" | ReachView)[] = ["map", ...VIEWS];

export function ReachPage({ search, onSearch }: Props) {
  const t = useT();
  const view = search.view ?? "map";
  // «Da completare» è di chi può dire dove girano le applicazioni.
  const describes = !!usePlatforms().data?.can_manage;
  const tabs = TABS.filter((k) => k !== "missing" || describes || view === k);
  return (
    <>
      <PageHeader
        path={crumbs("devsecops")}
        title={t("reach.title")}
        aiuto={t("reach.help")}
        actions={
          <Link to="/devsecops/posture" className="btn btn-quiet no-underline">
            {t("posture.title")}
          </Link>
        }
      />
      <div className="flex max-w-5xl min-w-0 flex-col gap-5 px-4 pt-2 pb-24 md:px-7" data-testid="reach">
        <TabRail>
          <div
            role="tablist"
            aria-label={t("reach.tabs")}
            className="flex min-w-0 gap-5 overflow-x-auto overflow-y-hidden border-b border-hair"
          >
            {tabs.map((k) => (
              <button
                key={k}
                type="button"
                role="tab"
                aria-selected={view === k}
                className={`bg-transparent ${subTabClass(view === k)}`}
                onClick={() => onSearch({ ...search, view: k === "map" ? undefined : k })}
              >
                {t(`reach.tab.${k}`)}
              </button>
            ))}
          </div>
        </TabRail>
        {view === "map" && <MapView search={search} onSearch={onSearch} describes={describes} />}
        {view === "missing" && <Missing />}
        {view === "platforms" && (
          <Platforms onRisks={(platform) => onSearch({ ...search, view: undefined, all: true, platform })} />
        )}
        {view === "protections" && <Protections />}
      </div>
    </>
  );
}

function MapView({ search, onSearch, describes }: Props & { describes: boolean }) {
  const filter = toReachFilter(search);
  const q = useQuery({
    queryKey: ["reach", "map", filter],
    queryFn: () => reachApi.map(filter),
    placeholderData: keepPreviousData,
  });
  const t = useT();
  const m = q.data;
  const none = useNoApplications(!!m && [m.branches, m.others, m.crossed, m.healthy].every((l) => l.length === 0));
  if (none) return <EmptyFleet why={t("ea.first.why.reach")} />;
  return (
    <>
      <MapFilters m={q.data} search={search} onSearch={onSearch} />
      <ErrorNote error={q.error} />
      {q.isPending && <Loading rows={5} />}
      {q.data && (
        <ReachMap m={q.data} onComplete={describes ? () => onSearch({ ...search, view: "missing" }) : undefined} />
      )}
    </>
  );
}

function MapFilters({ m, search, onSearch }: Props & { m?: Map }) {
  const t = useT();
  const set = (next: ReachSearch) => onSearch({ ...search, ...next });
  return (
    <div
      className="flex flex-wrap items-end gap-3 max-sm:[&>label]:basis-[calc(50%-6px)] [&>label]:!min-w-0 [&>label]:flex-none"
      role="group"
      aria-label={t("posture.f.region")}
    >
      {((m?.area_options.length ?? 0) > 1 || search.area) && (
        <Labelled label={t("posture.f.area")}>
          <Select
            className="field"
            value={search.area ?? ""}
            onChange={(e) => set({ area: e.target.value || undefined })}
          >
            <option value="">{t("posture.f.areaAll")}</option>
            {m?.area_options.map((a) => (
              <option key={a.id} value={a.id}>
                {a.name}
              </option>
            ))}
          </Select>
        </Labelled>
      )}
      <Labelled label={t("posture.f.apps")}>
        <Select
          className="field"
          value={search.all ? "all" : ""}
          onChange={(e) => set({ all: e.target.value === "all" || undefined })}
        >
          <option value="">{t("posture.f.appsImportant")}</option>
          <option value="all">{t("posture.f.appsAll")}</option>
        </Select>
      </Labelled>
      {((m?.supplier_options.length ?? 0) > 0 || search.supplier) && (
        <Labelled label={t("posture.f.supplier")}>
          <Select
            className="field"
            value={search.supplier ?? ""}
            onChange={(e) => set({ supplier: e.target.value || undefined })}
          >
            <option value="">{t("posture.f.supplierAll")}</option>
            <option value="-">{t("posture.f.inHouse")}</option>
            {m?.supplier_options.map((s) => (
              <option key={s} value={s}>
                {s}
              </option>
            ))}
          </Select>
        </Labelled>
      )}
      {((m?.platforms.length ?? 0) > 0 || search.platform) && (
        <Labelled label={t("reach.f.platform")}>
          <Select
            className="field"
            value={search.platform ?? ""}
            onChange={(e) => set({ platform: e.target.value || undefined })}
          >
            <option value="">{t("reach.f.platformAll")}</option>
            {[...new Set([...(m?.platforms ?? []), ...(search.platform ? [search.platform] : [])])].map((p) => (
              <option key={p} value={p}>
                {p}
              </option>
            ))}
          </Select>
        </Labelled>
      )}
      {reachFiltered(search) && (
        <button type="button" className="btn btn-quiet" onClick={() => onSearch({ view: search.view })}>
          {t("posture.f.clear")}
        </button>
      )}
    </div>
  );
}
