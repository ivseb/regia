// «Pipeline» (/devsecops/pipeline): una riga per applicazione, divise per chi deve muoversi. Quelle in cui nessuno deve
// muoversi, e quelle da cui non arriva niente, restano un titolo che si apre.
import { useDeferredValue, useState } from "react";
import { Link } from "@tanstack/react-router";
import { keepPreviousData, useQuery } from "@tanstack/react-query";
import { Select } from "../../components/select";
import { ErrorNote, Loading } from "../../components/ui";
import { fmtNumber } from "../../i18n/format";
import { useT } from "../../i18n/react";
import { useMe } from "../../shell";
import { pathVisible } from "../../modules";
import { pipelinesApi, type Flow, type Line, type LineState } from "../../api/pipelinesApi";
import {
  byState,
  lineAreas,
  linesWaiting,
  linesWithin,
  pipelinesFiltered,
  WAITS,
  waits,
  type PipelinesSearch,
} from "../../lib/pipelines";
import { Panel } from "../devsecops/parts";
import { GroupHead } from "../fleet/parts";
import { Labelled } from "../reach/parts";
import { PipelineRow } from "./PipelineRow";

type Props = { search: PipelinesSearch; onSearch: (s: PipelinesSearch) => void };
const FIRST = 6;
const CALM: readonly LineState[] = ["calm", "silent"];

export function PipelinesPage({ search, onSearch }: Props) {
  const t = useT();
  const me = useMe().data;
  const mine = !!search.mine;
  const q = useQuery({
    queryKey: ["pannelli", "pipelines", "applications", mine],
    queryFn: () => pipelinesApi.list(mine),
    refetchInterval: 60_000,
    placeholderData: keepPreviousData,
  });
  return (
    <Panel
      title={t("pipelines.title")}
      aiuto={t("pipelines.help")}
      testid="pannello-pipeline"
      actions={
        <>
          {pathVisible(me, "/settings/devsecops/policy") && (
            <Link className="btn btn-quiet" to="/settings/devsecops/policy" search={{ tab: "adherence" }}>
              {t("pipelines.policy")}
            </Link>
          )}
          <Link className="btn btn-quiet" to="/devsecops/metrics">
            {t("pipelines.metrics")}
          </Link>
        </>
      }
    >
      <ErrorNote error={q.error} />
      {q.isPending && <Loading rows={6} />}
      {q.data && <View f={q.data} search={search} onSearch={onSearch} />}
    </Panel>
  );
}

function View({ f, search, onSearch }: Props & { f: Flow }) {
  const t = useT();
  const me = useMe().data;
  const late = useDeferredValue(search);
  const base = linesWithin(f.items, late);
  const shown = linesWaiting(base, late.wait);
  const groups = byState(shown);
  const connected = base.filter((l) => l.state !== "silent");
  const branches = connected.reduce((n, l) => n + l.branches, 0);
  const acting = connected.filter((l) => l.state !== "calm").length;
  const connect = pathVisible(me, "/settings/links") ? (
    <Link to="/settings/links" className="text-[13px]">
      {t("pipelines.connect")}
    </Link>
  ) : null;
  if (f.items.length === 0 && !search.mine)
    return (
      <p className="m-0">
        {t("pipelines.empty")} {connect}
      </p>
    );
  return (
    <div className="flex min-w-0 flex-col gap-6">
      <Filters f={f} search={search} onSearch={onSearch} />
      {connected.length > 0 && (
        <p className="m-0 text-[17px] font-semibold" role="status">
          {t("pipelines.sum", { count: connected.length, branches: t("pipelines.branches", { count: branches }) })}{" "}
          {acting > 0 ? t("pipelines.sumWaits", { count: acting }) : t("pipelines.sumCalm")}
        </p>
      )}
      <Chips items={base} search={search} onSearch={onSearch} />
      {shown.length === 0 && <p className="m-0 text-muted">{t("pipelines.nothing")}</p>}
      {groups.map((g) => (
        <Group
          key={g.state}
          {...g}
          now={f.at}
          days={f.days}
          open={!!late.q}
          extra={g.state === "silent" ? connect : null}
        />
      ))}
    </div>
  );
}

function Chips({ items, search, onSearch }: Props & { items: Line[] }) {
  const t = useT();
  return (
    <div role="group" aria-label={t("pipelines.f.waits")} className="flex flex-wrap gap-2 empty:hidden">
      {WAITS.map((w) => {
        const count = items.reduce((n, l) => n + waits(l, w), 0);
        return count > 0 || search.wait === w ? (
          <button
            key={w}
            type="button"
            aria-pressed={search.wait === w}
            className="btn inline-flex items-center gap-2 aria-pressed:border-accent aria-pressed:bg-sel"
            onClick={() => onSearch({ ...search, wait: search.wait === w ? undefined : w })}
          >
            <b className={`tabular ${w === "broken" ? "text-danger" : ""}`}>{fmtNumber(count)}</b>
            <span className="font-normal">{t(`pipelines.c.${w}`, { count })}</span>
          </button>
        ) : null;
      })}
    </div>
  );
}

