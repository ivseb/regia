// Le frasi con cui si legge un'applicazione: che cosa fare, entro quando, da dove ci si arriva.
import { tr } from "../../i18n/core";
import { environmentName } from "../../components/environments";
import { giorno } from "../devsecops/parts";
import { firstFix, onlyOutside, type Group } from "../../lib/fleet";
import type { Fix } from "../../api/reachApi";
import type { FleetApp } from "../../api/fleetApi";
import { names } from "../reach/parts";

export function fixText(f: Fix): string {
  if (!f.package) return tr("fleet.fix.code", { text: f.text });
  return f.to
    ? tr("fleet.fix.update", { package: f.package, version: f.to })
    : tr("fleet.fix.none", { package: f.package });
}

/** Che cosa fare, in una frase. */
export function whatText(a: FleetApp): string {
  // Guardando un ambiente solo: i controlli ci sono, ma non per la versione che gira lì.
  if (a.when === "never" && a.checked_at) return tr("fleet.what.version");
  if (a.when === "never") return tr(a.development ? "fleet.what.noBuild" : "fleet.what.never");
  const f = firstFix(a);
  return f ? fixText(f) : tr("fleet.what.fine");
}

/** Che cosa si ottiene, e se il problema è solo fuori dalla produzione. */
export function gainText(a: FleetApp): string {
  const f = firstFix(a);
  if (a.when === "never") return tr(a.checked_at ? "fleet.what.versionWhy" : "fleet.what.neverWhy");
  if (!f) return "";
  const outside = onlyOutside(a);
  return [
    f.kev && tr("fleet.gain.attacked"),
    tr("fleet.gain.closes", { count: f.closes }),
    a.fixes.length > 1 && tr("fleet.gain.others", { count: a.fixes.length - 1 }),
    outside.length > 0 && tr("fleet.gain.only", { list: names(outside.map(environmentName)) }),
  ]
    .filter(Boolean)
    .join(" ");
}

export const DAY = 86_400_000;
export const daysTo = (iso: string, now: string): number =>
  Math.round((Date.parse(iso.slice(0, 10)) - Date.parse(now.slice(0, 10))) / DAY);

/** La scadenza in due righe: la parola e quanto manca. */
export function dueText(a: FleetApp, now: string): [string, string] {
  if (a.when === "never" || a.when === "fine" || a.when === "before")
    return [tr(`fleet.due.${a.when}`), tr(`fleet.due.${a.when}Note`)];
  if (!a.due_at) return [tr("fleet.due.none"), tr("fleet.due.noneNote")];
  const n = daysTo(a.due_at, now);
  if (a.when === "late") return [giorno(a.due_at), tr("fleet.due.lateBy", { count: Math.max(1, -n) })];
  return [
    giorno(a.due_at),
    n <= 0 ? tr("fleet.due.today") : n === 1 ? tr("fleet.due.tomorrow") : tr("fleet.due.in", { count: n }),
  ];
}

export function zoneText(a: FleetApp): string {
  if (a.zone === "reached" && a.via.length) return tr("fleet.z1.via", { name: a.via[0] });
  return tr(`fleet.z1.${a.zone}`);
}

export const assetText = (a: FleetApp): string => a.assets.map((x) => x.title).join(", ");

/** «7 applicazioni, 2 aperte a Internet». */
export function sizeText(g: Group): string {
  const open = g.items.filter((a) => a.zone === "internet").length;
  const all = tr("fleet.n.apps", { count: g.items.length });
  return open && g.id !== "internet" ? tr("fleet.n.open", { all, count: open }) : all;
}

/** Area e asset in una riga; ciò che manca non si scrive. */
export const joined = (...parts: string[]): string => parts.filter(Boolean).join(" · ");
