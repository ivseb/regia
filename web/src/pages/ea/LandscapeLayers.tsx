// Il disegno della mappa: riquadri, frecce e schede. Il dettaglio dei testi segue lo zoom con il solo stile
// (data-lod sull'svg, canvas.tsx): da lontano i riquadri, poi i nomi, poi chi ne risponde e le tecnologie.
import { memo } from "react";
import type { GraphNode, LandscapeApp } from "../../api/eaApi";
import type { ContinuityGraph } from "../../api/continuityApi";
import { tr } from "../../i18n/core";
import { incoherentPairs, nodeContinuityLabel } from "../continuity/MapOverlay";
import { short, type Pos } from "./graphModel";
import { CARD_H, CARD_W, link, wrapName, type MapLink, type PlacedBox } from "./landscapeModel";
import { answersText, toneFill, type Tone } from "./landscapeTone";

/** Prefisso dell'identificativo dei riquadri sulla tela: li distingue dalle schede. */
export const BOX = "box:";

const enter = (run: () => void) => (e: React.KeyboardEvent) => {
  if (e.key !== "Enter" && e.key !== " ") return;
  e.preventDefault();
  run();
};

export const BoxLayer = memo(function BoxLayer({
  boxes,
  selected,
  hit,
  onPick,
}: {
  boxes: PlacedBox[];
  selected: string | null;
  /** Gli elementi toccati dal fermo in esame. */
  hit: Map<string, number> | null;
  onPick: (id: string) => void;
}) {
  return (
    <g>
      {boxes.map((b) => {
        const asset = b.kind === "asset";
        const title = short(b.name, Math.max(16, Math.floor(b.w / 10)));
        // Da lontano il titolo cresce per restare leggibile, ma non esce dal riquadro.
        const largest = Math.min(40, (b.w - 28) / (title.length * 0.58));
        const stroke = hit?.has(b.id) ? "stroke-danger" : selected === b.id ? "stroke-accent" : "stroke-edge";
        return (
          <g
            key={b.id}
            data-id={BOX + b.id}
            data-pos={`${b.x},${b.y}`}
            data-testid="map-box"
            role={asset ? "button" : undefined}
            tabIndex={asset ? 0 : undefined}
            aria-label={asset ? tr("ea.landscape.boxLabel", { name: b.name, count: b.apps.length }) : undefined}
            onKeyDown={asset ? enter(() => onPick(b.id)) : undefined}
            className="cursor-move"
          >
            <rect
              x={b.x}
              y={b.y}
              width={b.w}
              height={b.h}
              rx={10}
              className={`${asset ? "fill-sel/60" : "fill-side/40"} ${stroke}`}
              strokeWidth={selected === b.id || hit?.has(b.id) ? 2.5 : 1.2}
              strokeDasharray={b.kind === "external" ? "6 5" : undefined}
            />
            <text
              x={b.x + 16}
              y={b.y + 30}
              className="fill-fg font-bold"
              style={{ fontSize: `clamp(${Math.min(16, largest)}px, calc(13px / var(--k, 1)), ${largest}px)` }}
            >
              {title}
            </text>
          </g>
        );
      })}
    </g>
  );
});

