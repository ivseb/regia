// «Aggiungi un riquadro»: quelli pronti per attività, i propri grafici, un grafico nuovo o una vista intera.
import { useState } from "react";
import type { Home, Tile, ViewKey } from "../../api/homeApi";
import { useT } from "../../i18n/react";
import { addTile, catalogue, chartTile } from "../../lib/home";
import type { SavedView } from "../../views/viewsApi";

const MINE = "mine";

type Props = {
  home: Home;
  tab: string;
  tiles: Tile[];
  charts: SavedView[];
  onTiles: (tiles: Tile[]) => void;
  onAddView: (v: ViewKey) => void;
  onNewChart: () => void;
};

export function AddPanel({ home, tab, tiles, charts, onTiles, onAddView, onNewChart }: Props) {
  const t = useT();
  const groups = catalogue(home, tiles);
  const [chosen, setChosen] = useState<string>();
  const active = chosen ?? groups.find((g) => g.view === tab)?.view ?? groups[0]?.view ?? MINE;
  const others = charts.filter((c) => !tiles.some((x) => x.id === chartTile(c.id)));
  const ready = groups.find((g) => g.view === active)?.ids ?? [];
  const cards =
    active === MINE
      ? others.map((c) => ({ id: chartTile(c.id), title: c.name, ask: t(c.mine ? "home.yours" : "home.shared") }))
      : ready.map((id) => ({ id: id as string, title: t(`home.tile.${id}`), ask: t(`home.ask.${id}`) }));
  const chips = groups.map((g) => ({ key: g.view as string, label: t(`home.tab.${g.view}`) }));
  if (charts.length > 0) chips.push({ key: MINE, label: t("home.addMine") });
  return (
    <section
      aria-labelledby="home-add"
      data-testid="home-add"
      className="flex min-w-0 flex-col gap-3.5 rounded-md border border-accent bg-sel p-4"
    >
      <div className="flex min-w-0 flex-wrap items-center gap-x-4 gap-y-2">
        <h2 id="home-add" className="m-0 text-[17px] font-bold">
          {t("home.add")}
        </h2>
        {chips.length > 1 && (
          <div role="group" aria-label={t("home.addActivity")} className="flex min-w-0 flex-wrap gap-1.5">
            {chips.map((c) => (
              <button
                key={c.key}
                type="button"
                aria-pressed={c.key === active}
                className={`btn btn-sm ${c.key === active ? "border-accent font-semibold ring-1 ring-accent" : ""}`}
                onClick={() => setChosen(c.key)}
              >
                {c.label}
              </button>
            ))}
          </div>
        )}
      </div>
      {cards.length === 0 && (
        <p className="m-0 text-muted">{t(active === MINE ? "home.addMineNone" : "home.addAll")}</p>
      )}
      <div className="grid min-w-0 grid-cols-1 gap-2 sm:grid-cols-2 xl:grid-cols-4">
        {cards.map((c) => (
          <button
            key={c.id}
            type="button"
            aria-label={t("home.addTile", { name: c.title })}
            onClick={() => onTiles(addTile(tiles, c.id))}
            className="flex min-w-0 items-start gap-2.5 rounded-md border border-hair bg-bg px-3 py-2.5 text-left hover:border-accent"
          >
            <span aria-hidden="true" className="text-[18px] leading-none font-bold text-accent">
              +
            </span>
            <span className="flex min-w-0 flex-col gap-0.5 [overflow-wrap:anywhere]">
              <b className="text-[14px] leading-tight font-semibold">{c.title}</b>
              <span className="text-[13px] text-muted">{c.ask}</span>
            </span>
          </button>
        ))}
        <button
          type="button"
          onClick={onNewChart}
          className="flex min-h-14 min-w-0 items-center rounded-md border border-dashed border-accent bg-transparent px-3 py-2.5 text-left text-[14px] font-semibold text-accent underline"
        >
          {t("home.newChart")}
        </button>
      </div>
      {home.available.length > 0 && (
        <div className="flex min-w-0 flex-wrap items-center gap-2">
          <span className="text-[14px] font-semibold">{t("home.addView")}</span>
          <ViewButtons keys={home.available} onAdd={onAddView} />
        </div>
      )}
      <p className="m-0 text-[13px] text-muted">{t("home.editHint")}</p>
    </section>
  );
}

export function ViewButtons({ keys, onAdd, busy }: { keys: ViewKey[]; onAdd: (v: ViewKey) => void; busy?: boolean }) {
  const t = useT();
  return keys.map((v) => (
    <button
      key={v}
      type="button"
      className="btn"
      disabled={busy}
      aria-label={t("home.addViewOne", { name: t(`home.tab.${v}`) })}
      onClick={() => onAdd(v)}
    >
      + {t(`home.tab.${v}`)}
    </button>
  ));
}
