// Le frasi con cui si legge un'azione: che cosa è stato chiesto, a che punto è, entro quando.
import { tr, type Key } from "../../i18n/core";
import { environmentName } from "../../components/environments";
import { responsible } from "../../lib/posture";
import { giorno } from "../devsecops/parts";
import { daysTo } from "../../lib/fleet";
import { fixText } from "../fleet/words";
import { names } from "../reach/parts";
import type { Action, Run } from "../../api/actionsApi";
import { isFix, type Entry } from "../../lib/actions";

export function askTitle(a: Action): string {
  if (a.kind === "release") return tr("actions.t.release", { version: a.about });
  if (a.kind === "waiver") return tr("actions.t.waiver", { key: a.about });
  if (a.kind === "control") return tr("actions.t.control");
  const [first, ...rest] = a.fixes;
  if (!first) return tr("actions.t.fix");
  return rest.length ? tr("actions.t.more", { first: fixText(first), count: rest.length }) : fixText(first);
}

function runTitle(r: Run): string {
  const what = tr(`vulnerabilities.op.tipo.${r.kind}` as Key);
  return r.package ? `${what}: ${r.package}` : what;
}

export function entryTitle(e: Entry): string {
  switch (e.kind) {
    case "ask":
      return askTitle(e.ask);
    case "waiver":
      return e.waiver.packages.length
        ? tr("actions.t.risk", { list: names(e.waiver.packages) })
        : tr("actions.t.riskPlain");
    case "decided":
      return e.decided.packages.length
        ? tr("actions.t.risk", { list: names(e.decided.packages) })
        : tr("actions.t.riskPlain");
    case "closure":
      return tr("actions.t.closure", { what: e.closure.package || e.closure.problem });
    case "run":
      return runTitle(e.run);
  }
}

/** Chi l'ha chiesta, quando e a chi. */
export function entryFrom(e: Entry): string {
  switch (e.kind) {
    case "ask": {
      const date = giorno(e.ask.asked_at);
      const to = responsible(e.app);
      const key = e.ask.by_you ? "actions.from.you" : e.ask.asked_by ? "actions.from.other" : "actions.from.regia";
      return tr(to ? key : (`${key}Nobody` as Key), { name: e.ask.asked_by, date, to });
    }
    case "waiver":
      return by(e.waiver.requested_by, e.waiver.requested_at, false);
    case "decided":
      return by(e.decided.requested_by, e.decided.requested_at, e.decided.by_you);
    case "closure":
      return by(e.closure.author, e.closure.at, false);
    case "run":
      return by(e.run.requested_by, e.run.at, e.run.by_you);
  }
}
function by(name: string, at: string, you: boolean): string {
  if (you) return tr("actions.from.youPlain", { date: giorno(at) });
  return name ? tr("actions.from.otherPlain", { name, date: giorno(at) }) : giorno(at);
}

const places = (list: string[]) => names(list.map(environmentName));

function left(a: Action): string {
  if (a.total === 0 || a.left === 0) return "";
  const where = a.where.length ? tr("actions.n.where", { list: places(a.where) }) : "";
  if (a.left === a.total) return where;
  return [tr("actions.n.left", { count: a.left, total: a.total }), where].filter(Boolean).join(" ");
}

/** La stessa cosa detta a chi deve farla. */
function askNowYou(a: Action): string {
  switch (a.state) {
    case "sent":
      return [tr(isFix(a) ? "actions.n.sentYou" : "actions.n.askedYou"), left(a)].filter(Boolean).join(" ");
    case "taken":
      return [tr("actions.n.takenYou", { date: giorno(a.taken_at) }), left(a)].filter(Boolean).join(" ");
    case "back":
      return [tr("actions.n.backYou", { date: giorno(a.found_at) }), left(a)].filter(Boolean).join(" ");
    case "time":
      return tr("actions.n.timeYou", { date: giorno(a.wanted) });
    case "done":
      return a.kind === "control" ? "" : tr("actions.n.doneYou", { date: giorno(a.done_at) });
    default:
      return "";
  }
}

