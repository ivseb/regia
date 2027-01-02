// Le frasi del governo dei progetti. Il server manda codici e numeri; qui diventano righe da leggere. I nomi delle persone
// arrivano soltanto per un ritardo, quindi compaiono solo lì.
import type {
  Counts,
  FollowedPath,
  OverseenProject,
  Overview,
  Reason,
  Skip,
  Step,
  Wait,
  Whose,
} from "../../api/oversightApi";
import { lookup } from "../../i18n/core.ts";
import { fmtDate } from "../../i18n/format.ts";
import type { useT } from "../../i18n/react";

export type T = ReturnType<typeof useT>;

/** «3 dicembre»: il giorno senza l'anno, perché si parla di lavori in corso. */
export const shortDay = (iso: string) => fmtDate(iso, { day: "numeric", month: "long" });
export const days = (t: T, n = 0) => (n ? t("projects.oversight.days", { count: n }) : t("projects.oversight.sameDay"));

/** Il team o il ruolo che deve muoversi, senza nomi di persone. */
export function team(t: T, w: Whose): string {
  if (w.coordinator) return t("projects.oversight.coordinator");
  return w.who || t("projects.oversight.assignee");
}

/** Dentro una frase: il team e, se ci sono, le persone. */
function whose(t: T, w: Whose): string {
  const people = (w.people ?? []).join(", ");
  const who = w.coordinator ? t("projects.oversight.coordinatorInline") : (w.who ?? "");
  if (who && people) return t("projects.oversight.whoWith", { who, people });
  return who || people || t("projects.oversight.assigneeInline");
}

const since = (t: T, x: { days?: number; limit?: number }) =>
  t(x.limit ? "projects.oversight.sinceLimit" : "projects.oversight.since", {
    days: days(t, x.days),
    limit: x.limit ?? 0,
  });

export function reasonText(t: T, r: Reason): string {
  if (r.code.startsWith("signal_")) {
    const code = r.code.slice("signal_".length);
    return `${lookup(`projects.overview.reason.${code}`) ?? code}.`;
  }
  const what = r.what ?? "";
  switch (r.code) {
    case "wait_review":
      return t("projects.oversight.reason.review", {
        what,
        who: r.who || t("projects.oversight.assigneeInline"),
        since: since(t, r),
      });
    case "wait_compile":
      return t("projects.oversight.reason.compile", { what, since: since(t, r) });
    case "wait_approval":
      return t("projects.oversight.reason.approval", { what, since: since(t, r) });
    case "wait_passage":
      return t("projects.oversight.reason.passage", {
        what,
        who: r.who || t("projects.oversight.coordinatorInline"),
        since: since(t, r),
      });
    case "phase_over":
      return t("projects.oversight.reason.phaseOver", { what, days: days(t, r.days) });
    case "started_open":
      return t("projects.oversight.reason.startedOpen", { what });
    case "review_negative":
      return t("projects.oversight.reason.negative", { what });
    case "report_late":
      return t("projects.oversight.reason.report", { days: days(t, r.days) });
    case "documents_missing":
      return t("projects.oversight.reason.documents", { count: r.count ?? 0 });
    case "roles_missing":
      return t("projects.oversight.reason.roles", { count: r.count ?? 0, what });
  }
  return r.code;
}

export function stepName(t: T, s: Step): string {
  const name = (() => {
    switch (s.kind) {
      case "phase":
        return t("projects.oversight.step.phase");
      case "plan_gate":
        return t("projects.oversight.step.planGate", { what: s.what });
      case "document":
        return t("projects.oversight.step.document", { what: s.what });
      case "report":
        return lookup(`projects.oversight.step.report.${s.what}`) ?? t("projects.oversight.step.report");
      case "role":
        return t("projects.oversight.step.role", { what: s.what });
      default:
        return s.what;
    }
  })();
  return s.part && s.kind !== "document" ? `${name} · ${s.part}` : name;
}

const answered = (s: Step) => s.kind === "review" || s.kind === "approval" || s.kind === "plan_gate";

