// «Applicazioni» (/devsecops/applications): un elenco solo, in ordine di quando va fatto il lavoro. Si può leggere per
// correzione comune (una richiesta a tutte) o per asset logico. Aprendo una riga si vede tutto di quell'applicazione.
import { useDeferredValue, useState } from "react";
import { Link } from "@tanstack/react-router";
import { Select } from "../../components/select";
import { ErrorNote, Loading } from "../../components/ui";
import { useT } from "../../i18n/react";
import { tr } from "../../i18n/core";
import { Panel } from "../devsecops/parts";
import {
  byAsset,
  byFix,
  byWhen,
  LIST_GROUPS,
  picked,
  within,
  type FleetSearch,
  type Group,
  type ListGroup,
  type When,
  ZONES,
} from "../../lib/fleet";
import type { Fleet, FleetApp } from "../../api/fleetApi";
import { Labelled } from "../reach/parts";
import { AskNote } from "../posture/items";
import { useFleet } from "./data";
import { EmptyFleet } from "./EmptyFleet";
import { FleetFilters, GroupHead, Levels, Places } from "./parts";
import { assetText, dueText, gainText, joined, sizeText, whatText, zoneText } from "./words";

type Props = { search: FleetSearch; onSearch: (s: FleetSearch) => void };
const MAKE = { when: byWhen, fix: byFix, asset: byAsset };
const FIRST = 6;
const FIRST_GROUPS = 12;

export function ApplicationsPage({ search, onSearch }: Props) {
  const t = useT();
  const q = useFleet();
  return (
    <Panel title={t("fleet.list.title")} aiuto={t("fleet.list.help")} testid="fleet-list">
      <ErrorNote error={q.error} />
      {q.isLoading && <Loading rows={6} />}
      {!q.isLoading && !q.error && !q.data?.items.length && <EmptyFleet why={t("ea.first.why.list")} />}
      {q.data && q.data.items.length > 0 && <ListView f={q.data} search={search} onSearch={onSearch} />}
    </Panel>
  );
}

function ListView({ f, search, onSearch }: Props & { f: Fleet }) {
  const t = useT();
  const late = useDeferredValue(search);
  const by: ListGroup = LIST_GROUPS.find((g) => g === search.group) ?? "when";
  const base = within(f.items, late);
  const groups = MAKE[by](picked(base, late));
  const [all, setAll] = useState(false);
  const shown = all || by === "when" ? groups : groups.slice(0, FIRST_GROUPS);
  return (
    <div className="flex min-w-0 flex-col gap-5">
      <FleetFilters f={f} search={search} onSearch={onSearch}>
        <Labelled label={t("fleet.f.zone")}>
          <Select
            className="field"
            value={search.zone ?? ""}
            onChange={(e) => onSearch({ ...search, zone: ZONES.find((z) => z === e.target.value) })}
          >
            <option value="">{t("fleet.f.zoneAll")}</option>
            {ZONES.map((z) => (
              <option key={z} value={z}>
                {t(`fleet.z.${z}`)}
              </option>
            ))}
          </Select>
        </Labelled>
        <Labelled label={t("fleet.f.group")}>
          <Select
            className="field"
            value={by}
            onChange={(e) => onSearch({ ...search, group: LIST_GROUPS.find((g) => g === e.target.value) })}
          >
            {LIST_GROUPS.map((g) => (
              <option key={g} value={g}>
                {t(`fleet.g.${g}`)}
              </option>
            ))}
          </Select>
        </Labelled>
      </FleetFilters>
      <Levels items={base} search={search} onSearch={onSearch} />
      {groups.length === 0 && <p className="m-0 text-muted">{t("fleet.n.nothing")}</p>}
      {shown.map((g) => (
        <Rows key={`${by}${g.id}`} g={g} by={by} now={f.at} open={!!(late.level || late.q)} />
      ))}
      {shown.length < groups.length && (
        <button type="button" className="btn self-start" onClick={() => setAll(true)}>
          {t("fleet.n.moreGroups", { count: groups.length - shown.length })}
        </button>
      )}
    </div>
  );
}

function groupTitle(by: ListGroup, g: Group): string {
  if (g.id === "fix:") return tr("fleet.fix.code_group");
  if (g.id.startsWith("fix:")) return tr("fleet.fix.group", { package: g.name });
  if (by === "asset") return g.name || tr("fleet.noAssetGroup");
  return tr(`fleet.w.${g.id as When}`);
}

function Rows({ g, by, now, open }: { g: Group; by: ListGroup; now: string; open: boolean }) {
  const t = useT();
  const [all, setAll] = useState(false);
  const [calm, setCalm] = useState(!!g.calm);
  const hidden = calm && !open;
  const more = g.items.length - FIRST;
  const title = groupTitle(by, g);
  return (
    <section aria-label={title} data-testid={`group-${g.id || "none"}`} className="flex min-w-0 flex-col">
      <GroupHead title={title} note={sizeText(g)} hot={g.hot}>
        {g.calm && !open && (
          <button type="button" className="btn btn-quiet" aria-expanded={!hidden} onClick={() => setCalm(!calm)}>
            {t(hidden ? "fleet.n.show" : "fleet.n.hide")}
          </button>
        )}
      </GroupHead>
      {!hidden && (
        <ul className="m-0 list-none p-0">
          {(all ? g.items : g.items.slice(0, FIRST)).map((a) => (
            <Line key={a.application.id} a={a} now={now} />
          ))}
        </ul>
      )}
      {!hidden && more > 0 && !all && (
        <button type="button" className="btn btn-quiet mt-2 self-start" onClick={() => setAll(true)}>
          {t("fleet.n.more", { count: more })}
        </button>
      )}
    </section>
  );
}

function Line({ a, now }: { a: FleetApp; now: string }) {
  const [due, dueNote] = dueText(a, now);
  const late = a.when === "late";
  return (
    <li
      data-testid={`app-${a.application.key}`}
      className="grid grid-cols-1 gap-x-5 gap-y-1.5 border-t border-hair py-3 first:border-t-0 md:grid-cols-[7.5rem_minmax(0,1.3fr)_minmax(0,1.6fr)_minmax(0,1.3fr)]"
    >
      <span className={late ? "text-danger" : ""}>
        <b>{due}</b> <span className={`text-[12.5px] md:block ${late ? "" : "text-muted"}`}>{dueNote}</span>
      </span>
      <span className="min-w-0">
        <Link
          to="/devsecops/applications/$key"
          params={{ key: a.application.key }}
          className="nome font-bold [overflow-wrap:anywhere]"
        >
          {a.application.title}
        </Link>
        <span className="block text-[12.5px] text-muted">
          {joined(a.application.area || tr("fleet.noArea"), assetText(a))}
        </span>
      </span>
      <span className="min-w-0 [overflow-wrap:anywhere]">
        {whatText(a)}
        <span className="block text-[12.5px] text-muted">{gainText(a)}</span>
        <span className="block text-[12.5px]">
          <AskNote ask={a.ask} />
        </span>
      </span>
      <span className="flex min-w-0 flex-col gap-1">
        <span className="text-[13px]">{zoneText(a)}</span>
        <Places a={a} />
      </span>
    </li>
  );
}