/** A che punto è una richiesta, in una o due frasi. */
export function askNow(a: Action): string {
  const you = a.owns ? askNowYou(a) : "";
  if (you) return you;
  const name = responsible(a.application) || tr("actions.n.team");
  switch (a.state) {
    case "sent":
      return [
        a.reminded_at && tr("actions.n.reminded", { date: giorno(a.reminded_at) }),
        tr("actions.n.sent", { name }),
        left(a),
      ]
        .filter(Boolean)
        .join(" ");
    case "taken":
      return [tr("actions.n.taken", { name: a.taken_by || name, date: giorno(a.taken_at) }), left(a)]
        .filter(Boolean)
        .join(" ");
    case "back":
      return a.found_where.length
        ? tr("actions.n.back", { date: giorno(a.found_at), list: places(a.found_where) })
        : tr("actions.n.backPlain", { date: giorno(a.found_at) });
    case "time":
      return tr("actions.n.time", { name: a.taken_by || name, date: giorno(a.wanted) });
    case "answered":
      return tr("actions.n.answered", { name: a.answered_by, date: giorno(a.answered_at) });
    case "done":
      return [
        tr(a.kind === "control" ? "actions.n.doneControl" : "actions.n.done", {
          name: a.done_by || name,
          date: giorno(a.done_at),
        }),
        left(a),
      ]
        .filter(Boolean)
        .join(" ");
    case "unconfirmed":
      return tr("actions.n.unconfirmed", { name: a.done_by || name, date: giorno(a.done_at) });
    case "closed":
      return tr(`actions.n.${a.outcome || "seen"}`, { date: giorno(a.closed_at), name: a.closed_by });
  }
}

/** Ciò che è stato detto per ultimo, tra virgolette. */
export function askSaid(a: Action): string[] {
  if (a.state === "closed") return [a.close_note].filter(Boolean);
  if (a.state === "answered") return [a.answer].filter(Boolean);
  if (a.state === "sent") return [a.message].filter(Boolean);
  return [a.said, a.state === "time" ? "" : a.reply].filter(Boolean);
}

export function entryNow(e: Entry): string {
  switch (e.kind) {
    case "ask":
      return askNow(e.ask);
    case "waiver":
      return e.waiver.can_decide
        ? tr("actions.n.riskYou", { date: giorno(e.waiver.until) })
        : e.waiver.waiting.length
          ? tr("actions.n.riskWaits", { date: giorno(e.waiver.until), names: e.waiver.waiting.join(", ") })
          : tr("actions.n.risk", { date: giorno(e.waiver.until) });
    case "decided":
      return tr(e.decided.accepted ? "actions.n.riskYes" : "actions.n.riskNo", {
        date: giorno(e.decided.decided_at),
        until: giorno(e.decided.until),
      });
    case "closure":
      return tr(e.closure.can_decide ? "actions.n.closureYou" : "actions.n.closureWaits");
    case "run":
      return tr(`actions.n.run.${e.run.status}`, { where: e.run.service });
  }
}

/** La prima colonna: la data e quanto manca, o quando è finita. */
export function entryWhen(e: Entry, now: string): [string, string, boolean] {
  if (e.turn === "closed") {
    const failed = e.kind === "run" && e.run.status !== "succeeded";
    return [tr(failed ? "actions.w.failed" : "actions.w.closed"), giorno(e.at), failed];
  }
  if (!e.due) return [tr("actions.w.none"), tr("actions.w.since", { date: giorno(e.at) }), false];
  const n = daysTo(e.due, now);
  if (n < 0) return [giorno(e.due), tr("fleet.due.lateBy", { count: -n }), true];
  return [
    giorno(e.due),
    n === 0 ? tr("fleet.due.today") : n === 1 ? tr("fleet.due.tomorrow") : tr("fleet.due.in", { count: n }),
    false,
  ];
}