/** Com'è andato il passo, o a che punto è. */
export function stepNote(t: T, s: Step): string {
  const stay = { days: days(t, s.days), limit: s.limit ?? 0 };
  switch (s.status) {
    case "on_time":
      return s.kind === "phase" ? t("projects.oversight.note.stayed", stay) : t("projects.oversight.note.onTime");
    case "late":
      return s.kind === "phase"
        ? t("projects.oversight.note.stayed", stay)
        : t("projects.oversight.note.late", { days: days(t, s.late) });
    case "skipped":
      return skipNote(t, s);
    case "missed":
      return missedNote(t, s);
    default:
      return openNote(t, s);
  }
}

function skipNote(t: T, s: Step): string {
  const head = s.date
    ? t(s.who ? "projects.oversight.note.skippedBy" : "projects.oversight.note.skippedOn", {
        date: shortDay(s.date),
        who: s.who ?? "",
      })
    : t("projects.oversight.note.skipped");
  return `${head} ${s.reason ? `«${s.reason}»` : t("projects.oversight.noReason")}`;
}

function missedNote(t: T, s: Step): string {
  if (answered(s)) return t("projects.oversight.note.waits", { who: whose(t, s), since: since(t, s) });
  switch (s.kind) {
    case "phase":
      return t("projects.oversight.note.here", { days: days(t, s.days), limit: s.limit ?? 0 });
    case "report":
      return t("projects.oversight.note.report", { days: days(t, s.late) });
    case "document":
      return t("projects.oversight.note.document");
    case "role":
      return t("projects.oversight.note.role");
    default:
      return t("projects.oversight.note.missed");
  }
}

function openNote(t: T, s: Step): string {
  if (s.kind === "phase") return t("projects.oversight.note.here", { days: days(t, s.days), limit: s.limit ?? 0 });
  if (s.kind === "document") return t("projects.oversight.note.documentOpen");
  if (!answered(s) || (!s.who && !s.coordinator)) return t("projects.oversight.note.open");
  return `${t("projects.oversight.note.turn", { who: whose(t, { who: s.who, coordinator: s.coordinator }) })}${left(t, s, "; ")}`;
}

/** Quanto manca al termine; vuoto se un termine non c'è. */
function left(t: T, x: { days?: number; limit?: number }, before = ""): string {
  if (!x.limit) return "";
  const n = x.limit - (x.days ?? 0);
  return before + (n > 0 ? t("projects.oversight.left", { days: days(t, n) }) : t("projects.oversight.today"));
}

export function termText(t: T, w: Wait): string {
  return w.late > 0 ? t("projects.oversight.over", { days: days(t, w.late) }) : left(t, w);
}

export function waitText(t: T, w: Wait): string {
  const name = t(`projects.oversight.wait.${w.kind}`, { what: w.what });
  return w.part ? `${name} · ${w.part}` : name;
}

/** Che cosa non va avanti finché manca: il passaggio di fase, il progetto intero, o niente che si sappia dire. */
export function holdsText(t: T, w: Wait): string {
  if (w.kind === "passage") return t("projects.oversight.holdsProject");
  return w.holds ? t("projects.oversight.holds", { phase: w.holds }) : "–";
}

export function nextText(t: T, n: OverseenProject["next"]): string {
  if (!n) return t("projects.oversight.next.none");
  return t(`projects.oversight.next.${n.kind}`, { what: n.what, date: n.date ? shortDay(n.date) : "" });
}

/** L'azione d'ufficio, con la frase del registro. I codici di un campo finiscono con la sua chiave: basta la prima parte. */
function byAdmin(t: T, action: string): string {
  for (let code = action; code; code = code.slice(0, Math.max(0, code.lastIndexOf(".")))) {
    const phrase = lookup(`byAdmin.azione.${code}`);
    if (phrase) return t("projects.oversight.skip.byAdmin", { what: phrase });
    const label = lookup(`settings.audit.action.${code}`);
    if (label) return t("projects.oversight.skip.byAdminLabel", { what: label });
  }
  return t("projects.oversight.skip.byAdmin", { what: lookup("byAdmin.azione.generic") ?? "" });
}

export function skipText(t: T, s: Skip): string {
  switch (s.kind) {
    case "passage":
      return t("projects.oversight.skip.passage", { what: s.what });
    case "waiver":
      return t("projects.oversight.skip.waiver", { what: s.what });
    default:
      return byAdmin(t, s.what);
  }
}

