// Le voci di ogni riga della sintesi: di quale applicazione si parla, che cosa succede, chi ne risponde e che cosa si
// può fare subito.
import type { ReactNode } from "react";
import { Link } from "@tanstack/react-router";
import { useT } from "../../i18n/react";
import { tr, type Key } from "../../i18n/core";
import { Tag } from "../../components/adminUi";
import { environmentName } from "../../components/environments";
import { giorno } from "../devsecops/parts";
import {
  expiryAction,
  askState,
  missing,
  postureApi,
  responsible,
  type App,
  type Ask,
  type AskKind,
  type Closure,
  type Control,
  type Coverage,
  type Exploited,
  type Install,
  type Silent,
  type Waiver,
} from "./model";
import type { Decisions } from "./useDecisions";

export function AppMeta({ a }: { a: App }) {
  const t = useT();
  const who = responsible(a);
  return (
    <span className="text-[12.5px] text-muted">
      {[a.area, a.supplier || t("posture.inHouse"), who ? t("posture.lead", { name: who }) : t("posture.nobody")]
        .filter(Boolean)
        .join(" · ")}
    </span>
  );
}

/** Che cosa è stato chiesto e che cosa è stato risposto; niente se non si è chiesto niente. */
export function AskNote({ ask }: { ask: Ask | null }) {
  const t = useT();
  // Una richiesta finita non dice più niente di ciò che c'è da fare adesso.
  if (!ask || (!ask.answered_at && !ask.asked_at) || (ask.closed_at && ask.outcome !== "seen")) return null;
  if (!ask.answered_at && !ask.closed_at && (ask.taken_at || ask.done_at))
    return (
      <span className="text-muted">
        {ask.done_at
          ? t("posture.d.done", { date: giorno(ask.done_at) })
          : ask.found_at
            ? t("posture.d.back", { date: giorno(ask.found_at) })
            : t("posture.d.taken", { name: ask.taken_by, date: giorno(ask.taken_at) })}
      </span>
    );
  const text = ask.answered_at
    ? t("posture.d.answer", { name: ask.answered_by, date: giorno(ask.answered_at), answer: ask.answer })
    : t(ask.reminded_at ? "posture.d.reminded" : "posture.d.asked", { date: giorno(ask.reminded_at ?? ask.asked_at) });
  return <span className={ask.answered_at ? "" : "text-muted"}>{text}</span>;
}

/** Una voce: a sinistra che cosa succede, a destra i pulsanti (o ciò che si è appena fatto). */
export function Row({
  a,
  title,
  mark,
  actions,
  children,
}: {
  a?: App;
  title?: ReactNode;
  mark?: string;
  actions?: ReactNode;
  children: ReactNode;
}) {
  const t = useT();
  return (
    <li className="flex flex-col gap-2 border-b border-hair py-3 last:border-b-0 md:flex-row md:items-start md:gap-6">
      <div className="flex min-w-0 flex-1 flex-col gap-1">
        <div className="flex flex-wrap items-center gap-x-2 gap-y-1">
          {a ? (
            <Link to="/devsecops/applications/$key" params={{ key: a.key }} className="font-semibold">
              {a.title}
            </Link>
          ) : (
            <span className="font-semibold">{title}</span>
          )}
          {a?.exposed && <Tag>{t("posture.exposed")}</Tag>}
        </div>
        {children}
        {a && <AppMeta a={a} />}
      </div>
      <div className="flex shrink-0 flex-wrap items-center gap-2 empty:hidden">
        {mark ? <span className="font-semibold text-ok">{mark}</span> : actions}
      </div>
    </li>
  );
}

/** Il pulsante che scrive a chi risponde; la stessa domanda si ripete al massimo una volta al giorno. */
function AskButton({
  d,
  kind,
  target,
  a,
  ask,
  label,
}: {
  d: Decisions;
  kind: AskKind;
  target: string;
  a: App;
  ask: Ask | null;
  label: Key;
}) {
  const t = useT();
  const state = askState(ask);
  if (!responsible(a) || state === "wait") return null;
  return (
    <button type="button" className="btn" onClick={() => d.ask(kind, target, responsible(a))}>
      {t(state === "again" ? "posture.a.remind" : label)}
    </button>
  );
}

type Common = { d: Decisions; secures: boolean };

