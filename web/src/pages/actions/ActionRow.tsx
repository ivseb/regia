// Una riga di «Azioni»: entro quando, che cosa e su quale applicazione, a che punto è con ciò che si può fare adesso, e i
// passi fatti. È la stessa nella pagina, nella scheda di un'applicazione e in «Le mie applicazioni».
import { Link } from "@tanstack/react-router";
import { useT } from "../../i18n/react";
import type { Key } from "../../i18n/core";
import { isFix, progress, type Entry } from "../../lib/actions";
import type { Closure, Waiver } from "../../api/postureApi";
import type { Decisions } from "../posture/useDecisions";
import { AskSteps } from "./AskSteps";
import { askSaid, entryFrom, entryNow, entryTitle, entryWhen } from "./words";

export type Openers = { onWaiver: (w: Waiver) => void; onClosure: (c: Closure) => void };
type Props = Openers & { e: Entry; now: string; d: Decisions; secures: boolean; admin: boolean; named?: boolean };

const FIX: Key[] = ["actions.s.sent", "actions.s.taken", "actions.s.done", "actions.s.checked"];
const QUESTION: Key[] = ["actions.s.sent", "actions.s.answered", "actions.s.read"];
const DECISION: Key[] = ["actions.s.asked", "actions.s.decided"];
const RUN: Key[] = ["actions.s.started", "actions.s.finished"];

function steps(e: Entry): { labels: Key[]; at: number } {
  if (e.kind === "ask") return { labels: isFix(e.ask) ? FIX : QUESTION, at: progress(e.ask).step };
  return { labels: e.kind === "run" ? RUN : DECISION, at: e.turn === "closed" ? 2 : 1 };
}

function Bar({ e }: { e: Entry }) {
  const t = useT();
  const { labels, at } = steps(e);
  const failed = e.kind === "run" && e.turn === "closed" && e.run.status !== "succeeded";
  const tone = failed ? "border-danger" : e.turn === "closed" ? "border-ok" : "border-accent";
  // Accettato, ritirato: non è passata dagli ultimi passi, quindi non si segnano come fatti.
  const skipped = e.kind === "ask" && isFix(e.ask) && e.turn === "closed" && e.ask.outcome !== "checked";
  if (skipped) return null;
  return (
    <ol className="m-0 flex list-none gap-1 p-0" aria-label={t("actions.s.label", { step: t(labels[at - 1]) })}>
      {labels.map((k, i) => (
        <li
          key={k}
          aria-current={i === at - 1 ? "step" : undefined}
          className={`min-w-0 flex-1 border-t-4 pt-1 text-[12px] leading-tight ${i < at ? tone : "border-hair text-muted"} ${i === at - 1 ? "font-bold" : ""}`}
        >
          {t(k)}
        </li>
      ))}
    </ol>
  );
}

export function ActionRow({ e, now, d, secures, admin, named = true, onWaiver, onClosure }: Props) {
  const t = useT();
  const [when, note, hot] = entryWhen(e, now);
  const said = e.kind === "ask" ? askSaid(e.ask) : [];
  const mark = d.marks[e.id];
  const open =
    e.kind === "waiver" ? () => onWaiver(e.waiver) : e.kind === "closure" ? () => onClosure(e.closure) : null;
  const decides = e.turn === "you";
  return (
    <li
      data-testid={`action-${e.id}`}
      className="grid grid-cols-1 gap-x-6 gap-y-2 border-t border-hair py-4 first:border-t-0 md:grid-cols-[7.5rem_minmax(0,1.2fr)_minmax(0,1.5fr)] xl:grid-cols-[7.5rem_minmax(0,1.2fr)_minmax(0,1.5fr)_minmax(16rem,1.1fr)]"
    >
      <span className={hot ? "text-danger" : ""}>
        <b>{when}</b> <span className={`text-[12.5px] md:block ${hot ? "" : "text-muted"}`}>{note}</span>
      </span>
      <span className="min-w-0 [overflow-wrap:anywhere]">
        <b className="block">{entryTitle(e)}</b>
        {named && (
          <span className="block text-[13px]">
            <Link to="/devsecops/applications/$key" params={{ key: e.app.key }} className="font-semibold">
              {e.app.title}
            </Link>
            {e.app.area && <span className="text-muted">{` · ${e.app.area}`}</span>}
          </span>
        )}
        <span className="block text-[12.5px] text-muted">{entryFrom(e)}</span>
      </span>
      <div className="flex min-w-0 flex-col gap-2 [overflow-wrap:anywhere]">
        <span>{entryNow(e)}</span>
        {said.map((x) => (
          <span key={x} className="text-[13.5px]">
            «{x}»
          </span>
        ))}
        {mark ? (
          <span className="font-semibold text-ok">{mark}</span>
        ) : e.kind === "ask" ? (
          <AskSteps a={e.ask} d={d} secures={secures} admin={admin} />
        ) : open ? (
          <button type="button" className={`btn self-start ${decides ? "btn-primary" : ""}`} onClick={open}>
            {t(decides ? "posture.a.decide" : "actions.b.see")}
          </button>
        ) : (
          e.kind === "run" &&
          /^https?:\/\//.test(e.run.url) && (
            <a href={e.run.url} target="_blank" rel="noreferrer" className="self-start">
              {t("vulnerabilities.op.open_execution")}
            </a>
          )
        )}
      </div>
      <div className="min-w-0 md:col-start-2 md:col-end-4 xl:col-auto">
        <Bar e={e} />
      </div>
    </li>
  );
}
