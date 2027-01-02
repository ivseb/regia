// I comandi sopra la mappa: cercare, scegliere i colori e i filtri. Le azioni rare stanno in «Altro».
import { useState, type ReactNode } from "react";
import type { Graph } from "../../api/eaApi";
import { Select } from "../../components/select";
import { Altro } from "../../components/tidy";
import { useT } from "../../i18n/react";
import { useRegulations } from "../../lib/regulations";
import { critChoices } from "./canvas";
import { TONES, toneName, type Tone } from "./landscapeTone";
import { teamsOnMap } from "./mapFilters";

export type MapFilters = { team: string; minCrit: number; critical: boolean; externals: boolean; continuity: boolean };
export const NO_FILTERS: MapFilters = { team: "", minCrit: 0, critical: false, externals: true, continuity: false };

export function LandscapeToolbar({
  graph,
  tone,
  setTone,
  filters,
  setFilters,
  continuityOn,
  hasExternals,
  onFind,
  more,
}: {
  graph: Graph;
  tone: Tone;
  setTone: (t: Tone) => void;
  filters: MapFilters;
  setFilters: (f: MapFilters) => void;
  continuityOn: boolean;
  hasExternals: boolean;
  /** Falso se non c'è niente con quel nome. */
  onFind: (text: string) => boolean;
  more: ReactNode;
}) {
  const t = useT();
  const norme = useRegulations();
  const [search, setSearch] = useState("");
  const [missing, setMissing] = useState(false);
  // Le applicazioni dismesse non si disegnano: un team che ha solo quelle non si offre.
  const teams = teamsOnMap(graph, (n) => n.state_category !== "done");
  const set = (f: Partial<MapFilters>) => setFilters({ ...filters, ...f });
  const active = [filters.team, filters.minCrit, filters.critical, filters.continuity, !filters.externals].filter(
    Boolean,
  );
  const check = (on: boolean, label: string, change: (v: boolean) => void) => (
    <label className="flex items-center gap-2 py-1">
      <input type="checkbox" checked={on} onChange={(e) => change(e.target.checked)} />
      {label}
    </label>
  );
  return (
    <div className="flex flex-wrap items-end gap-x-3 gap-y-2 px-4 py-3 md:px-7">
      <form
        className="flex min-w-0 flex-[1_1_220px] flex-col gap-1 md:max-w-sm"
        onSubmit={(e) => {
          e.preventDefault();
          if (search.trim()) setMissing(!onFind(search));
        }}
      >
        <label className="label" htmlFor="map-find">
          {t("ea.map.find")}
        </label>
        <input
          id="map-find"
          className="field"
          type="search"
          list="map-names"
          value={search}
          placeholder={t("ea.landscape.findHint")}
          onChange={(e) => {
            setSearch(e.target.value);
            setMissing(false);
          }}
        />
        <datalist id="map-names">
          {graph.nodes
            .filter((n) => n.type === "application" || n.type === "logical_asset")
            .slice(0, 3000)
            .map((n) => (
              <option key={n.id} value={n.name} />
            ))}
        </datalist>
      </form>
      <label className="flex min-w-40 flex-1 flex-col sm:w-52 sm:flex-none gap-1">
        <span className="label">{t("ea.landscape.color")}</span>
        <Select className="field" value={tone} onChange={(e) => setTone(e.target.value as Tone)}>
          {TONES.map((x) => (
            <option key={x} value={x}>
              {toneName(x)}
            </option>
          ))}
        </Select>
      </label>
      <Altro
        keep
        testId="map-filters"
        text={active.length ? t("ea.landscape.filtersOn", { count: active.length }) : t("ea.landscape.filters")}
      >
        <div className="flex w-64 flex-col gap-2 p-2">
          <label className="flex flex-col gap-1">
            <span className="label">{t("ea.map.team")}</span>
            <Select className="field" value={filters.team} onChange={(e) => set({ team: e.target.value })}>
              <option value="">{t("ea.map.allTeams")}</option>
              {teams.map((x) => (
                <option key={x.key} value={x.key}>
                  {x.name}
                </option>
              ))}
            </Select>
          </label>
          <label className="flex flex-col gap-1">
            <span className="label">{t("ea.map.criticality")}</span>
            <Select
              className="field"
              value={filters.minCrit}
              onChange={(e) => set({ minCrit: Number(e.target.value) })}
            >
              {critChoices().map(([value, name]) => (
                <option key={value} value={value}>
                  {name}
                </option>
              ))}
            </Select>
          </label>
          {check(filters.critical, norme.dora ? t("risks.norme.onlyCriticalNow") : t("risks.norme.onlyCritical"), (v) =>
            set({ critical: v }),
          )}
          {hasExternals && check(filters.externals, t("externals.title"), (v) => set({ externals: v }))}
          {continuityOn && check(filters.continuity, t("continuity.map.toggle"), (v) => set({ continuity: v }))}
          {active.length > 0 && (
            <button className="btn self-start" onClick={() => setFilters(NO_FILTERS)}>
              {t("ea.landscape.filtersOff")}
            </button>
          )}
        </div>
      </Altro>
      <Altro testId="map-more" compatto label={t("ea.landscape.actions")}>
        {more}
      </Altro>
      {missing && (
        <p role="status" className="m-0 basis-full text-flag">
          {t("ea.landscape.notFound", { text: search })}
        </p>
      )}
    </div>
  );
}
