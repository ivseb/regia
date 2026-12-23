// La testa della scheda di un'applicazione (/devsecops/applications/$key): com'è messa, da dove si raggiunge, che cosa
// fare e perché conta. Le sezioni sotto (ambienti, rami, rilasci) sono quelle del percorso.
import { useCallback, useState, type ReactNode } from "react";
import { Link } from "@tanstack/react-router";
import { useT } from "../../i18n/react";
import { Tag } from "../../components/adminUi";
import { environmentName } from "../../components/environments";
import { giorno, Mono, Sezione } from "../devsecops/parts";
import type { Fix, ReachApp } from "../../api/reachApi";
import type { FleetApp } from "../../api/fleetApi";
import { levelOf } from "../../lib/fleet";
import { responsible } from "../../lib/posture";
import { byTurn, entries } from "../../lib/actions";
import { ActionList } from "../actions/ActionList";
import { useActions } from "../actions/data";
import { choicesFor, WhatToDo } from "../actions/WhatToDo";
import type { Decisions } from "../posture/useDecisions";
import { ProblemRow } from "../reach/ReachDetail";
import { names, whyText } from "../reach/parts";
import { Sign } from "./parts";
import { fixText, zoneText } from "./words";

/** Una riga sotto il nome: area, asset, chi ne risponde, chi la fa. */
export function Belongs({ a }: { a: FleetApp }) {
  const t = useT();
  const who = responsible(a.application);
  const parts: ReactNode[] = [
    a.application.area || t("fleet.noArea"),
    a.assets.length > 0 && t("fleet.d.part", { list: names(a.assets.map((x) => x.title)) }),
    who ? t("fleet.d.lead", { name: who }) : t("fleet.d.nobody"),
    a.application.supplier && t("fleet.d.supplier", { name: a.application.supplier }),
  ].filter(Boolean);
  return <p className="m-0 text-muted">{parts.join(" · ")}</p>;
}

function Fact({ label, children, tone = "" }: { label: string; children: ReactNode; tone?: string }) {
  return (
    <div className="min-w-0 border-b border-hair pb-2">
      <dt className="text-[12.5px] text-muted">{label}</dt>
      <dd className={`m-0 flex min-w-0 items-center gap-2 text-[15.5px] font-bold [overflow-wrap:anywhere] ${tone}`}>
        {children}
      </dd>
    </div>
  );
}

export function Facts({ a }: { a: FleetApp }) {
  const t = useT();
  const level = levelOf(a);
  const production = [...new Set(a.places.filter((p) => p.production).flatMap((p) => p.versions))];
  return (
    <dl className="m-0 grid grid-cols-1 gap-x-6 gap-y-3 sm:grid-cols-2 lg:grid-cols-4" data-testid="fleet-facts">
      <Fact label={t("fleet.d.security")} tone={level === "now" ? "text-danger" : ""}>
        <Sign level={level} />
        {t(`fleet.l1.${level}`)}
      </Fact>
      <Fact label={t("fleet.d.from")}>{zoneText(a)}</Fact>
      <Fact label={t("fleet.d.running")}>
        {production.length === 0 ? (
          t("fleet.d.notRunning")
        ) : production.length === 1 ? (
          <Mono>{production[0]}</Mono>
        ) : (
          t("fleet.d.runningMany", { count: production.length })
        )}
      </Fact>
      <Fact label={t("fleet.d.important")}>
        {t(`fleet.i.${a.criticality || "none"}`)}
        {a.data && `, ${t("fleet.i.data")}`}
      </Fact>
    </dl>
  );
}

function FixRow({ f }: { f: Fix }) {
  const t = useT();
  return (
    <li className="flex flex-col gap-0.5 border-b border-hair py-3">
      <span className="[overflow-wrap:anywhere]">
        <b>{fixText(f)}</b> {f.kev && <Tag tone="danger">{t("reach.d.kev")}</Tag>}
      </span>
      <span className="text-muted">
        {[
          t("fleet.d.closes", { count: f.closes }),
          f.where.length > 0 && t("fleet.d.in", { list: names(f.where.map(environmentName)) }),
        ]
          .filter(Boolean)
          .join(" ")}
        .{f.loose && f.where.length > 0 && ` ${t("fleet.d.loose")}`}
      </span>
    </li>
  );
}