/** Che cosa era aperto, o su quale elemento è intervenuto chi amministra, se non è il progetto stesso. */
export function skipDetail(t: T, s: Skip, project: string): string {
  const what = s.detail.filter((x) => x && x !== project).join("; ");
  if (!what) return "";
  return s.kind === "passage" ? t("projects.oversight.skip.open", { what }) : what;
}

/** I conti di un progetto in una frase: nei tempi sempre, il resto solo se c'è. */
export function countsText(t: T, c: Counts): string {
  if (!c.due) return t("projects.oversight.counts.none");
  const bits = [t("projects.oversight.counts.onTime", { count: c.on_time })];
  if (c.late) bits.push(t("projects.oversight.counts.late", { count: c.late }));
  if (c.skipped) bits.push(t("projects.oversight.counts.skipped", { count: c.skipped }));
  if (c.missed) bits.push(t("projects.oversight.counts.missed", { count: c.missed }));
  return `${t("projects.oversight.counts.due", { count: c.due })}: ${bits.join(", ")}.`;
}

export function groupName(t: T, g: FollowedPath["groups"][number]): string {
  if (g.kind !== "phase") return t(`projects.oversight.group.${g.kind}`);
  return g.current ? t("projects.oversight.group.now", { name: g.name }) : g.name;
}

/** La riga sotto il titolo: quanti progetti, quanti da guardare e che cosa è cambiato dall'ultima riunione. */
export function summaryText(t: T, projects: OverseenProject[], sinceIso: string | null): string {
  if (!projects.length) return t("projects.oversight.summary.filtered");
  const n = (f: (p: OverseenProject) => boolean) => projects.filter(f).length;
  const bad = n((p) => p.state !== "ok");
  const parts = [t("projects.oversight.summary.open", { count: projects.length })];
  if (bad) {
    const bits = (["stalled", "at_risk", "watch"] as const)
      .map((k) => [k, n((p) => p.state === k)] as const)
      .filter(([, x]) => x > 0)
      .map(([k, x]) => t(`projects.oversight.summary.${k}`, { count: x }));
    parts.push(t("projects.oversight.summary.attention", { count: bad, detail: bits.join(", ") }));
  } else parts.push(t("projects.oversight.summary.allGood"));
  if (sinceIso) {
    const moved = (["new", "worse", "recovered"] as const)
      .map((k) => [k, n((p) => p.change === k)] as const)
      .filter(([, x]) => x > 0)
      .map(([k, x]) => t(`projects.oversight.summary.change.${k}`, { count: x }));
    parts.push(
      moved.length
        ? t("projects.oversight.summary.since", { date: shortDay(sinceIso), detail: moved.join(", ") })
        : t("projects.oversight.summary.same", { date: shortDay(sinceIso) }),
    );
  }
  return parts.join(" ");
}

/** `scope` dice quali filtri sono scelti: quando cambia, gli elenchi tornano alla prima pagina. */
export type Narrowed = Overview & { scope: string };

/** La pagina ristretta a chi coordina e al reparto scelti. */
export function narrow(o: Overview, pm: string, unit: string): Narrowed {
  const projects = o.projects.filter(
    (p) => (!pm || p.coordinators.some((x) => x.id === pm)) && (!unit || p.departments.some((x) => x.id === unit)),
  );
  const ids = new Set(projects.map((p) => p.id));
  const mine = <X extends { project_id: string }>(list: X[]) => list.filter((x) => ids.has(x.project_id));
  return {
    ...o,
    projects,
    waits: mine(o.waits),
    skips: mine(o.skips),
    missing: mine(o.missing),
    scope: JSON.stringify([pm, unit]),
  };
}

/** Le persone o i reparti presenti nei progetti, una volta sola e in ordine alfabetico. */
export function options(projects: OverseenProject[], pick: (p: OverseenProject) => { id: string; name: string }[]) {
  const all = new Map(projects.flatMap(pick).map((x) => [x.id, x.name]));
  return [...all].map(([id, name]) => ({ id, name })).sort((a, b) => a.name.localeCompare(b.name));
}
