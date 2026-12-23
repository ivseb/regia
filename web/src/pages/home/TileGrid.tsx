// I riquadri di una vista, su due colonne. Mentre la si sistema ognuno si trascina, si sposta con le frecce, si
// allarga e si toglie.
import { useCallback, useEffect, useRef, useState, type Dispatch, type ReactNode, type SetStateAction } from "react";
import type { Home, Tile } from "../../api/homeApi";
import { useT } from "../../i18n/react";
import { chartOf, isReady, moveTile, reachable, resizeTile } from "../../lib/home";
import type { SavedView } from "../../views/viewsApi";
import { Loading } from "../../components/ui";
import { ReadyBody, SavedBody } from "./TileBody";
import { EmptyTile } from "./tiles/parts";

type Charts = { data?: SavedView[]; isPending: boolean };

type Props = {
  home: Home;
  tiles: Tile[];
  charts: Charts;
  /** Presente mentre si sistema la vista. */
  onChange?: (tiles: Tile[]) => void;
};

export function TileGrid({ home, tiles, charts, onChange }: Props) {
  const t = useT();
  const host = useRef<HTMLDivElement>(null);
  const [dragged, setDragged] = useState<string>();
  const [over, setOver] = useState<string>();
  const [news, setNews] = useState("");
  const [empty, setEmpty] = useState<string[]>([]);
  // Spostando un riquadro il browser toglie il fuoco dal pulsante premuto: lo si rimette dov'era.
  const focus = useRef<string>(undefined);
  useEffect(() => {
    if (focus.current) host.current?.querySelector<HTMLElement>(`[data-focus="${CSS.escape(focus.current)}"]`)?.focus();
    focus.current = undefined;
  }, [tiles]);
  const move = (id: string, to: number, title: string) => {
    onChange?.(moveTile(tiles, id, to));
    setNews(t("home.moved", { name: title, at: to + 1, of: tiles.length }));
  };
  const end = () => {
    setDragged(undefined);
    setOver(undefined);
  };
  const idle = onChange ? [] : tiles.filter((x) => empty.includes(x.id));
  return (
    <div ref={host} className="grid min-w-0 grid-cols-1 gap-x-9 gap-y-8 lg:grid-cols-2" data-testid="home-tiles">
      {onChange && (
        <p className="sr-only" role="status">
          {news}
        </p>
      )}
      {tiles.map((tile, i) => {
        const { title, note } = named(tile.id, charts, t);
        const heading = `tile-${tile.id}`;
        const step = (dir: number) => {
          // In fondo alla fila il pulsante premuto si spegne: il fuoco passa a quello opposto.
          const last = i + dir === 0 || i + dir === tiles.length - 1;
          focus.current = `${tile.id}:${last ? -dir : dir}`;
          move(tile.id, i + dir, title);
        };
        return (
          <section
            key={tile.id}
            aria-labelledby={heading}
            data-testid={`tile-${tile.id}`}
            hidden={idle.includes(tile)}
            draggable={!!onChange}
            onDragStart={(e) => {
              e.dataTransfer.effectAllowed = "move";
              e.dataTransfer.setData("text/plain", title);
              setDragged(tile.id);
            }}
            onDragOver={(e) => {
              if (!dragged) return;
              e.preventDefault();
              setOver(tile.id);
            }}
            onDrop={(e) => {
              e.preventDefault();
              if (dragged && dragged !== tile.id) move(dragged, i, named(dragged, charts, t).title);
              end();
            }}
            onDragEnd={end}
            className={`@container min-w-0 ${tile.size === "full" ? "lg:col-span-2" : ""} ${
              onChange
                ? `cursor-grab rounded-md border border-dashed p-3.5 ${over === tile.id && dragged !== tile.id ? "border-accent bg-sel" : "border-rule"} ${dragged === tile.id ? "opacity-50" : ""}`
                : "border-t border-rule pt-4"
            }`}
          >
            <div className="flex min-w-0 flex-wrap items-center justify-between gap-x-3 gap-y-2 pb-3">
              <h2 id={heading} className="m-0 min-w-0 text-[17px] leading-tight font-bold [overflow-wrap:anywhere]">
                {title}
                {note && <span className="ml-2 text-[13px] font-normal text-muted">{note}</span>}
              </h2>
              {onChange && (
                <TileControls
                  id={tile.id}
                  title={title}
                  full={tile.size === "full"}
                  first={i === 0}
                  last={i === tiles.length - 1}
                  onStep={step}
                  onResize={() => onChange(resizeTile(tiles, tile.id))}
                  onRemove={() => onChange(tiles.filter((x) => x.id !== tile.id))}
                />
              )}
            </div>
            <Reporting id={tile.id} onEmpty={setEmpty}>
              <Body id={tile.id} home={home} charts={charts} />
            </Reporting>
          </section>
        );
      })}
      {idle.length > 0 && (
        <p className="m-0 border-t border-hair pt-4 text-[14px] text-muted lg:col-span-2" data-testid="home-idle">
          {t("home.nothingIn", { list: idle.map((x) => named(x.id, charts, t).title).join(", ") })}
        </p>
      )}
    </div>
  );
}

