// In cima alla panoramica del progetto: che cosa aspetta dal business, i soldi rimasti fermi sulla richiesta dopo un annullamento e
// i giorni in più da mettere nel piano.
import { useState } from "react";
import { Link } from "@tanstack/react-router";
import { useMutation, useQueryClient } from "@tanstack/react-query";
import { returnApi, returnKeys, type ReturnProject, type ReturnRecord } from "../../api/sendbackApi";
import { ErrorNote, date } from "../../components/ui";
import { useT } from "../../i18n/react";
import { moneyExact } from "../../lib/money";
import { BudgetRefund } from "../budget/BudgetRefund";

const BOX = "flex flex-col gap-1.5 border-l-4 border-flag bg-sel/40 py-2.5 pr-3 pl-4";

export function SendbackNotices({ refKey, data }: { refKey: string; data: ReturnProject }) {
  return (
    <>
      {data.waiting && <Waiting r={data.waiting} />}
      {data.money_held && !data.waiting && <MoneyHeld refKey={refKey} data={data} />}
      {data.can_return && data.project_open && data.plan_days.length > 0 && <PlanDays refKey={refKey} data={data} />}
    </>
  );
}

function Waiting({ r }: { r: ReturnRecord }) {
  const t = useT();
  const closing = r.outcome === "close_proposed";
  return (
    <div className={BOX} role="status" data-testid="ritorno-attesa">
      <p className="m-0 font-semibold">{t(closing ? "sendback.waiting.closeTitle" : "sendback.waiting.title")}</p>
      <p className="m-0 text-[13.5px]">
        {t(closing ? "sendback.waiting.closeText" : "sendback.waiting.text", {
          request: r.request_key,
          day: date(r.created_at),
          who: r.created_by,
        })}
      </p>
      <p className="m-0 text-[13.5px]">
        <span className="text-muted">{t("sendback.reason")}:</span> {r.reason}
      </p>
      {r.alternatives.length > 0 && (
        <ol className="m-0 pl-5 text-[13.5px]">
          {r.alternatives.map((a, i) => (
            <li key={i}>
              {a.text}
              {a.cost_cents != null && <span className="text-muted"> · {moneyExact(a.cost_cents)}</span>}
              {a.days != null && <span className="text-muted"> · {t("sendback.days", { count: a.days })}</span>}
            </li>
          ))}
        </ol>
      )}
    </div>
  );
}

function MoneyHeld({ refKey, data }: { refKey: string; data: ReturnProject }) {
  const t = useT();
  const [freeing, setFreeing] = useState(false);
  const request = data.requests.filter((r) => r.open && !r.stays_open);
  return (
    <div className={BOX} data-testid="soldi-fermi">
      <p className="m-0 font-semibold">{t("sendback.held.title", { request: request.map((r) => r.key).join(", ") })}</p>
      <p className="m-0 text-[13.5px]">{t("sendback.held.text")}</p>
      {data.can_close && !freeing && (
        <button
          type="button"
          className="btn btn-primary touch-44 self-start"
          onClick={() => setFreeing(true)}
          data-testid="soldi-fermi-libera"
        >
          {t("sendback.held.action")}
        </button>
      )}
      {freeing && <BudgetRefund refKey={refKey} close={data.close} held onDone={() => setFreeing(false)} />}
    </div>
  );
}

function PlanDays({ refKey, data }: { refKey: string; data: ReturnProject }) {
  const t = useT();
  const qc = useQueryClient();
  const done = useMutation({
    mutationFn: () => returnApi.planUpdated(refKey),
    onSuccess: (d) => {
      qc.setQueryData(returnKeys.project(refKey), d);
      void qc.invalidateQueries({ queryKey: ["todo"] });
    },
  });
  return (
    <div className={BOX} data-testid="giorni-in-piu">
      <p className="m-0 font-semibold">
        {t("moneyAsk.days.title", { count: data.plan_days.reduce((n, d) => n + d.days, 0) })}
      </p>
      {data.plan_days.map(
        (d) =>
          d.note && (
            <p key={d.return_id} className="m-0 text-[13.5px]">
              «{d.note}»
            </p>
          ),
      )}
      <p className="m-0 text-[13.5px]">{t("moneyAsk.days.text")}</p>
      <div className="flex flex-wrap gap-2">
        <Link
          to="/e/$key"
          params={{ key: refKey }}
          search={{ tab: "plan" }}
          className="btn btn-primary touch-44 no-underline"
        >
          {t("moneyAsk.todo.openPlan")}
        </Link>
        <button type="button" className="btn touch-44" disabled={done.isPending} onClick={() => done.mutate()}>
          {t("moneyAsk.todo.planDone")}
        </button>
      </div>
      <ErrorNote error={done.error} />
    </div>
  );
}
