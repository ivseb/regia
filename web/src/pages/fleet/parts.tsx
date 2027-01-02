// Mattoni comuni di mappa, elenco e scheda: il segno dello stato, gli ambienti in una riga, i conteggi che filtrano.
import type { ReactNode } from "react";
import { environmentName } from "../../components/environments";
import { Select } from "../../components/select";
import { useT } from "../../i18n/react";
import { tr } from "../../i18n/core";
import { fmtNumber } from "../../i18n/format";
import { giorno } from "../devsecops/parts";
import {
  areas,
  fleetFiltered,
  levelCount,
  levelOf,
  LEVELS,
  UNRELEASED,
  type FleetSearch,
  type Level,
} from "../../lib/fleet";
import type { Fleet, FleetApp, Place } from "../../api/fleetApi";
import { Labelled } from "../reach/parts";

// Il segno dice lo stato anche senza il colore.
const SIGN: Record<Level, [string, string]> = {
  now: ["!", "border-danger bg-danger text-bg"],
  soon: ["•", "border-flag text-flag"],
  never: ["?", "border-dashed border-muted text-muted"],
  fine: ["✓", "border-ok text-ok"],
};

export function Sign({ level }: { level: Level }) {
  const [sign, look] = SIGN[level];
  return (
    <span
      aria-hidden="true"
      className={`inline-flex size-[18px] shrink-0 items-center justify-center rounded-[3px] border text-[12px] leading-none font-bold ${look}`}
    >
      {sign}
    </span>
  );
}

const placeLevel = (a: FleetApp, p: Place): Level =>
  p.state === "grave" ? (levelOf(a) === "now" ? "now" : "soon") : p.state === "unchecked" ? "never" : "fine";
export const placeText = (p: Place): string =>
  p.state === "grave" ? tr("fleet.p.grave", { count: p.grave }) : tr(`fleet.p.${p.state}`);

/** Gli ambienti di un'applicazione, ognuno con il suo stato; per chi non è pubblicata, a che punto è. */
export function Places({ a, max = 3 }: { a: FleetApp; max?: number }) {
  const t = useT();
  if (a.places.length === 0)
    return (
      <span className="text-[12.5px] text-muted">
        {!a.development
          ? t("fleet.p.nowhere")
          : a.checked_at
            ? t("fleet.p.development", { date: giorno(a.checked_at) })
            : t("fleet.p.developmentNone")}
      </span>
    );
  const rest = a.places.length - max;
  return (
    <span className="flex min-w-0 flex-wrap items-center gap-x-3 gap-y-1 text-[12.5px]">
      {a.places.slice(0, max).map((p) => (
        <span
          key={p.name}
          className="inline-flex min-w-0 items-center gap-1.5"
          title={t("fleet.p.label", { name: environmentName(p.name), state: placeText(p) })}
        >
          <Sign level={placeLevel(a, p)} />
          <span className="sr-only">{placeText(p)}: </span>
          <span className="truncate">{environmentName(p.name)}</span>
        </span>
      ))}
      {rest > 0 && <span className="text-muted">{t("fleet.p.others", { count: rest })}</span>}
    </span>
  );
}

type Narrow = { search: FleetSearch; onSearch: (s: FleetSearch) => void };

/** Quante stanno come: ogni conteggio filtra, premuto di nuovo toglie il filtro. */
export function Levels({ items, search, onSearch }: Narrow & { items: FleetApp[] }) {
  const t = useT();
  const count = (l: Level) => levelCount(items, search, l);
  return (
    <div role="group" aria-label={t("fleet.l.region")} className="flex flex-wrap gap-2">
      {LEVELS.filter((l) => count(l) > 0 || search.level === l).map((l) => (
        <button
          key={l}
          type="button"
          aria-pressed={search.level === l}
          className="btn inline-flex items-center gap-2 aria-pressed:border-accent aria-pressed:bg-sel"
          onClick={() => onSearch({ ...search, level: search.level === l ? undefined : l })}
        >
          <Sign level={l} />
          <b className="tabular">{fmtNumber(count(l))}</b>
          <span className="font-normal">{t(`fleet.l.${l}`)}</span>
        </button>
      ))}
    </div>
  );
}

/** I filtri comuni; `children` sono le scelte proprie della pagina. */
export function FleetFilters({ f, search, onSearch, children }: Narrow & { f: Fleet; children?: ReactNode }) {
  const t = useT();
  const set = (next: FleetSearch) => onSearch({ ...search, ...next });
  const list = areas(f);
  const development = f.items.some((a) => a.development);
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
          placeholder={t("fleet.f.findHint")}
          value={search.q ?? ""}
          onChange={(e) => set({ q: e.target.value || undefined })}
        />
      </Labelled>
      {(list.length > 1 || search.area) && (
        <Labelled label={t("fleet.f.area")}>
          <Select
            className="field"
            value={search.area ?? ""}
            onChange={(e) => set({ area: e.target.value || undefined })}
          >
            <option value="">{t("fleet.f.all")}</option>
            {list.map((a) => (
              <option key={a.id} value={a.id}>
                {a.name}
              </option>
            ))}
          </Select>
        </Labelled>
      )}
      {(f.environments.length > 1 || development || search.env) && (
        <Labelled label={t("fleet.f.env")}>
          <Select
            className="field"
            value={search.env ?? ""}
            onChange={(e) => set({ env: e.target.value || undefined })}
          >
            <option value="">{t("fleet.f.envAll")}</option>
            {f.environments.map((e) => (
              <option key={e} value={e}>
                {environmentName(e)}
              </option>
            ))}
            {development && <option value={UNRELEASED}>{t("fleet.f.unreleased")}</option>}
          </Select>
        </Labelled>
      )}
      {children}
      {fleetFiltered(search) && (
        <button
          type="button"
          className="btn btn-quiet"
          onClick={() => onSearch({ group: search.group, lens: search.lens })}
        >
          {t("fleet.f.clear")}
        </button>
      )}
    </div>
  );
}

export function GroupHead({
  title,
  note,
  hot,
  children,
}: {
  title: string;
  note: string;
  hot?: boolean;
  children?: ReactNode;
}) {
  return (
    <div
      className={`flex flex-wrap items-baseline gap-x-3 gap-y-1 border-t-2 pt-2.5 pb-3 ${hot ? "border-danger" : "border-rule"}`}
    >
      <h2>{title}</h2>
      <span className="text-[13px] text-muted">{note}</span>
      {children && <span className="ml-auto">{children}</span>}
    </div>
  );
}
