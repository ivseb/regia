import type { DecisionRace } from "../../api/todoApi";
import { useT } from "../../i18n/react";
import { moneyExact } from "../../lib/money";

/** Per chi decide: che cosa ha avuto la richiesta dalla campagna, o che la campagna è ancora in corso. */
export function RaceLine({ race }: { race: DecisionRace }) {
  const t = useT();
  const p = { campaign: race.campaign, amount: moneyExact(race.amount_cents), asked: moneyExact(race.asked_cents) };
  if (race.open) return <li>{t("todo.decision.raceOpen", p)}</li>;
  return (
    <li>
      {t(race.inside ? "todo.decision.raceWon" : "todo.decision.raceOut", p)}
      {race.note ? ` (${race.note})` : ""}
    </li>
  );
}
