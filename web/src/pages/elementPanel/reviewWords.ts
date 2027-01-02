// Le valutazioni del percorso in parole: le stesse frasi in tabella, nella fase e nell'elenco delle modifiche.
import type { Definition } from "../../api";
import { tr } from "../../i18n/core.ts";
import { clean, describeCondition, type ValueNames } from "../processEditor/model.ts";
import { eventPhrase, parseEvent } from "../processEditor/rulePhrases.ts";
import { capital, listed, type Panel } from "./context.ts";
import {
  openedTypes,
  openingsBefore,
  openingsOf,
  perItem,
  reviewChanges,
  sameOpenings,
  type Opening,
  type ReviewState,
} from "./reviews.ts";

type Words = Pick<Panel, "names" | "refs" | "meta">;

/** I nomi dei dati di cui parla «per quali»: dell'elemento, o di ogni applicazione e impatto che tocca. */
function namesFor(p: Words, scope: ReviewState["scope"]): { facts?: Record<string, string>; values?: ValueNames } {
  return perItem(scope) ? (p.refs.reached?.[scope] ?? {}) : p.names;
}

export function forWhich(p: Words, x: ReviewState, o: Opening): string {
  const n = namesFor(p, x.scope);
  return o.when ? capital(describeCondition(o.when, n.facts, n.values)) : tr(`elementPanel.reviews.all.${x.scope}`);
}

export function whenOpens(t: typeof tr, p: Words, moment: string): string {
  if (moment === "declared") return t("elementPanel.reviews.moment.declared");
  const ev = parseEvent(moment);
  if (ev.kind === "create") return t("elementPanel.reviews.moment.create");
  if (ev.kind === "enter") return t("elementPanel.reviews.moment.enter", { phase: ev.phase });
  if (ev.kind === "change")
    return t("elementPanel.reviews.moment.change", {
      name: p.names.fields?.find((f) => f.key === ev.field)?.name ?? ev.field,
    });
  if (ev.kind === "review" && ev.review !== "*")
    return t("elementPanel.reviews.moment.after", {
      name: p.refs.reviewTypes.find((x) => x.key === ev.review)?.name ?? ev.review,
    });
  return capital(eventPhrase(t, moment, p.names));
}

const roleName = (p: Words, k: string) => p.meta.roles.find((r) => r.key === k)?.name ?? k;
/** Chi la compila: il primo ruolo che ha una persona, altrimenti il successivo. */
export const compilers = (p: Words, x: ReviewState) =>
  capital(
    listed(
      x.owner_roles.map((k) => roleName(p, k)),
      true,
    ),
  );

/** Chi si avvisa, oltre a chi deve farlo, e dopo quanti giorni. */
export function lateWords(p: Words, x: ReviewState): string {
  const who = [
    ...(x.escalation_days ? [tr("elementPanel.reviews.late.lead")] : []),
    ...(x.watch_days ? x.watch_roles.map((k) => roleName(p, k)) : []),
  ];
  if (!who.length) return tr("elementPanel.reviews.late.onlyWho");
  return tr("elementPanel.reviews.late.also", {
    who: listed(who),
    count: Math.max(x.escalation_days, x.watch_days),
  });
}

/** Tutta la valutazione in una frase: si rilegge mentre la si cambia. */
export function reviewSentence(t: typeof tr, p: Words, x: ReviewState, openings: Opening[], phase: string): string {
  if (!openings.length) return t("elementPanel.reviews.sentence.off");
  return [
    ...openings.map((o) =>
      t("elementPanel.reviews.sentence.opens", {
        when: whenOpens(t, p, o.moment),
        who: o.when
          ? t("elementPanel.reviews.sentence.onlyIf", { condition: lower(forWhich(p, x, o)) })
          : lower(t(`elementPanel.reviews.sentence.all.${x.scope}`)),
      }),
    ),
    x.compile_days
      ? t("elementPanel.reviews.sentence.compile", { who: compilers(p, x), count: x.compile_days })
      : t("elementPanel.reviews.sentence.compileFree", { who: compilers(p, x) }),
    t("elementPanel.reviews.sentence.answer", {
      who: x.unit || t("elementPanel.reviews.noUnit"),
      count: x.sla_days,
    }),
    x.mandatory && phase
      ? t("elementPanel.reviews.sentence.stops", { phase })
      : t("elementPanel.reviews.sentence.optional"),
  ].join(" ");
}

const lower = (s: string) => s.charAt(0).toLowerCase() + s.slice(1);

/** La definizione senza le regole che la scheda «Valutazioni» racconta a parole sue. */
export function withoutReviews(p: Panel, d: Definition): Definition {
  const told = (ref?: string) => p.s.reviews.some((x) => x.key === ref);
  const rules = (d.rules ?? [])
    .map((r) => ({ ...r, actions: r.actions.filter((a) => a.kind !== "open_review" || !told(a.ref)) }))
    .filter((r, i) => r.actions.length > 0 || !d.rules![i].actions.length);
  return clean({ ...d, rules });
}

/** Le modifiche alle valutazioni, una riga per valutazione e per cosa cambiata. */
export function describeReviews(p: Panel): string[] {
  const keys = new Set([...openedTypes(p.base.def), ...openedTypes(p.s.def)]);
  const changed = reviewChanges(p.base.reviews, p.s.reviews);
  return p.s.reviews.flatMap((x) => {
    const each = perItem(x.scope);
    const now = openingsOf(p.s.def, x.key, each);
    const before = openingsBefore(p.s, p.base, x.key, each);
    const out: string[] = [];
    if (keys.has(x.key) && !sameOpenings(now, before)) {
      if (!now.length) return [tr("elementPanel.reviews.diff.off", { name: x.name })];
      const cases = now.map((o) => `${lower(forWhich(p, x, o))}, ${lower(whenOpens(tr, p, o.moment))}`).join("; ");
      out.push(
        tr(before.length ? "elementPanel.reviews.diff.opens" : "elementPanel.reviews.diff.added", {
          name: x.name,
          cases,
        }),
      );
    }
    const c = changed.find((y) => y.key === x.key);
    if (!c) return out;
    const parts = [
      c.owner_roles && tr("elementPanel.reviews.diff.compiler", { who: lower(compilers(p, x)) }),
      c.compile_days !== undefined &&
        (c.compile_days
          ? tr("elementPanel.reviews.toCompile", { count: c.compile_days })
          : tr("elementPanel.reviews.toCompileFree")),
      c.unit_id && tr("elementPanel.reviews.diff.unit", { who: x.unit }),
      c.sla_days && tr("elementPanel.reviews.toAnswer", { count: c.sla_days }),
      c.mandatory !== undefined &&
        tr(c.mandatory ? "elementPanel.reviews.diff.mandatory" : "elementPanel.reviews.diff.optional"),
      (c.escalation_days !== undefined || c.watch_days !== undefined || c.watch_roles) && lower(lateWords(p, x)),
    ].filter(Boolean);
    return [...out, tr("elementPanel.reviews.diff.settings", { name: x.name, parts: parts.join(", ") })];
  });
}
