// La mappa a riquadri: un riquadro per asset logico con le sue applicazioni, le frecce di chi usa che cosa e i servizi
// esterni. Si trascina, si ingrandisce, si sceglie un elemento e si chiede chi ne risente se si ferma.
import { useCallback, useEffect, useLayoutEffect, useMemo, useRef, useState } from "react";
import { Link } from "@tanstack/react-router";
import { useQuery } from "@tanstack/react-query";
import { continuityApi } from "../../api/continuityApi";
import { eaApi, type Graph, type GraphNode } from "../../api/eaApi";
import { ErrorNote } from "../../components/ui";
import { useT } from "../../i18n/react";
import { moduleOn } from "../../modules";
import { useNarrow } from "../../components/timeline";
import { useMe } from "../../shell";
import { useExternals } from "../externals/data";
import { useViewport } from "./canvas";
import { adjacency, type Pos } from "./graphModel";
import { Legend, MapActions, Zoom } from "./LandscapeControls";
import { BOX, BoxLayer, CardLayer, LinkLayer } from "./LandscapeLayers";
import {
  CARD_H,
  CARD_W,
  CROWDED_ABOVE,
  affected,
  cardPositions,
  externalBox,
  externalId,
  groupBoxes,
  mapLinks,
  membership,
  placeBoxes,
  type MapExternal,
} from "./landscapeModel";
import { LandscapePanel } from "./LandscapePanel";
import { CRIT_RANK } from "./mapFilters";
import { NothingShown } from "./NothingShown";
import { LandscapeToolbar, NO_FILTERS, type MapFilters } from "./LandscapeToolbar";
import type { Tone } from "./landscapeTone";
import { useBoxPlaces } from "./useBoxPlaces";

/** Sotto questo ingrandimento i nomi delle schede non si leggono. */
const UNREADABLE = 0.4;

