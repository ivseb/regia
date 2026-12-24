// «Mappa» (/devsecops/map): tutte le applicazioni a riquadri, da quelle aperte a Internet a quelle interne. Ogni
// riquadro si legge da solo: che applicazione è, di che area, che cosa va fatto ed entro quando, come sta in ogni ambiente.
import { useDeferredValue, useState } from "react";
import { Link } from "@tanstack/react-router";
import { Select } from "../../components/select";
import { ErrorNote, Loading } from "../../components/ui";
import { useT } from "../../i18n/react";
import { tr } from "../../i18n/core";
import { giorno, Panel } from "../devsecops/parts";
import {
  byArea,
  byAsset,
  byZone,
  LENSES,
  levelOf,
  MAP_GROUPS,
  onlyOutside,
  picked,
  pressing,
  split,
  within,
  type FleetSearch,
  type Group,
  type Lens,
  type Level,
  type MapGroup,
  type Zone,
} from "../../lib/fleet";
import type { Fleet, FleetApp } from "../../api/fleetApi";
import { Labelled } from "../reach/parts";
import { useFleet } from "./data";
import { EmptyFleet } from "./EmptyFleet";
import { FleetFilters, GroupHead, Levels, Places } from "./parts";
import { assetText, joined, sizeText, whatText, zoneText } from "./words";

type Props = { search: FleetSearch; onSearch: (s: FleetSearch) => void };
const MAKE = { zone: byZone, area: byArea, asset: byAsset };
const FIRST = 8;
const FIRST_GROUPS = 8;

export function MapPage({ search, onSearch }: Props) {
  const t = useT();
  const q = useFleet();
  return (
    <Panel title={t("fleet.map.title")} aiuto={t("fleet.map.help")} testid="fleet-map">
      <ErrorNote error={q.error} />
      {q.isLoading && <Loading rows={6} />}
      {!q.isLoading && !q.error && !q.data?.items.length && <EmptyFleet why={t("ea.first.why.map")} />}
      {q.data && q.data.items.length > 0 && <MapView f={q.data} search={search} onSearch={onSearch} />}
    </Panel>
  );
}

function MapView({ f, search, onSearch }: Props & { f: Fleet }) {
  const t = useT();
  const late = useDeferredValue(search);
  const by: MapGroup = MAP_GROUPS.find((g) => g === search.group) ?? "zone";
  const lens: Lens = search.lens ?? "urgency";
  const base = within(f.items, late);
  const groups = MAKE[by](picked(base, late));
  const [all, setAll] = useState(false);
  const shown = all || by === "zone" || late.q ? groups : groups.slice(0, FIRST_GROUPS);
  return (
    <div className="flex min-w-0 flex-col gap-5">
      <FleetFilters f={f} search={search} onSearch={onSearch}>
        <Labelled label={t("fleet.f.group")}>
          <Select
            className="field"
            value={by}
            onChange={(e) => onSearch({ ...search, group: MAP_GROUPS.find((g) => g === e.target.value) })}
          >
            {MAP_GROUPS.map((g) => (
              <option key={g} value={g}>
                {t(`fleet.g.${g}`)}
              </option>
            ))}
          </Select>
        </Labelled>
        <Labelled label={t("fleet.f.lens")}>
          <Select
            className="field"
            value={lens}
            onChange={(e) => onSearch({ ...search, lens: LENSES.find((l) => l === e.target.value && l !== "urgency") })}
          >
            {LENSES.map((l) => (
              <option key={l} value={l}>
                {t(`fleet.lens.${l}`)}
              </option>
            ))}
          </Select>
        </Labelled>
      </FleetFilters>
      <div className="flex flex-col gap-1">
        <p className="m-0 text-[18px] font-bold">{headline(base, lens)}</p>
        <p className="m-0 text-muted">{details(base, lens)}</p>
      </div>
      <Levels items={base} search={search} onSearch={onSearch} />
      {groups.length === 0 && <p className="m-0 text-muted">{t("fleet.n.nothing")}</p>}
      {shown.map((g) => (
        <Tiles key={`${by}${g.id}`} g={g} by={by} lens={lens} level={late.level} />
      ))}
      {shown.length < groups.length && (
        <button type="button" className="btn self-start" onClick={() => setAll(true)}>
          {t("fleet.n.moreGroups", { count: groups.length - shown.length })}
        </button>
      )}
    </div>
  );
}

const important = (a: FleetApp) => a.criticality === "critical" || a.criticality === "high";

function headline(items: FleetApp[], lens: Lens): string {
  if (lens === "importance")
    return tr("fleet.say.important", { count: items.filter(important).length, total: items.length });
  const { level, apps } = pressing(items);
  return level
    ? tr(`fleet.say.${level}`, { count: apps.length, total: items.length })
    : tr("fleet.say.none", { count: items.length });
}

function details(items: FleetApp[], lens: Lens): string {
  const of = lens === "importance" ? items.filter(important) : pressing(items).apps;
  const say = (k: "open" | "reached" | "outside" | "development", list: FleetApp[]) =>
    list.length > 0 && tr(`fleet.say.${k}`, { count: list.length });
  return [
    say(
      "open",
      of.filter((a) => a.zone === "internet"),
    ),
    say(
      "reached",
      of.filter((a) => a.zone === "reached"),
    ),
    lens === "urgency" &&
      say(
        "outside",
        of.filter((a) => onlyOutside(a).length > 0),
      ),
    say(
      "development",
      items.filter((a) => a.development),
    ),
  ]
    .filter(Boolean)
    .join(" ");
}

