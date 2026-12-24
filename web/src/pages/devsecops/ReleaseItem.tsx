// La riga di un rilascio: che cosa esce, che cosa fare adesso, il change, che cosa dice il gate. Il resto si apre sul posto,
// e si disegna solo allora.
import { useState } from "react";
import { tr } from "../../i18n/core";
import type { Rilascio } from "../../api/panelsApi";
import { replaced, turnOf } from "../../lib/releases";
import { giorno, Mono } from "./parts";
import { ReleaseBody } from "./ReleaseBody";
import { GateStatus, useReleaseGate } from "./ReleaseGate";
import { gateCoverage, releaseChecks } from "./releaseGateChecks";
import { alsoMissing, few, nextStep, readyOnes, stoppedBy } from "./releaseWords";

type Props = { g: Rilascio; canCertify: boolean; canPlan: boolean; start: boolean };

export function ReleaseItem({ g, canCertify, canPlan, start }: Props) {
  const [open, setOpen] = useState(start);
  const done = turnOf(g) === "done";
  // Per un rilascio concluso, o già sostituito in produzione, la risposta del gate non cambia il passo da fare: si legge
  // aprendolo.
  const past = done || replaced(g);
  const checks = past && !open ? [] : releaseChecks(g, 0);
  const coverage = gateCoverage(checks, useReleaseGate(checks));
  // Finché il gate lo ferma, installarlo non è il passo da fare.
  const stopped = coverage.blocked && !past ? stoppedBy(coverage.gates) : "";
  const also = done || stopped ? "" : alsoMissing(g);
  const assets = few(g.assets.map((a) => a.title).filter((x) => x !== g.title));
  return (
    <details
      className="border-t border-hair first:border-t-0"
      open={open}
      onToggle={(e) => setOpen(e.currentTarget.open)}
      data-testid="rilascio"
    >
      <summary className="grid cursor-pointer grid-cols-1 gap-x-5 gap-y-1.5 py-3 md:grid-cols-[minmax(0,1.1fr)_minmax(0,1.5fr)_minmax(0,1fr)]">
        <span className="min-w-0">
          <h3 className="apribile m-0 text-[15px] [overflow-wrap:anywhere]">{g.title}</h3>
          <span className="block text-[12.5px] text-muted">
            {g.expected.length > 0
              ? tr("panels.rel.ready_on", readyOnes(g))
              : tr("panels.rel.componenti", { count: g.components.length })}
            {assets && `, ${assets}`}
          </span>
        </span>
        <span className="min-w-0 [overflow-wrap:anywhere]">
          {stopped ? (
            <b className="text-flag" data-testid="rilascio-bloccato-gate">
              {tr("panels.rel.next.gate", { list: stopped })}
            </b>
          ) : (
            <b className={done ? "font-normal" : ""}>{nextStep(g)}</b>
          )}
          {also && <span className="block text-[13px] text-muted">{tr("panels.rel.next.also", { list: also })}</span>}
        </span>
        <span className="flex min-w-0 flex-col gap-0.5 text-[13px]">
          <span className="[overflow-wrap:anywhere]">
            {g.change ? (
              <>
                {tr("panels.rel.change")} <Mono>{g.change}</Mono>
                {g.provisional && <b className="ml-1.5 text-flag">{tr("panels.rel.provisional")}</b>}
              </>
            ) : (
              <span className="text-muted">{tr("panels.rel.no_change")}</span>
            )}
          </span>
          {g.planned_for && !done && (
            <span className="text-muted">{tr("panels.rel.fase.previsto", { day: giorno(g.planned_for) })}</span>
          )}
          <GateStatus coverage={coverage} told={!!stopped} />
        </span>
      </summary>
      {open && <ReleaseBody g={g} canCertify={canCertify} canPlan={canPlan} coverage={coverage} />}
    </details>
  );
}