function Due({ a }: { a: FleetApp }) {
  const t = useT();
  if (a.when === "before") return <> {t("reach.w.unreleased")}</>;
  if (!a.due_at) return null;
  return (
    <b className={a.when === "late" ? "text-danger" : ""}>
      {" "}
      {t(a.when === "late" ? "reach.m.late" : "reach.m.due", { date: giorno(a.due_at) })}
    </b>
  );
}

/** Che cosa fare, a chi chiederlo e perché conta. Senza problemi gravi lo dice in una riga. */
export function Todo({ a, d, secures, acts }: { a: FleetApp; d: Decisions; secures: boolean; acts: boolean }) {
  const t = useT();
  const [open, setOpen] = useState(false);
  const close = useCallback(() => setOpen(false), []);
  const choices = choicesFor(a, secures, acts);
  if (a.grave === 0)
    return (
      <Sezione title={t("fleet.d.todo")} testid="fleet-todo">
        <p className="mt-3 mb-0 max-w-[80ch]">{t(a.when === "never" ? "fleet.d.never" : "fleet.d.nothing")}</p>
        {a.when === "never" && (
          <Link to="/settings/links" search={{ app: a.application.id }} className="btn mt-3 self-start no-underline">
            {t("fleet.d.connect")}
          </Link>
        )}
      </Sezione>
    );
  return (
    <Sezione title={t("fleet.d.todo")} testid="fleet-todo">
      <p className="mt-3 mb-1 max-w-[90ch]">
        {whyText(a, 9)}
        <Due a={a} />
      </p>
      <ul className="m-0 list-none p-0">
        {a.fixes.map((f) => (
          <FixRow key={f.package + f.text} f={f} />
        ))}
      </ul>
      <div className="flex flex-wrap items-center gap-3 pt-3">
        {d.marks[a.application.id] ? (
          <span className="font-semibold text-ok">{d.marks[a.application.id]}</span>
        ) : (
          choices.length > 0 && (
            <button type="button" className="btn btn-primary" onClick={() => setOpen(true)}>
              {t("actions.b.what")}
            </button>
          )
        )}
        {secures && !responsible(a.application) && <span className="text-muted">{t("reach.d.nobody")}</span>}
      </div>
      {open && <WhatToDo a={a} choices={choices} d={d} onClose={close} />}
      <Codes a={a} secures={secures} />
    </Sezione>
  );
}

/** Le richieste su questa applicazione e com'è andata; niente se nessuno ha mai chiesto niente. */
export function Asked({ application, d }: { application: string; d: Decisions }) {
  const t = useT();
  const q = useActions({ application });
  const items = q.data ? byTurn(entries(q.data)).flatMap((g) => g.items) : [];
  if (!q.data || items.length === 0) return null;
  return (
    <Sezione title={t("actions.app.title")} testid="fleet-asked">
      <ActionList items={items} now={q.data.at} d={d} secures={q.data.secures} named={false} first={4} />
    </Sezione>
  );
}

function Codes({ a, secures }: { a: ReachApp; secures: boolean }) {
  const t = useT();
  return (
    <details className="pt-3">
      <summary className="cursor-pointer font-semibold text-accent">{t("fleet.d.codes", { count: a.grave })}</summary>
      <ul className="m-0 list-none p-0">
        {a.problems.map((p) => (
          <ProblemRow key={`${p.cve}${p.package}`} a={a} p={p} secures={secures} />
        ))}
      </ul>
      {a.grave > a.problems.length && <p className="m-0 text-muted">{t("reach.d.first", { n: a.problems.length })}</p>}
    </details>
  );
}
