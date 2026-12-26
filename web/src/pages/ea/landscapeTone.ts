// I colori della mappa a riquadri: ogni modo risponde a una domanda e porta con sé la legenda.
import type { GraphNode, LandscapeApp } from "../../api/eaApi";
import { tr, type Key } from "../../i18n/core";
import { LEGENDS, nodeFill } from "./canvas";
import { whoAnswers } from "./landscapeModel";

export const TONES = ["criticality", "support", "exposure", "owner", "time"] as const;
export type Tone = (typeof TONES)[number];

/** Chi ne risponde, da leggere: un nome, oppure il team quando nessuno in particolare è indicato. */
export function answersText(n: GraphNode, info: LandscapeApp | undefined): string {
  const who = whoAnswers(n, info);
  if (!who) return tr("ea.landscape.owner.missing");
  return who === n.team ? tr("ea.landscape.owner.team", { name: who }) : who;
}

export const toneName = (t: Tone) => tr(`ea.landscape.tone.${t}` as Key);

const EXPOSURE_FILL: Record<string, string> = {
  internet: "fill-danger",
  restricted: "fill-flag",
  internal: "fill-ok",
  isolated: "fill-ok",
};

export function toneFill(n: GraphNode, info: LandscapeApp | undefined, tone: Tone): string {
  if (n.type === "external") return "fill-hair";
  if (tone === "exposure") return EXPOSURE_FILL[info?.exposure ?? ""] ?? "fill-hair";
  if (tone === "owner") return whoAnswers(n, info) ? "fill-ok" : "fill-flag";
  return nodeFill(n, tone);
}

export function toneLegend(tone: Tone): [string, string][] {
  if (tone === "exposure")
    return [
      ["fill-danger", tr("ea.landscape.exposure.internet")],
      ["fill-flag", tr("ea.landscape.exposure.restricted")],
      ["fill-ok", tr("ea.landscape.exposure.internal")],
      ["fill-hair", tr("ea.landscape.exposure.unknown")],
    ];
  if (tone === "owner")
    return [
      ["fill-ok", tr("ea.landscape.owner.known")],
      ["fill-flag", tr("ea.landscape.owner.missing")],
    ];
  return LEGENDS[tone];
}
