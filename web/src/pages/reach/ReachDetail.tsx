// Un'applicazione a rischio, per chi deve decidere: perché conta, che cosa ha davanti, che cosa va corretto. Da qui si
// chiede la correzione, si dice che una protezione ferma un problema e ci si fa consigliare.
import { useState } from "react";
import { Link } from "@tanstack/react-router";
import { Tag } from "../../components/adminUi";
import { environmentName } from "../../components/environments";
import { Dialog } from "../../components/work-ui";
import { useT } from "../../i18n/react";
import { askState, responsible } from "../../lib/posture";
import { leadsTo, stoppable } from "../../lib/reach";
import type { ReachApp, ReachProblem } from "../../api/reachApi";
import { AskNote } from "../posture/items";
import type { Decisions } from "../posture/useDecisions";
import { Advice } from "./Advice";
import { StopForm } from "./StopForm";
import { DueText } from "./ReachMap";
import { names, PriorityTag, whyText } from "./parts";

type Props = { a: ReachApp; d: Decisions; secures: boolean; onClose: () => void };

export function ReachDetail({ a, d, secures, onClose }: Props) {
  const t = useT();
  return (
    <Dialog wide title={a.application.title} onClose={onClose}>
      <p className="m-0">
        <PriorityTag p={a.priority} /> {whyText(a, 9)} <DueText a={a} />
      </p>
      <Facts a={a} />
      <section className="flex flex-col gap-1" aria-label={t("reach.d.problems", { count: a.grave })}>
        <h3 className="m-0 text-[15px] font-bold">{t("reach.d.problems", { count: a.grave })}</h3>
        <ul className="m-0 list-none p-0">
          {a.problems.map((p) => (
            <ProblemRow key={`${p.cve}${p.package}`} a={a} p={p} secures={secures} />
          ))}
        </ul>
        {a.grave > a.problems.length && (
          <span className="text-muted">{t("reach.d.first", { n: a.problems.length })}</span>
        )}
      </section>
      <Advice application={a.application.id} />
      <div className="flex flex-wrap items-center gap-2 border-t border-hair pt-3">
        {secures && <AskFix a={a} d={d} />}
        <Link
          to="/devsecops/vulnerabilities"
          search={{ view: "list", app: a.application.id }}
          className="btn no-underline"
        >
          {t("reach.d.all")}
        </Link>
      </div>
      <AskNote ask={a.ask} />
    </Dialog>
  );
}

export function AskFix({ a, d }: { a: ReachApp; d: Decisions }) {
  const t = useT();
  const who = responsible(a.application);
  if (d.marks[a.application.id]) return <span className="font-semibold text-ok">{t("reach.d.asked")}</span>;
  if (!who) return <span className="basis-full text-muted">{t("reach.d.nobody")}</span>;
  const state = askState(a.ask);
  if (state === "wait") return null;
  return (
    <button type="button" className="btn btn-primary" onClick={() => d.ask("reach", a.application.id, who)}>
      {state === "again" ? t("posture.a.remind") : t("reach.d.askTo", { name: who })}
    </button>
  );
}

function Facts({ a }: { a: ReachApp }) {
  const t = useT();
  const leads = leadsTo(a);
  const outside = a.reach === "internet" || a.reach === "restricted";
  const lines = [
    a.platforms.length ? t("reach.d.where", { list: names(a.platforms) }) : t("reach.d.noWhere"),
    a.environments.length > 0 && t("reach.d.env", { list: names(a.environments.map(environmentName)) }),
    a.via.length > 0 && t("reach.d.via", { list: names(a.via) }),
    leads.length > 0 && t("reach.d.leads", { list: names(leads) }),
    a.protections.length > 0 && t("reach.d.protected", { list: names(a.protections) }),
    a.idle.length > 0 && t("reach.d.idle", { list: names(a.idle) }),
    outside && a.protections.length + a.idle.length === 0 && t("reach.d.unprotected"),
  ].filter(Boolean);
  return (
    <ul className="m-0 flex list-none flex-col gap-1 border-l-2 border-hair p-0 pl-3">
      {lines.map((l) => (
        <li key={String(l)}>{l}</li>
      ))}
    </ul>
  );
}

export function ProblemRow({ a, p, secures }: { a: ReachApp; p: ReachProblem; secures: boolean }) {
  const t = useT();
  const [stopping, setStopping] = useState(false);
  const [saved, setSaved] = useState(false);
  const code = p.package ? t("posture.i.problem", { cve: p.cve, package: p.package }) : p.cve;
  return (
    <li className="flex flex-col gap-1 border-b border-hair py-2 last:border-b-0">
      <span className="[overflow-wrap:anywhere]">
        {p.summary || code} {p.kev && <Tag tone="danger">{t("reach.d.kev")}</Tag>}
        {p.live_secret && <Tag tone="danger">{t("vulnerabilities.validity.valid")}</Tag>}{" "}
        {p.shielded && <Tag tone="ok">{t("reach.d.shielded")}</Tag>}
      </span>
      <span>{p.fixed_in ? t("reach.d.fix", { version: p.fixed_in }) : t("reach.d.noFix")}</span>
      {p.summary && <span className="text-[12.5px] [overflow-wrap:anywhere] text-muted">{code}</span>}
      {p.kev && p.open && a.protections.length > 0 && <span>{t("reach.d.notEnough")}</span>}
      {saved && !p.shielded && <span className="font-semibold text-ok">{t("reach.s.saved")}</span>}
      {secures && !stopping && !saved && stoppable(a).includes(p) && (
        <button type="button" className="btn btn-quiet self-start" onClick={() => setStopping(true)}>
          {t("reach.d.stop")}
        </button>
      )}
      {stopping && <StopForm a={a} cve={p.cve} onSaved={() => setSaved(true)} onDone={() => setStopping(false)} />}
    </li>
  );
}