export const LinkLayer = memo(function LinkLayer({
  links,
  positions,
  selected,
  hit,
  continuity,
  crowded,
}: {
  links: MapLink[];
  positions: Map<string, Pos>;
  selected: string | null;
  hit: Map<string, number> | null;
  continuity?: ContinuityGraph;
  /** Con molte schede restano le sole frecce in evidenza. */
  crowded: boolean;
}) {
  const slow = incoherentPairs(continuity);
  const paths = new Map<string, string[]>();
  for (const l of links) {
    const a = positions.get(l.source);
    const b = positions.get(l.target);
    if (!a || !b) continue;
    const near = selected === l.source || selected === l.target;
    const tone =
      hit?.has(l.source) && hit.has(l.target)
        ? "danger"
        : slow.has(`${l.source}|${l.target}`)
          ? "danger"
          : near
            ? "accent"
            : hit || (selected && positions.has(selected))
              ? "faint"
              : "plain";
    if (crowded && (tone === "faint" || tone === "plain")) continue;
    const key = `${tone}|${l.external ? "ext" : ""}`;
    const list = paths.get(key);
    if (list) list.push(link(a, b));
    else paths.set(key, [link(a, b)]);
  }
  const look: Record<string, string> = {
    danger: "stroke-danger",
    accent: "stroke-accent",
    plain: "stroke-muted opacity-60",
    faint: "stroke-muted opacity-20",
  };
  // Le frecce in evidenza si disegnano per ultime, sopra le altre.
  const order = ["faint", "plain", "accent", "danger"];
  return (
    <g className="pointer-events-none">
      <defs>
        {order.map((t) => (
          <marker
            key={t}
            id={`map-arrow-${t}`}
            viewBox="0 0 8 8"
            refX="7"
            refY="4"
            markerWidth="7"
            markerHeight="7"
            orient="auto"
          >
            <path
              d="M0,0L8,4L0,8z"
              className={t === "danger" ? "fill-danger" : t === "accent" ? "fill-accent" : "fill-muted"}
            />
          </marker>
        ))}
      </defs>
      {[...paths.entries()]
        .sort((a, b) => order.indexOf(a[0].split("|")[0]) - order.indexOf(b[0].split("|")[0]))
        .map(([key, list]) => {
          const [tone, ext] = key.split("|");
          return list.map((d, i) => (
            <path
              key={`${key}${i}`}
              d={d}
              className={`fill-none ${look[tone]}`}
              strokeWidth={tone === "danger" || tone === "accent" ? 2.2 : 1.3}
              strokeDasharray={ext ? "5 4" : undefined}
              markerEnd={`url(#map-arrow-${tone})`}
            />
          ));
        })}
    </g>
  );
});

type CardProps = {
  boxes: PlacedBox[];
  positions: Map<string, Pos>;
  info: Map<string, LandscapeApp>;
  tone: Tone;
  selected: string | null;
  hit: Map<string, number> | null;
  continuity?: ContinuityGraph;
  onPick: (id: string) => void;
};

export const CardLayer = memo(function CardLayer({ boxes, positions, ...p }: CardProps) {
  return (
    <g>
      {boxes.flatMap((b) =>
        b.apps.map((n) => {
          const at = positions.get(n.id);
          return at ? <Card key={n.id} n={n} at={at} {...p} /> : null;
        }),
      )}
    </g>
  );
});

function Card({
  n,
  at,
  info,
  tone,
  selected,
  hit,
  continuity,
  onPick,
}: Omit<CardProps, "boxes" | "positions"> & { n: GraphNode; at: Pos }) {
  const about = info.get(n.id);
  const lines = wrapName(n.name);
  const external = n.type === "external";
  const who = external ? "" : answersText(n, about);
  const c = continuity?.nodes[n.id];
  const rto = nodeContinuityLabel(c);
  const late = c?.rto_declared != null && c.rto_required != null && c.rto_declared > c.rto_required;
  const techs = (about?.technologies ?? []).map((t) => t.name).join(", ");
  const touched = hit?.has(n.id);
  const stroke = touched ? "stroke-danger" : selected === n.id ? "stroke-accent" : "stroke-edge";
  const line = 20 + lines.length * 15;
  return (
    <g
      data-id={n.id}
      data-testid="map-card"
      role="button"
      tabIndex={0}
      aria-label={external ? tr("ea.landscape.externalLabel", { name: n.name }) : `${n.name}. ${who}`}
      aria-pressed={selected === n.id}
      onKeyDown={enter(() => onPick(n.id))}
      className={`cursor-pointer ${hit && !touched ? "opacity-35" : ""}`}
      transform={`translate(${at.x} ${at.y})`}
    >
      <rect
        width={CARD_W}
        height={CARD_H}
        rx={6}
        className={`fill-bg ${stroke}`}
        strokeWidth={touched || selected === n.id ? 2.5 : 1}
        strokeDasharray={external ? "5 4" : undefined}
      />
      {!external && <rect x={0} y={0} width={6} height={CARD_H} rx={3} className={toneFill(n, about, tone)} />}
      <g className="lod-name">
        {lines.map((l, i) => (
          <text key={i} x={16} y={20 + i * 15} className="fill-fg text-[13px] font-semibold">
            {l}
          </text>
        ))}
      </g>
      {rto ? (
        <text x={16} y={line} className={`text-[11px] ${late ? "fill-danger font-bold" : "fill-muted"}`}>
          {short(rto, 34)}
        </text>
      ) : (
        who && (
          <text x={16} y={line} className="lod-who fill-muted text-[11px]">
            {short(who, 30)}
          </text>
        )
      )}
      {techs && (
        <text x={16} y={line + 14} className="lod-tech fill-muted text-[10.5px]">
          {short(techs, 32)}
        </text>
      )}
    </g>
  );
}