export function ExploitedRow({
  x,
  waivers,
  onWaiver,
  d,
  secures,
}: Common & { x: Exploited; waivers: Waiver[]; onWaiver: (w: Waiver) => void }) {
  const t = useT();
  const first = x.problems[0];
  const w = waivers.find((v) => v.pending && x.problems.some((p) => p.waiver === v.id));
  const due = x.due_at
    ? t(x.late ? "posture.i.late" : "posture.i.due", { date: giorno(x.due_at) })
    : t("posture.i.noDue");
  return (
    <Row
      a={x.application}
      mark={d.marks[x.application.id] ?? (w && d.marks[w.id])}
      actions={
        w ? (
          <button type="button" className={`btn ${w.can_decide ? "btn-primary" : ""}`} onClick={() => onWaiver(w)}>
            {t(w.can_decide ? "posture.a.decide" : "posture.a.view")}
          </button>
        ) : (
          secures && (
            <AskButton
              d={d}
              kind="exploited"
              target={x.application.id}
              a={x.application}
              ask={x.ask}
              label="posture.a.remind"
            />
          )
        )
      }
    >
      <span>
        <span className={x.late ? "font-semibold text-danger" : ""}>{due}</span>{" "}
        {first.fixed_in ? t("posture.i.fix", { version: first.fixed_in }) : t("posture.i.noFix")}{" "}
        {x.problems.some((p) => p.ransomware) && (
          <strong className="font-semibold">{t("posture.i.ransomware")} </strong>
        )}
        {w && t("posture.i.asksWaiver")}
      </span>
      <span className="text-[13px] [overflow-wrap:anywhere] text-muted">
        {first.package ? t("posture.i.problem", { cve: first.cve, package: first.package }) : first.cve}
        {x.problems.length > 1 && `, ${t("posture.i.more", { count: x.problems.length - 1 })}`}
      </span>
      <AskNote ask={x.ask} />
    </Row>
  );
}

export function InstallRow({ x, d, secures }: Common & { x: Install }) {
  const t = useT();
  const why = (x.reasons ?? [])
    .filter((r) => r.status === "fail")
    .map((r) => r.message || r.label || "")
    .filter(Boolean);
  return (
    <Row
      a={x.application}
      mark={d.marks[x.id]}
      actions={
        secures && (
          <>
            <AskButton d={d} kind="release" target={x.id} a={x.application} ask={x.ask} label="posture.a.explain" />
            <button
              type="button"
              className="btn btn-quiet"
              onClick={() => d.act(x.id, t("posture.d.seen"), () => postureApi.seen(x.id, ""))}
            >
              {t("posture.a.seen")}
            </button>
          </>
        )
      }
    >
      <span>
        {t(x.asked ? "posture.i.despite" : "posture.i.neverAsked", {
          service: x.service || x.application.title,
          version: x.version,
          env: environmentName(x.environment),
          date: giorno(x.at),
        })}
      </span>
      {why.length > 0 && (
        <span className="text-[13px] text-muted">{t("posture.i.because", { reasons: why.join("; ") })}</span>
      )}
      <AskNote ask={x.ask} />
    </Row>
  );
}

export function requestText(w: Waiver): string {
  const p = { name: w.requested_by, date: giorno(w.until), reason: w.reason };
  return tr(w.requested_by ? "posture.i.request" : "posture.i.requestAnon", p);
}

/** Che cosa si può fare di un rischio accettato che sta per scadere. */
export function expiryNote(w: Waiver): string {
  if (w.renewing) return tr("posture.i.renewing");
  if (w.renew_from) return tr("posture.i.renewFrom", { date: giorno(w.renew_from) });
  if (w.max_renewals !== null && w.renewals >= w.max_renewals) return tr("posture.i.noRenew");
  return "";
}

