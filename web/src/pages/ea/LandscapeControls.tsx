// I comandi e la legenda appoggiati sulla mappa.
import { Link, useNavigate } from "@tanstack/react-router";
import { canWriteEA, eaApi } from "../../api/eaApi";
import { ErrorNote, useSingleSubmission } from "../../components/ui";
import { useT } from "../../i18n/react";
import { useCriticalityLabels } from "../../lib/criticality";
import { useMe } from "../../shell";
import { exportPNG, exportSVG, type useViewport } from "./canvas";
import type { Pos } from "./graphModel";
import { toneLegend, type Tone } from "./landscapeTone";

export function Zoom({
  vp,
  onFit,
  full,
  setFull,
}: {
  vp: ReturnType<typeof useViewport>;
  onFit: () => void;
  full: boolean;
  setFull: (v: boolean) => void;
}) {
  const t = useT();
  const cls = "btn !bg-bg px-3 py-1";
  return (
    <div className="absolute top-3 right-3 flex flex-wrap justify-end gap-1.5">
      <button className={cls} aria-label={t("ea.map.zoomIn")} onClick={() => vp.zoomAt(1.3)}>
        +
      </button>
      <button className={cls} aria-label={t("ea.map.zoomOut")} onClick={() => vp.zoomAt(1 / 1.3)}>
        −
      </button>
      <button className={cls} onClick={onFit}>
        {t("ea.landscape.fit")}
      </button>
      <button className={cls} aria-pressed={full} onClick={() => setFull(!full)}>
        {t(full ? "ea.landscape.fullOff" : "ea.landscape.fullOn")}
      </button>
    </div>
  );
}

export function Legend({ tone }: { tone: Tone }) {
  useCriticalityLabels();
  return (
    <ul className="pointer-events-none absolute bottom-2 left-3 m-0 flex list-none flex-wrap gap-x-3 gap-y-1 rounded bg-bg/90 px-2 py-1 text-[12px]">
      {toneLegend(tone).map(([cls, label]) => (
        <li key={label} className="flex items-center gap-1.5">
          <svg width="10" height="10" aria-hidden="true">
            <rect width="10" height="10" rx="2" className={cls} />
          </svg>
          {label}
        </li>
      ))}
    </ul>
  );
}

/** Oltre questo numero di elementi un diagramma non si salva: lo stesso limite della rete completa. */
const DIAGRAM_MAX = 2000;

/** Le voci del menu della mappa: la rete completa, il salvataggio come diagramma, il riordino e le immagini. */
export function MapActions({
  vp,
  cards,
  drawn,
  onTidy,
}: {
  vp: ReturnType<typeof useViewport>;
  cards: Map<string, Pos>;
  /** Le applicazioni sulla mappa: i servizi esterni non sono elementi del catalogo e non entrano nel diagramma. */
  drawn: string[];
  onTidy?: () => void;
}) {
  const t = useT();
  const nav = useNavigate();
  const canWrite = canWriteEA(useMe().data?.active_tenant?.permissions ?? []);
  const save = useSingleSubmission({
    mutationFn: () =>
      eaApi.createDiagram({
        name: t("ea.map.mapView"),
        kind: "dependency",
        layout: { nodes: drawn.map((id) => ({ id, ...cards.get(id)! })), notes: [] },
      }),
    onSuccess: (d) => nav({ to: "/architecture/diagrams/$id", params: { id: d.id } }),
  });
  const image = (write: typeof exportSVG | typeof exportPNG) => () => {
    if (vp.svgRef.current && vp.gRef.current) void write(vp.svgRef.current, vp.gRef.current, "mappa-architettura");
  };
  return (
    <>
      <Link to="/architecture/map" search={{ view: "network" }}>
        {t("ea.landscape.network")}
      </Link>
      {canWrite && (
        <button
          disabled={save.isPending || drawn.length === 0 || drawn.length > DIAGRAM_MAX}
          onClick={() => save.mutate()}
        >
          {t("ea.map.saveView")}
        </button>
      )}
      {onTidy && <button onClick={onTidy}>{t("ea.landscape.tidy")}</button>}
      <button onClick={image(exportPNG)}>{t("ea.landscape.png")}</button>
      <button onClick={image(exportSVG)}>{t("ea.landscape.svg")}</button>
      <ErrorNote error={save.error} />
    </>
  );
}
