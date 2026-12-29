// Di lato, nella pagina di una richiesta: i dati che servono per decidere e tutto ciò che manca, in un posto solo.
import { useState, type ReactNode } from "react";
import type { ElementDetail } from "../../api";
import { requestQuestionsApi, type EstimateCheck } from "../../api/requestQuestionsApi";
import type { SummaryAction } from "../../api/summaryApi";
import { ErrorNote, date } from "../../components/ui";
import { announceRemedy, type Remedy } from "../../components/Remedy";
import { readOnlyReason, useCanEditData } from "../../components/fields";
import { useT } from "../../i18n/react";
import { missingOf, useRequestChange, useRequestFacts, useRequestSummary } from "./requestPage";
import { RemedyOpen, ToTab, actionText, type SummaryTab } from "./summaryParts";

export const QUESTIONS_ID = "domande-aperte";
/** Oltre queste righe l'elenco di ciò che manca si apre a richiesta. */
const FIRST = 3;

type Go = { detail: ElementDetail; onTab: (t: SummaryTab) => void };

/** Porta dove il dato si compila, nella scheda giusta o qui di lato. */
const compile = (onTab: Go["onTab"], remedy: Remedy, tab?: SummaryTab) => {
  if (tab) onTab(tab);
  announceRemedy(remedy);
};

function Estimate({ detail, check }: { detail: ElementDetail; check: EstimateCheck }) {
  const t = useT();
  const d = detail.demand;
  const change = useRequestChange(detail, (on: boolean) =>
    requestQuestionsApi.verify(detail.element.id, on, d?.estimate_low_cents, d?.estimate_high_cents),
  );
  if (!check.expected && !check.verified) return null;
  return (
    <span className="flex flex-col items-start gap-1 text-[12.5px]">
      <span className={check.verified ? "text-ok" : "text-flag"}>
        {check.verified
          ? t("requestPage.verified", { who: check.by ?? "", date: date(check.at) })
          : check.who
            ? t("requestPage.toVerify", { who: check.who })
            : t("requestPage.toVerifyNobody")}
      </span>
      {check.can_verify && (
        <button
          type="button"
          className="min-h-6 text-accent underline"
          disabled={change.isPending}
          onClick={() => change.mutate(!check.verified)}
        >
          {t(check.verified ? "requestPage.unverify" : "requestPage.verify")}
        </button>
      )}
      <ErrorNote error={change.error} />
    </span>
  );
}

function Facts({ detail, onTab, check }: Go & { check?: EstimateCheck }) {
  const t = useT();
  const facts = useRequestFacts(detail);
  const can = useCanEditData(detail) && readOnlyReason(detail) === null;
  return (
    <section
      className="rounded-lg border border-hair flex flex-col gap-3 p-4"
      aria-label={t("whatIsAsked.facts")}
      data-testid="cosa-fatti"
    >
      <dl className="m-0 flex flex-col gap-3">
        {facts.map((f) => (
          <div key={f.id} className="flex min-w-0 flex-col gap-0.5" data-fact={f.id}>
            <dt className="text-[12.5px] text-muted">{f.label}</dt>
            <dd className="m-0 flex flex-col items-start gap-0.5 break-words">
              {f.value ? (
                <span className="text-[15.5px] font-bold">{f.value}</span>
              ) : can ? (
                <button
                  type="button"
                  className="min-h-6 text-left font-semibold text-flag underline"
                  aria-label={t("requestPage.fill", { name: f.label })}
                  onClick={() => compile(onTab, f.remedy, f.tab)}
                >
                  {t("requestPage.toSet")}
                </button>
              ) : (
                <span className="font-semibold text-flag">{t("requestPage.toSet")}</span>
              )}
              {f.note && <span className="text-[12.5px] text-muted">{f.note}</span>}
              {f.id === "estimate" && f.value && check && <Estimate detail={detail} check={check} />}
            </dd>
          </div>
        ))}
      </dl>
    </section>
  );
}

function Open({ a, detail, onTab }: Go & { a: SummaryAction }) {
  const t = useT();
  if (a.kind === "questions")
    return (
      <button
        type="button"
        className="btn"
        onClick={() => document.getElementById(QUESTIONS_ID)?.scrollIntoView({ block: "center" })}
      >
        {t("summary.open")}
      </button>
    );
  if (a.kind === "data")
    return (
      <button type="button" className="btn" onClick={() => compile(onTab, a.remedy!, a.tab as SummaryTab | undefined)}>
        {t("requestPage.compile")}
      </button>
    );
  if (a.kind === "estimate_check") return null;
  if (a.remedy) return <RemedyOpen a={a} elementKey={detail.element.key || detail.element.id} onTab={onTab} />;
  return a.tab ? <ToTab tab={a.tab} onTab={onTab} /> : null;
}

function Missing({ detail, onTab, server }: Go & { server: SummaryAction[] }) {
  const t = useT();
  const [all, showAll] = useState(false);
  const { rows, count, blocked } = missingOf(detail, useRequestFacts(detail), server);
  let hint: ReactNode = t("requestPage.goAnyway");
  if (blocked) hint = t("summary.req.blockedTop");
  else if (count === 0) hint = t("summary.req.missingNone");
  return (
    <section
      className="rounded-lg border border-hair flex flex-col gap-2 p-4"
      aria-labelledby="richiesta-manca"
      data-testid="che-cosa-manca"
    >
      <h3 id="richiesta-manca" className="m-0 flex items-center gap-2 text-[15px] font-bold">
        {t("requestPage.missing")}
        {count > 0 && <span className="pillola pillola-flag tabular">{count}</span>}
      </h3>
      <p className="m-0 text-[12.5px] text-muted">{hint}</p>
      {rows.length > 0 && (
        <ul className="m-0 flex list-none flex-col p-0" aria-label={t("requestPage.missing")}>
          {(all ? rows : rows.slice(0, FIRST)).map((a, i) => (
            <li
              key={`${a.kind}-${i}`}
              className="flex flex-wrap items-center justify-between gap-x-3 gap-y-1 border-t border-hair py-2"
            >
              <span className="flex min-w-0 flex-1 basis-40 flex-col">
                <span className="break-words">{actionText(a)}</span>
                {(a.mine || a.who) && (
                  <span className="text-[12.5px] text-muted">
                    {a.mine ? t("summary.mine") : t("summary.who", { who: a.who ?? "" })}
                  </span>
                )}
              </span>
              <Open a={a} detail={detail} onTab={onTab} />
            </li>
          ))}
        </ul>
      )}
      {rows.length > FIRST && (
        <button
          type="button"
          className="min-h-6 self-start text-[12.5px] text-accent underline"
          aria-expanded={all}
          onClick={() => showAll(!all)}
        >
          {all ? t("whatIsAsked.less") : t("requestPage.seeAll", { count: rows.length })}
        </button>
      )}
    </section>
  );
}

export function RequestSide({ detail, onTab }: Go) {
  const q = useRequestSummary(detail);
  return (
    <>
      <Facts detail={detail} onTab={onTab} check={q.data?.estimate_check} />
      {q.data && <Missing detail={detail} onTab={onTab} server={q.data.missing} />}
    </>
  );
}
