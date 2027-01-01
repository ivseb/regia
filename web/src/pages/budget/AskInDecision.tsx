// Chi firma un budget nato da una domanda di altri soldi legge qui quanto in più, perché e che cosa approva insieme: se la domanda
// viene da una change request, con la stessa firma cambiano anche scadenza e piano del progetto.
import { useQuery } from "@tanstack/react-query";
import { moneyAskApi, moneyAskKeys } from "../../api/moneyAskApi";
import { Markdown } from "../../components/markdown";
import { useT } from "../../i18n/react";
import { moneyExact } from "../../lib/money";
import { ChangeScope } from "../projects/ChangeScope";
import { CRProposal, DeviationText } from "../projects/ProjectBaseline";

export function AskInDecision({ stepId }: { stepId: string }) {
  const t = useT();
  const q = useQuery({ queryKey: moneyAskKeys.step(stepId), queryFn: () => moneyAskApi.ofStep(stepId), retry: false });
  const ask = q.data?.ask;
  if (!ask) return null;
  const change = q.data?.change;
  // Ciò che entra e ciò che esce lo dice già ChangeScope, per nome.
  const others = (change?.deviations ?? []).filter((d) => !d.kind.startsWith("scope_"));
  return (
    <div
      className="flex max-w-3xl flex-col gap-2 border-l-[3px] border-accent bg-sel/40 px-3 py-2"
      data-testid="decisione-soldi-in-piu"
    >
      <p className="m-0 font-semibold">
        {t(ask.delta_cents < 0 ? "moneyAsk.sign.less" : "moneyAsk.sign.more", {
          amount: moneyExact(Math.abs(ask.delta_cents)),
          project: `${ask.project_key} ${ask.project_title}`.trim(),
        })}
      </p>
      {ask.reason && <Markdown text={ask.reason} />}
      <p className="m-0 text-[13.5px]">
        {ask.asked_by && t("moneyAsk.sign.by", { who: ask.asked_by })}{" "}
        {ask.extra_days > 0 && t("moneyAsk.sign.days", { count: ask.extra_days })}
      </p>
      {change && (
        <>
          <ChangeScope cr={change} />
          <CRProposal cr={change} />
          {others.length > 0 && (
            <ul className="m-0 list-none p-0 text-[13px]">
              {others.map((d) => (
                <li key={d.kind + d.id} className="flex flex-wrap gap-x-2">
                  <DeviationText d={d} />
                </li>
              ))}
            </ul>
          )}
        </>
      )}
      <p className="m-0 text-[13px] text-muted">{t(change ? "moneyAsk.sign.change" : "moneyAsk.sign.business")}</p>
    </div>
  );
}