function groupTitle(by: MapGroup, g: Group): [string, string] {
  if (by === "zone") return [tr(`fleet.z.${g.id as Zone}`), `${sizeText(g)}: ${tr(`fleet.z.${g.id as Zone}Note`)}`];
  if (g.id) return [g.name, sizeText(g)];
  if (by === "area") return [tr("fleet.noArea"), sizeText(g)];
  return [tr("fleet.noAssetGroup"), `${sizeText(g)}: ${tr("fleet.noAssetNote")}`];
}

function Tiles({ g, by, lens, level }: { g: Group; by: MapGroup; lens: Lens; level?: Level }) {
  const t = useT();
  const [all, setAll] = useState(false);
  const [open, setOpen] = useState(false);
  // Chi ha scelto uno stato vuole vedere proprio quelle, anche se sono a posto.
  const parts = split(g.items, lens);
  const list = level ? [...parts.loud, ...parts.calm] : parts.loud;
  const calm = level ? [] : parts.calm;
  const [title, note] = groupTitle(by, g);
  const max = by === "asset" ? FIRST / 2 : FIRST;
  const more = list.length - max;
  const calmText = t(lens === "importance" ? "fleet.n.minor" : "fleet.n.calm", { count: calm.length });
  return (
    <section aria-label={title} data-testid={`group-${g.id || "none"}`} className="flex min-w-0 flex-col">
      <GroupHead title={title} note={note} hot={g.hot}>
        {calm.length > 0 && (
          <button type="button" className="btn btn-quiet" aria-expanded={open} onClick={() => setOpen(!open)}>
            {open ? t("fleet.n.hide") : calmText}
          </button>
        )}
      </GroupHead>
      {list.length === 0 && !open && (
        <p className="m-0 text-muted">{t(lens === "importance" ? "fleet.n.quietImportance" : "fleet.n.quiet")}</p>
      )}
      <Grid items={all ? list : list.slice(0, max)} by={by} lens={lens} />
      {more > 0 && !all && (
        <button type="button" className="btn btn-quiet mt-2 self-start" onClick={() => setAll(true)}>
          {t("fleet.n.more", { count: more })}
        </button>
      )}
      {open && (
        <div className="mt-3">
          <Grid items={calm} by={by} lens={lens} />
        </div>
      )}
    </section>
  );
}

function Grid({ items, by, lens }: { items: FleetApp[]; by: MapGroup; lens: Lens }) {
  return (
    <ul className="m-0 grid list-none grid-cols-[repeat(auto-fill,minmax(min(100%,17rem),1fr))] gap-2.5 p-0">
      {items.map((a) => (
        <Tile key={a.application.id} a={a} by={by} lens={lens} />
      ))}
    </ul>
  );
}

const EDGE: Record<Level, string> = {
  now: "border-l-danger",
  soon: "border-l-flag",
  never: "border-l-muted border-dashed",
  fine: "border-l-ok",
};

/** Il titolo del gruppo dice già una delle tre: area, asset o da dove si raggiunge. Le altre due stanno qui. */
function meta(a: FleetApp, by: MapGroup): string {
  const area = a.application.area || tr("fleet.noArea");
  if (by === "zone") return joined(area, assetText(a));
  return by === "area" ? joined(assetText(a), zoneText(a)) : joined(area, zoneText(a));
}

function Tile({ a, by, lens }: { a: FleetApp; by: MapGroup; lens: Lens }) {
  const level = levelOf(a);
  return (
    <li className="min-w-0">
      <Link
        to="/devsecops/applications/$key"
        params={{ key: a.application.key }}
        data-testid={`tile-${a.application.key}`}
        className={`flex h-full min-w-0 flex-col gap-1 rounded-[var(--radius)] border border-l-4 border-hair p-3 !text-fg !no-underline hover:bg-sel ${EDGE[level]}`}
      >
        <b className="text-[15px] leading-snug [overflow-wrap:anywhere]">{a.application.title}</b>
        <span className="text-[12.5px] text-muted">{meta(a, by)}</span>
        {lens === "importance" ? (
          <span className="text-[13.5px]">
            {tr(`fleet.i.${a.criticality || "none"}`)}
            {a.data && `, ${tr("fleet.i.data")}`}
          </span>
        ) : (
          level !== "fine" && (
            <span className="text-[13.5px] [overflow-wrap:anywhere]">
              <b>{whatText(a)}</b>
              <TileDue a={a} />
            </span>
          )
        )}
        <span className="mt-auto pt-1.5">
          <Places a={a} />
        </span>
        <span className="sr-only">{tr(`fleet.l1.${level}`)}</span>
      </Link>
    </li>
  );
}

function TileDue({ a }: { a: FleetApp }) {
  if (a.when === "never") return <span className="block text-muted">{tr("fleet.due.neverNote")}</span>;
  if (a.when === "before") return <span className="block text-muted">{tr("fleet.due.beforeOut")}</span>;
  if (!a.due_at) return null;
  const late = a.when === "late";
  return (
    <span className={`block ${late ? "font-semibold text-danger" : "text-muted"}`}>
      {tr(late ? "fleet.due.wasBy" : "fleet.due.by", { date: giorno(a.due_at) })}
    </span>
  );
}