type GroupProps = {
  state: LineState;
  items: Line[];
  now: string;
  days: number;
  open: boolean;
  extra: React.ReactNode;
};

function Group({ state, items, now, days, open, extra }: GroupProps) {
  const t = useT();
  const calm = CALM.includes(state) && !open;
  const [shut, setShut] = useState(true);
  const [all, setAll] = useState(false);
  const hidden = calm && shut;
  const more = items.length - FIRST;
  return (
    <section aria-label={t(`pipelines.g.${state}`)} data-testid={`state-${state}`} className="flex min-w-0 flex-col">
      <GroupHead
        title={t(`pipelines.g.${state}`)}
        note={`${t("fleet.n.apps", { count: items.length })} · ${t(`pipelines.g.${state}Note`)}`}
        hot={state === "broken"}
      >
        {calm && (
          <span className="flex items-center gap-3">
            {extra}
            <button type="button" className="btn btn-quiet" aria-expanded={!hidden} onClick={() => setShut(!shut)}>
              {t(hidden ? "fleet.n.show" : "fleet.n.hide")}
            </button>
          </span>
        )}
      </GroupHead>
      {!hidden && state === "silent" && <Silent items={items} />}
      {!hidden && state !== "silent" && (
        <ul className="m-0 list-none p-0">
          {(all ? items : items.slice(0, FIRST)).map((l) => (
            <PipelineRow key={l.id} l={l} now={now} days={days} />
          ))}
        </ul>
      )}
      {!hidden && state !== "silent" && more > 0 && !all && (
        <button type="button" className="btn btn-quiet mt-2 self-start" onClick={() => setAll(true)}>
          {t("fleet.n.more", { count: more })}
        </button>
      )}
    </section>
  );
}

/** Di queste non c'è niente da leggere: basta il nome, per aprirle. */
function Silent({ items }: { items: Line[] }) {
  return (
    <ul className="m-0 grid list-none grid-cols-1 gap-x-6 gap-y-1 p-0 sm:grid-cols-2 lg:grid-cols-3">
      {items.map((l) => (
        <li key={l.id} className="min-w-0">
          <Link
            to="/devsecops/applications/$key"
            params={{ key: l.application?.key ?? "" }}
            className="nome [overflow-wrap:anywhere]"
          >
            {l.title}
          </Link>{" "}
          <span className="text-[12.5px] text-muted">{l.application?.area}</span>
        </li>
      ))}
    </ul>
  );
}

function Filters({ f, search, onSearch }: Props & { f: Flow }) {
  const t = useT();
  const set = (next: PipelinesSearch) => onSearch({ ...search, ...next });
  const areas = lineAreas(f);
  return (
    <div
      role="group"
      aria-label={t("posture.f.region")}
      className="flex flex-wrap items-end gap-3 max-sm:[&>label]:basis-[calc(50%-6px)] [&>label]:!min-w-0 [&>label]:flex-none"
    >
      <Labelled label={t("fleet.f.find")}>
        <input
          type="search"
          className="field sm:w-72"
          placeholder={t("pipelines.f.findHint")}
          value={search.q ?? ""}
          onChange={(e) => set({ q: e.target.value || undefined })}
        />
      </Labelled>
      {(areas.length > 1 || search.area) && (
        <Labelled label={t("fleet.f.area")}>
          <Select
            className="field"
            value={search.area ?? ""}
            onChange={(e) => set({ area: e.target.value || undefined })}
          >
            <option value="">{t("fleet.f.all")}</option>
            {areas.map((a) => (
              <option key={a.id} value={a.id}>
                {a.name}
              </option>
            ))}
          </Select>
        </Labelled>
      )}
      <Labelled label={t("pipelines.f.mine")}>
        <Select
          className="field"
          value={search.mine ? "mine" : ""}
          onChange={(e) => set({ mine: e.target.value === "mine" || undefined })}
        >
          <option value="">{t("pipelines.f.mineAll")}</option>
          <option value="mine">{t("pipelines.f.mineOnly")}</option>
        </Select>
      </Labelled>
      {pipelinesFiltered(search) && (
        <button type="button" className="btn btn-quiet" onClick={() => onSearch({})}>
          {t("fleet.f.clear")}
        </button>
      )}
    </div>
  );
}
