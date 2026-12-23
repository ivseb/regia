// Le frasi con cui si legge un servizio esterno: che cosa fa, che dati vede, chi lo usa, a che punto è la richiesta.
import { tr } from "../../i18n/core";
import type { External } from "../../api/externalsApi";
import { asking, openGaps, retirement } from "../../lib/externals";
import { giorno, quando } from "../devsecops/parts";
import { names } from "../reach/parts";

export const wayText = (x: External): string => tr(`externals.way.${x.way || "unknown"}`);
export const gapsText = (x: External): string =>
  openGaps(x)
    .map((g) => tr(`externals.gap.${g}`))
    .join(" ");

/** «Vede: dati di persone (nome, email). Li tiene nell'Unione europea.» */
export function dataText(x: External): string {
  if (!x.data_level) return tr("externals.data.unknown");
  const what = tr(`externals.data.${x.data_level}`);
  const people = x.data_level === "personal" || x.data_level === "sensitive";
  return [
    x.data ? tr("externals.data.with", { what, list: x.data }) : what,
    people && x.region && tr(`externals.region.${x.region}`),
  ]
    .filter(Boolean)
    .join(". ");
}

export function usedText(x: External): string {
  const parts = [
    x.uses.filter((u) => u.declared || u.found).length > 0 &&
      names(x.uses.filter((u) => u.declared || u.found).map((u) => u.title)),
    x.people,
    x.loose.length > 0 && tr("externals.used.loose", { count: x.loose.length }),
    x.hidden && tr("externals.used.hidden"),
  ].filter(Boolean);
  return parts.length ? parts.join("; ") : tr("externals.used.none");
}

/** Che fine ha fatto la richiesta, o la decisione di toglierlo. */
export function followText(x: External): string {
  if (asking(x) && x.ask)
    return tr(x.ask.to_you ? "externals.ask.you" : "externals.ask.waits", {
      to: x.ask.to,
      by: x.ask.by,
      day: quando(x.ask.at),
    });
  if (x.state === "retired") {
    const how = retirement(x);
    return tr(`externals.retired.${how}`, { day: giorno(how === "checked" ? x.gone_at : x.status?.at) });
  }
  if (x.ask?.settled_at) return tr("externals.ask.settled", { to: x.ask.to, day: quando(x.ask.settled_at) });
  return "";
}

export function agreementText(x: External): string {
  const a = x.agreement;
  const until = a.until ? tr("externals.deal.until", { day: giorno(a.until) }) : "";
  if (!a.kind) return tr("externals.deal.unknown");
  return [tr(`externals.deal.${a.kind}`), a.ref, until].filter(Boolean).join(", ");
}