export function WaiverRow({ w, d, onWaiver }: { w: Waiver; d: Decisions; onWaiver: (w: Waiver) => void }) {
  const t = useT();
  const act = w.pending ? w.can_decide : w.can_renew || w.can_revoke;
  return (
    <Row
      a={w.application}
      mark={d.marks[w.id]}
      actions={
        (w.pending || act) && (
          <button
            type="button"
            className={`btn ${w.pending && w.can_decide ? "btn-primary" : ""}`}
            onClick={() => onWaiver(w)}
          >
            {t(!w.pending ? expiryAction(w) : w.can_decide ? "posture.a.decide" : "posture.a.view")}
          </button>
        )
      }
    >
      <span className="[overflow-wrap:anywhere]">
        {w.pending
          ? requestText(w)
          : t(w.days_left < 0 ? "posture.i.expired" : "posture.i.expires", { date: giorno(w.until) })}
        {!w.pending && <> {expiryNote(w)}</>}
      </span>
      {w.lost_protection && (
        <strong className="font-semibold text-flag">{t("posture.i.lost", { name: w.lost_protection })}</strong>
      )}
      {w.newly_exploited && <strong className="font-semibold text-flag">{t("posture.i.newlyExploited")}</strong>}
      {w.pending && !w.can_decide && w.waiting.length > 0 && (
        <span className="text-muted">{t("posture.i.waits", { names: w.waiting.join(", ") })}</span>
      )}
      <AskNote ask={w.ask} />
    </Row>
  );
}

/** Un problema dichiarato non contare: chi l'ha detto, dove, e la risposta della seconda persona. */
export function ClosureRow({ c, d, onOpen }: { c: Closure; d: Decisions; onOpen: (c: Closure) => void }) {
  const t = useT();
  const [first, ...others] = c.applications;
  return (
    <Row
      a={first}
      mark={d.marks[c.id]}
      actions={
        c.can_decide && (
          <button type="button" className="btn btn-primary" onClick={() => onOpen(c)}>
            {t("posture.a.decide")}
          </button>
        )
      }
    >
      <span className="[overflow-wrap:anywhere]">
        {t(`posture.i.closure.${c.kind}`, { name: c.author || t("posture.k.someone") })}{" "}
        {others.length > 0 && t("posture.i.closureMore", { count: others.length })}
      </span>
      <span className="text-[13px] [overflow-wrap:anywhere] text-muted">
        {c.package ? t("posture.i.problem", { cve: c.problem, package: c.package }) : c.problem}
      </span>
      {!c.can_decide && <span className="text-muted">{t("posture.i.closureWaits")}</span>}
    </Row>
  );
}

/** Una frase per ogni controllo che manca o è vecchio. */
export function controlText(c: Control): string {
  const k = c.status === "never" || !c.at ? "never" : "stale";
  const text = tr(`posture.c.${c.kind}.${k}` as Key, { date: giorno(c.at) });
  if (c.kind === "test") return c.booked ? `${text} ${tr("posture.c.test.booked")}` : text;
  const rest = c.services.length - 3;
  const names = c.services.slice(0, 3).join(", ") + (rest > 0 ? ` ${tr("posture.i.others", { count: rest })}` : "");
  return c.services.length ? `${text} ${tr("posture.c.some", { count: c.services.length, names })}` : text;
}

export function CoverageRow({ x, d, secures }: Common & { x: Coverage }) {
  return (
    <Row
      a={x.application}
      mark={d.marks[x.application.id]}
      actions={
        secures && (
          <AskButton
            d={d}
            kind="control"
            target={x.application.id}
            a={x.application}
            ask={x.ask}
            label="posture.a.control"
          />
        )
      }
    >
      {missing(x).map((c) => (
        <span key={c.kind}>{controlText(c)}</span>
      ))}
      <AskNote ask={x.ask} />
    </Row>
  );
}

/** Le applicazioni la cui pipeline ha smesso: quali, si vede nei collegamenti. */
export function StoppedRow({ count }: { count: number }) {
  const t = useT();
  return (
    <Row
      title={t("posture.i.stopped", { count })}
      actions={
        <Link to="/settings/links" search={{ state: "stopped" }} className="btn no-underline">
          {t("posture.i.stoppedSee")}
        </Link>
      }
    >
      <span>{t("posture.i.stoppedWhy")}</span>
    </Row>
  );
}

export function SilentRow({ x }: { x: Silent }) {
  const t = useT();
  return (
    <Row
      title={x.name}
      actions={
        <Link to="/settings/links" className="btn no-underline">
          {t("posture.i.openLinks")}
        </Link>
      }
    >
      <span>
        {x.at ? t("posture.i.silentAt", { date: giorno(x.at) }) : t("posture.i.silentNever")}{" "}
        {x.failed && t("posture.i.silentFailed")}
      </span>
    </Row>
  );
}