export function Landscape({ graph, focus, stop }: { graph: Graph; focus?: string; stop?: boolean }) {
  const t = useT();
  const me = useMe().data;
  const [tone, setTone] = useState<Tone>("criticality");
  const [filters, setFilters] = useState<MapFilters>(NO_FILTERS);
  const [selected, setSelected] = useState<string | null>(null);
  const [tracing, setTracing] = useState(!!stop);
  const [full, setFull] = useState(false);
  const narrow = useNarrow();
  const about = useQuery({ queryKey: ["ea", "landscape"], queryFn: eaApi.landscape, staleTime: 30_000 });
  const census = useExternals();
  const continuityOn = moduleOn(me, "continuity");
  const cont = useQuery({
    queryKey: ["continuity", "graph"],
    queryFn: continuityApi.graph,
    enabled: continuityOn && filters.continuity,
    staleTime: 30_000,
  });

  const byID = useMemo(() => new Map(graph.nodes.map((n) => [n.id, n])), [graph.nodes]);
  const info = useMemo(() => new Map((about.data?.items ?? []).map((a) => [a.id, a])), [about.data]);
  const members = useMemo(() => membership(graph), [graph]);
  const adj = useMemo(() => adjacency(graph.edges, graph.edge_types), [graph]);
  const externals = useMemo<MapExternal[]>(
    () =>
      (census.data?.items ?? [])
        .filter((x) => x.state !== "retired" && x.state !== "ours")
        .map((x) => ({ id: x.id, name: x.name, applications: x.uses.map((u) => u.id).filter((id) => byID.has(id)) })),
    [census.data, byID],
  );

  const narrowed = !!filters.team || filters.minCrit > 0 || filters.critical;
  const { boxes, links } = useMemo(() => {
    const visible = (n: GraphNode) =>
      (!filters.team || n.team_id === filters.team) &&
      (CRIT_RANK[n.criticality ?? ""] ?? 0) >= filters.minCrit &&
      (!filters.critical || !!n.dora) &&
      n.state_category !== "done" &&
      !info.get(n.id)?.joined;
    const names = {
      shared: t("ea.landscape.shared"),
      ungrouped: t("ea.landscape.ungrouped"),
      ungroupedOf: (team: string) => t("ea.landscape.ungroupedOf", { team }),
    };
    const own = groupBoxes(graph, visible, names, !narrowed);
    const apps = new Set(own.flatMap((b) => b.apps.map((a) => a.id)));
    const outside = filters.externals ? externalBox(externals, apps, t("externals.title")) : null;
    const placed = placeBoxes(outside ? [...own, outside] : own, narrow);
    const shown = new Set(placed.flatMap((b) => b.apps.map((a) => a.id)));
    return { boxes: placed, links: mapLinks(graph, externals, shown) };
  }, [graph, info, externals, filters, narrowed, narrow, t]);
  const places = useBoxPlaces((me?.active_tenant?.member_id ?? "") + (narrow ? ".narrow" : ""), boxes);
  const cards = useMemo(() => cardPositions(places.boxes), [places.boxes]);
  const corners = useMemo<Pos[]>(
    () => places.boxes.flatMap((b) => [b, { x: b.x + b.w, y: b.y + b.h }].map(({ x, y }) => ({ x, y }))),
    [places.boxes],
  );

  const hit = useMemo(() => {
    if (!tracing || !selected) return null;
    const starts =
      byID.get(selected)?.type === "logical_asset"
        ? [...members.entries()].filter(([, l]) => l.some((m) => m.id === selected)).map(([id]) => id)
        : [selected];
    return affected(adj, starts, externals);
  }, [tracing, selected, byID, members, adj, externals]);

  const place = useCallback(
    (id: string): Pos | null => {
      const card = cards.get(id);
      if (card) return { x: card.x + CARD_W / 2, y: card.y + CARD_H / 2 };
      const box = places.boxes.find((b) => b.id === id);
      return box ? { x: box.x + box.w / 2, y: box.y + box.h / 2 } : null;
    },
    [cards, places.boxes],
  );
  const vp = useViewport({
    onTap: (id) => {
      const target = id?.startsWith(BOX) ? id.slice(BOX.length) : id;
      // I riquadri che non sono asset (in comune, esterni) non hanno niente da raccontare: valgono come sfondo.
      choose(target && (cards.has(target) || byID.has(target)) ? target : null);
    },
    canDrag: (id) => id.startsWith(BOX),
    onDrag: (id, p, phase) => places.move(id.slice(BOX.length), p, phase === "end"),
  });
  const { view, svgRef, center, fit } = vp;
  /** Sceglie un elemento e sposta la vista solo se è fuori dallo schermo o illeggibile. */
  const choose = useCallback(
    (id: string | null) => {
      setSelected(id);
      const p = id ? place(id) : null;
      const r = svgRef.current?.getBoundingClientRect();
      if (!p || !r) return;
      const v = view.current;
      const x = p.x * v.k + v.x;
      const y = p.y * v.k + v.y;
      // Da molto lontano le schede sono rettangoli vuoti: ci si avvicina a quella scelta.
      if (v.k < UNREADABLE || x < 40 || y < 40 || x > r.width - 40 || y > r.height - 40) center(p, 0.75);
    },
    [place, svgRef, view, center],
  );

  // La vista si adatta quando si apre, quando cambiano i filtri e quando si va a tutto schermo; non mentre si trascina.
  const signature = boxes.map((b) => `${b.id}:${b.apps.length}`).join("|") + full + narrow;
  // Su uno schermo stretto si parte dai primi riquadri, leggibili, e si scorre: tutti insieme sarebbero illeggibili.
  const start = narrow ? corners.slice(0, 4) : corners;
  const lastFit = useRef({ signature: "", view: view.current });
  const latest = useRef({ start, signature });
  useLayoutEffect(() => {
    latest.current = { start, signature };
  });
  const refit = useCallback(() => {
    fit(latest.current.start, 1.1);
    lastFit.current = { signature: latest.current.signature, view: view.current };
  }, [fit, view]);
  useEffect(() => {
    if (lastFit.current.signature !== signature && corners.length > 0) refit();
  }, [signature, corners, refit]);
  // Se la tela cambia misura e nessuno ha ancora spostato la vista, il disegno si riadatta da solo.
  useEffect(() => {
    if (!svgRef.current) return;
    const observer = new ResizeObserver(() => lastFit.current.view === view.current && refit());
    observer.observe(svgRef.current);
    return () => observer.disconnect();
  }, [svgRef, view, refit]);
  useEffect(() => {
    const f = focus?.toLowerCase();
    const n = f && graph.nodes.find((x) => x.key.toLowerCase() === f || x.id === f || x.code?.toLowerCase() === f);
    if (!n) return;
    setSelected(n.id);
    // Di un fermo contano gli effetti, che possono essere lontani: si resta sulla mappa intera.
    const p = stop ? null : place(n.id);
    if (p) center(p, 0.9);
    // Solo all'arrivo con il parametro: dopo la vista è di chi guarda.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [focus]);
  // Sul telefono la descrizione sta sotto la mappa: scelto un elemento si vedono tutte e due.
  const stage = useRef<HTMLDivElement>(null);
  useEffect(() => {
    if (narrow && selected) stage.current?.scrollIntoView({ block: "start", behavior: "smooth" });
  }, [narrow, selected]);
  useEffect(() => {
    if (!full) return;
    const key = (e: KeyboardEvent) => e.key === "Escape" && setFull(false);
    document.addEventListener("keydown", key);
    return () => document.removeEventListener("keydown", key);
  }, [full]);

  const find = (text: string) => {
    const q = text.trim().toLowerCase();
    const known = graph.nodes.filter((n) => n.type === "application" || n.type === "logical_asset");
    const n =
      known.find((x) => [x.name, x.key, x.code ?? ""].some((v) => v.toLowerCase() === q)) ??
      known.find((x) => x.name.toLowerCase().includes(q));
    const x = externals.find((e) => e.name.toLowerCase().includes(q));
    const id = n?.id ?? (x ? externalId(x.id) : null);
    if (!id) return false;
    // Un filtro può nasconderla: chi la cerca per nome la vuole vedere.
    if (!place(id)) setFilters(NO_FILTERS);
    choose(id);
    return true;
  };

  const drawn = [...cards.keys()].filter((id) => byID.has(id));
  const crowded = drawn.length > CROWDED_ABOVE;
  return (
    <div className={full ? "fixed inset-0 z-50 flex flex-col bg-bg" : "flex min-w-0 flex-col"} data-testid="landscape">
      <LandscapeToolbar
        graph={graph}
        tone={tone}
        setTone={setTone}
        filters={filters}
        setFilters={setFilters}
        continuityOn={continuityOn}
        hasExternals={externals.length > 0}
        onFind={find}
        more={<MapActions vp={vp} cards={cards} drawn={drawn} onTidy={places.moved ? places.reset : undefined} />}
      />
      {crowded && links.length > 0 && (
        <p className="m-0 px-4 pb-2 text-[12.5px] text-muted md:px-7" data-testid="map-crowded">
          {t("ea.landscape.crowded", { apps: drawn.length })}
        </p>
      )}
      <ErrorNote error={about.error ?? (filters.continuity ? cont.error : null)} />
      <div
        ref={stage}
        className={`flex min-w-0 scroll-mt-16 flex-col border-t border-hair lg:flex-row ${full ? "min-h-0 flex-1" : "lg:h-[max(420px,calc(100vh-250px))]"}`}
      >
        <div
          className={`relative min-w-0 shrink-0 lg:h-full lg:flex-1 lg:shrink lg:min-h-0 ${selected ? "h-[44vh] min-h-[280px]" : "h-[60vh] min-h-[340px]"}`}
        >
          {narrowed && drawn.length === 0 && (
            <NothingShown text={t("ea.landscape.noneShown")} onClear={() => setFilters(NO_FILTERS)} />
          )}
          <svg
            ref={vp.svgRef}
            className="absolute inset-x-0 top-14 block h-[calc(100%-5.75rem)] w-full cursor-grab lg:top-0 lg:h-full touch-none bg-field/40 font-sans select-none active:cursor-grabbing"
            role="group"
            aria-label={t("ea.landscape.label", { apps: drawn.length, links: links.length })}
            {...vp.bind}
          >
            <g ref={vp.gRef}>
              <BoxLayer boxes={places.boxes} selected={selected} hit={hit} onPick={choose} />
              <LinkLayer
                links={links}
                positions={cards}
                selected={selected}
                hit={hit}
                continuity={filters.continuity ? cont.data : undefined}
                crowded={crowded}
              />
              <CardLayer
                boxes={places.boxes}
                positions={cards}
                info={info}
                tone={tone}
                selected={selected}
                hit={hit}
                continuity={filters.continuity ? cont.data : undefined}
                onPick={choose}
              />
            </g>
          </svg>
          <Zoom vp={vp} onFit={() => fit(corners, 1.1)} full={full} setFull={setFull} />
          <Legend tone={tone} />
        </div>
        {selected && (byID.has(selected) || cards.has(selected)) && (
          <LandscapePanel
            id={selected}
            graph={graph}
            byID={byID}
            info={info}
            members={members}
            externals={externals}
            adj={adj}
            hit={hit}
            onTrace={setTracing}
            onPick={choose}
            onClose={() => choose(null)}
          />
        )}
      </div>
      {!full && drawn.length > 0 && links.length === 0 && (
        <p className="m-0 border-t border-hair px-4 py-2 text-[12.5px] text-muted md:px-7" data-testid="mappa-un-tipo">
          {t("ea.order.mappa.noLink")}{" "}
          <Link to="/architecture/dependencies" className="text-accent underline">
            {t("ea.order.mappa.goToDependencies")}
          </Link>
        </p>
      )}
      {!full && filters.continuity && (
        <p className="m-0 border-t border-hair px-4 py-2 text-[12.5px] text-muted md:px-7">
          {t("continuity.map.legend")}
        </p>
      )}
    </div>
  );
}
