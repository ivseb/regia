// Le regole di lettura di «Azioni»: richieste, rischi, conferme ed esecuzioni diventano un elenco solo, diviso per ciò che
// serve adesso. A che punto è una richiesta lo dice il server (internal/modules/devsecops/posture/actions.go).
import type { Action, Actions, DecidedRisk, Run } from "../api/actionsApi";
import type { App, Ask, Closure, Waiver } from "../api/postureApi";
import { matches } from "./posture.ts";
import { searchText } from "../routeSearch.ts";

export const TURNS = ["you", "late", "check", "going", "closed"] as const;
export type Turn = (typeof TURNS)[number];

export type Entry = { id: string; app: App; turn: Turn; byYou: boolean; due: string; at: string } & (
  | { kind: "ask"; ask: Action }
  | { kind: "waiver"; waiver: Waiver }
  | { kind: "closure"; closure: Closure }
  | { kind: "decided"; decided: DecidedRisk }
  | { kind: "run"; run: Run }
);
export type ActionsSearch = { q?: string; area?: string; by?: "me" };

export const validateActions = (s: Record<string, unknown>): ActionsSearch => ({
  q: searchText(s.q),
  area: searchText(s.area),
  by: s.by === "me" ? "me" : undefined,
});

function askTurn(a: Action): Turn {
  if (a.state === "closed") return "closed";
  if (a.yours) return "you";
  if (a.late) return "late";
  return a.waits === "check" ? "check" : "going";
}
const running = (r: Run) => r.status === "checking" || r.status === "running";

export function entries(o: Actions): Entry[] {
  return [
    ...o.asks.map((a): Entry => ({
      kind: "ask",
      id: a.id,
      app: a.application,
      turn: askTurn(a),
      byYou: a.by_you,
      due: a.due,
      at: a.closed_at ?? a.asked_at ?? "",
      ask: a,
    })),
    ...o.waivers.map((w): Entry => ({
      kind: "waiver",
      id: w.id,
      app: w.application,
      turn: w.can_decide ? "you" : "going",
      byYou: w.by_you,
      due: "",
      at: w.requested_at,
      waiver: w,
    })),
    ...o.closures.flatMap((c): Entry[] =>
      c.applications.length === 0
        ? []
        : [
            {
              kind: "closure",
              id: c.id,
              app: c.applications[0],
              turn: c.can_decide ? "you" : "going",
              byYou: c.by_you,
              due: "",
              at: c.at,
              closure: c,
            },
          ],
    ),
    ...o.decided.map((x): Entry => ({
      kind: "decided",
      id: x.id,
      app: x.application,
      turn: "closed",
      byYou: x.by_you,
      due: "",
      at: x.decided_at ?? x.requested_at,
      decided: x,
    })),
    ...o.runs.map((r): Entry => ({
      kind: "run",
      id: r.id,
      app: r.application,
      turn: running(r) ? "going" : "closed",
      byYou: r.by_you,
      due: "",
      at: r.finished_at ?? r.at,
      run: r,
    })),
  ];
}

/** Le applicazioni che la voce riguarda: una dichiarazione può valere per più di una. */
const appsOf = (e: Entry): App[] => (e.kind === "closure" ? e.closure.applications : [e.app]);

const about = (e: Entry): string[] => {
  switch (e.kind) {
    case "ask":
      return e.ask.fixes.map((f) => f.package);
    case "waiver":
      return [e.waiver.key, ...e.waiver.packages];
    case "closure":
      return [e.closure.problem, e.closure.package];
    case "decided":
      return [e.decided.key, ...e.decided.packages];
    case "run":
      return [e.run.package];
  }
};
const words = (e: Entry): string =>
  [...appsOf(e).flatMap((a) => [a.title, a.key, a.area, a.team, a.lead]), ...about(e)].join(" ");

export const chosen = (list: Entry[], s: ActionsSearch): Entry[] =>
  list.filter(
    (e) =>
      (!s.q || matches(words(e), s.q)) &&
      (!s.area || appsOf(e).some((a) => a.area_id === s.area)) &&
      (s.by !== "me" || e.byYou),
  );

/** Prima ciò che scade prima, poi ciò che aspetta da più tempo; fra le chiuse, prima l'ultima. */
export const byTurn = (list: Entry[]): { turn: Turn; items: Entry[] }[] =>
  TURNS.map((turn) => ({
    turn,
    items: list
      .filter((e) => e.turn === turn)
      .sort((a, b) =>
        turn === "closed"
          ? b.at.localeCompare(a.at)
          : (a.due || "9").localeCompare(b.due || "9") || a.at.localeCompare(b.at),
      ),
  })).filter((g) => g.items.length > 0);

export const actionAreas = (list: Entry[]): { id: string; name: string }[] =>
  [
    ...new Map(
      list
        .flatMap(appsOf)
        .filter((a) => a.area_id)
        .map((a) => [a.area_id, a.area]),
    ),
  ]
    .map(([id, name]) => ({ id, name }))
    .sort((a, b) => a.name.localeCompare(b.name));

/** Le correzioni e i controlli si chiudono con una verifica; le altre sono domande, e si chiudono quando la risposta è letta. */
export const isFix = (a: Pick<Ask, "kind">): boolean => a.kind !== "release" && a.kind !== "waiver";
export const targetOf = (a: Action): string =>
  (a.kind === "release" ? a.deployment_id : a.kind === "waiver" ? a.exception_id : "") || a.application.id;

/** Il passo raggiunto, da 1; `of` sono tutti. */
export function progress(a: Action): { step: number; of: number } {
  if (!isFix(a)) return { step: a.state === "closed" ? 3 : a.state === "answered" ? 2 : 1, of: 3 };
  if (a.state === "closed") return { step: 4, of: 4 };
  if (a.state === "done" || a.state === "unconfirmed") return { step: 3, of: 4 };
  return { step: a.state === "sent" ? 1 : 2, of: 4 };
}
