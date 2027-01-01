import type { DecisionRace } from "../../api/todoApi";
import { useT } from "../../i18n/react";
import { moneyExact } from "../../lib/money";

/** Per chi decide: che cosa ha avuto la richiesta dalla campagna, o che la campagna è ancora in corso. */
export function RaceLine({ race }: { race: DecisionRace }) {
  const t = useT();
  const p = { campaign: race.campaign, amount: moneyExact(race.amount_cents), asked: moneyExact(race.asked_cents) };
  const key = race.open ? "todo.decision.raceOpen" : race.inside ? "todo.decision.raceWon" : "todo.decision.raceOut";
  const tone = race.open ? "" : race.inside ? "text-ok" : "text-danger";
  return (
    <span className={`text-[14px] font-semibold ${tone}`} data-testid="decisione-campagna">
      {t(key, p)}
      {!race.open && race.note ? ` (${race.note})` : ""}
    </span>
  );
}