/** Ascolta se il riquadro ha qualcosa da mostrare: una sezione vuota non resta nella pagina. */
function Reporting({ id, onEmpty, children }: ReportingProps) {
  const report = useCallback(
    (empty: boolean) => onEmpty((all) => (empty ? [...all, id] : all.filter((x) => x !== id))),
    [id, onEmpty],
  );
  return <EmptyTile value={report}>{children}</EmptyTile>;
}
type ReportingProps = { id: string; onEmpty: Dispatch<SetStateAction<string[]>>; children: ReactNode };

function Body({ id, home, charts }: { id: string; home: Home; charts: Charts }) {
  const chart = chartOf(id);
  if (chart !== undefined)
    return charts.isPending ? <Loading rows={3} /> : <SavedBody chart={charts.data?.find((v) => v.id === chart)} />;
  return isReady(id) ? (
    <ReadyBody id={id} views={home.views.length ? home.views.map((v) => v.key) : reachable(home)} />
  ) : null;
}

/** Il titolo del riquadro; per un grafico anche di chi è. */
function named(id: string, charts: Charts, t: ReturnType<typeof useT>): { title: string; note?: string } {
  if (isReady(id)) return { title: t(`home.tile.${id}`) };
  const chart = charts.data?.find((v) => v.id === chartOf(id));
  if (!chart) return { title: t("charts.one") };
  return { title: chart.name, note: t(chart.mine ? "home.yours" : "home.shared") };
}

type ControlsProps = {
  id: string;
  title: string;
  full: boolean;
  first: boolean;
  last: boolean;
  onStep: (dir: -1 | 1) => void;
  onResize: () => void;
  onRemove: () => void;
};

function TileControls({ id, title, full, first, last, onStep, onResize, onRemove }: ControlsProps) {
  const t = useT();
  return (
    <span className="flex shrink-0 gap-1">
      <button
        type="button"
        className="btn btn-sm"
        data-focus={`${id}:-1`}
        disabled={first}
        aria-label={t("home.before", { name: title })}
        onClick={() => onStep(-1)}
      >
        ←
      </button>
      <button
        type="button"
        className="btn btn-sm"
        data-focus={`${id}:1`}
        disabled={last}
        aria-label={t("home.after", { name: title })}
        onClick={() => onStep(1)}
      >
        →
      </button>
      <button
        type="button"
        className="btn btn-sm max-lg:hidden"
        aria-label={t(full ? "home.narrowerOf" : "home.widerOf", { name: title })}
        onClick={onResize}
      >
        {t(full ? "home.narrower" : "home.wider")}
      </button>
      <button type="button" className="btn btn-sm" aria-label={t("home.remove", { name: title })} onClick={onRemove}>
        ×
      </button>
    </span>
  );
}
