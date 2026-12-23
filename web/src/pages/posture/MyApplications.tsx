// «Le mie applicazioni» (/my-applications): per chi è referente di un team. Prima le domande a cui rispondere, poi
// ogni applicazione con ciò che scade o manca; quelle a posto in fondo, in una riga.
import { useCallback, useState, type FormEvent } from "react";
import { useQuery } from "@tanstack/react-query";
import { Link } from "@tanstack/react-router";
import { PageHeader } from "../../shell";
import { ErrorNote, Loading } from "../../components/ui";
import { crumbs } from "../../lib/crumbs";
import { useT } from "../../i18n/react";
import { giorno } from "../devsecops/parts";
import { ExpiryDialog } from "./ExpiryDialog";
import { controlText, expiryNote, InstallRow } from "./items";
import { LongList } from "./LongList";
import { DecisionToast, useDecisions, type Decisions } from "./useDecisions";
import { WaiverDialog } from "./WaiverDialog";
import { MyConnections } from "../connections/MyConnections";
import { DueText } from "../reach/ReachMap";
import { ReachDetail } from "../reach/ReachDetail";
import { PriorityTag, whyText } from "../reach/parts";
import { everyApp, priorityRank } from "../../lib/reach";
import { reachApi, type ReachApp } from "../../api/reachApi";
import {
  attacked,
  expiryAction,
  hasWork,
  missing,
  ofApp,
  postureApi,
  questions,
  uncovered,
  unseen,
  type App,
  type Posture,
  type Question,
  type Waiver,
} from "./model";

function QuestionRow({ x, d }: { x: Question; d: Decisions }) {
  const t = useT();
  const [text, setText] = useState("");
  const done = d.marks[x.ask.id];
  const submit = (e: FormEvent) => {
    e.preventDefault();
    if (text.trim()) d.act(x.ask.id, t("posture.d.toastSaved"), () => postureApi.answer(x.ask.id, text.trim()));
  };
  return (
    <li className="flex flex-col gap-2 border-b border-hair py-3">
      <span>
        <strong>{x.app.title}</strong> {x.about && <span className="text-muted">({x.about})</span>}{" "}
        {t(`posture.m.q.${x.ask.kind}`, { by: x.ask.asked_by })}
      </span>
      {x.ask.message && <span className="[overflow-wrap:anywhere]">«{x.ask.message}»</span>}
      {done ? (
        <span className="font-semibold text-ok">{done}</span>
      ) : (
        <form className="flex flex-wrap items-end gap-2" onSubmit={submit}>
          <label className="flex min-w-0 flex-1 basis-60 flex-col gap-1">
            <span className="text-[12.5px] text-muted">{t("posture.m.answer")}</span>
            <textarea
              className="field"
              rows={2}
              maxLength={2000}
              value={text}
              onChange={(e) => setText(e.target.value)}
            />
          </label>
          <button type="submit" className="btn btn-primary" disabled={!text.trim()}>
            {t("posture.m.answerGo")}
          </button>
        </form>
      )}
    </li>
  );
}

export function MyApplicationsPage() {
  const t = useT();
  const d = useDecisions();
  const [waiver, setWaiver] = useState<Waiver | null>(null);
  const close = useCallback(() => setWaiver(null), []);
  const q = useQuery({
    queryKey: ["posture", "mine"],
    queryFn: () => postureApi.get({ mine: true, scope: "all", days: 30 }),
  });
  const r = useQuery({
    queryKey: ["reach", "mine"],
    queryFn: () => reachApi.map({ mine: true, scope: "all" }),
  });
  const [detail, setDetail] = useState("");
  const closeDetail = useCallback(() => setDetail(""), []);
  const o = q.data;
  const reach = new Map((r.data ? everyApp(r.data) : []).map((a) => [a.application.id, a]));
  const reachAsks: Question[] = [...reach.values()].flatMap((a) =>
    a.ask?.asked_at && !a.ask.answered_at && !a.ask.closed_at ? [{ ask: a.ask, app: a.application, about: "" }] : [],
  );
  const asked = o ? [...questions(o), ...reachAsks] : [];
  const urgency = (a: App) => (o && attacked(o, a) ? -1 : priorityRank(reach.get(a.id)?.priority ?? ""));
  const busy = o
    ? o.mine.filter((a) => hasWork(o, a) || !!reach.get(a.id)?.priority).sort((a, b) => urgency(a) - urgency(b))
    : [];
  const calm = o ? o.mine.filter((a) => !busy.includes(a)) : [];
  return (
    <>
      <PageHeader path={crumbs("devsecops")} title={t("posture.m.title")} aiuto={t("posture.m.help")} />
      <div className="flex max-w-5xl min-w-0 flex-col gap-7 px-4 pt-2 pb-24 md:px-7" data-testid="my-applications">
        <ErrorNote error={q.error ?? r.error ?? d.error} />
        {q.isPending && <Loading rows={4} />}
        {o && o.mine.length === 0 && <p className="m-0 text-[16px]">{t("posture.m.none")}</p>}
        {asked.length > 0 && (
          <section className="flex flex-col" aria-label={t("posture.m.asked")}>
            <h2 className="m-0 border-b border-hair pb-2 text-[17px] font-bold">{t("posture.m.asked")}</h2>
            <ul className="m-0 list-none p-0">
              {asked.map((x) => (
                <QuestionRow key={x.ask.id} x={x} d={d} />
              ))}
            </ul>
          </section>
        )}
        {o && o.mine.length > 0 && asked.length + busy.length === 0 && (
          <p className="m-0 text-[16px]">{t("posture.m.clear")}</p>
        )}
        <MyConnections />
        {o && o.mine.length > 0 && (
          <section className="flex flex-col" aria-label={t("posture.m.apps")}>
            <h2 className="m-0 border-b border-hair pb-2 text-[17px] font-bold">{t("posture.m.apps")}</h2>
            <LongList
              items={[...busy, ...calm]}
              name={(a) => a.title}
              render={(a) => (
                <li key={a.id} className="border-b border-hair">
                  {busy.includes(a) ? (
                    <AppBlock a={a} o={o} d={d} reach={reach.get(a.id)} onWaiver={setWaiver} onDetail={setDetail} />
                  ) : (
                    <p className="m-0 py-3">
                      <AppLink a={a} /> <span className="text-muted">{t("posture.m.ok")}</span>
                    </p>
                  )}
                </li>
              )}
            />
          </section>
        )}
      </div>
      {waiver &&
        (waiver.pending ? (
          <WaiverDialog w={waiver} d={d} onClose={close} />
        ) : (
          <ExpiryDialog w={waiver} d={d} onClose={close} />
        ))}
      {detail && reach.get(detail) && (
        <ReachDetail a={reach.get(detail)!} d={d} secures={!!r.data?.secures} onClose={closeDetail} />
      )}
      <DecisionToast d={d} />
    </>
  );
}

function AppLink({ a }: { a: App }) {
  return (
    <Link to="/devsecops/applications/$key" params={{ key: a.key }} className="font-semibold">
      {a.title}
    </Link>
  );
}

function AppBlock({
  a,
  o,
  d,
  reach,
  onWaiver,
  onDetail,
}: {
  a: App;
  o: Posture;
  d: Decisions;
  reach?: ReachApp;
  onWaiver: (w: Waiver) => void;
  onDetail: (id: string) => void;
}) {
  const t = useT();
  const used = ofApp(o.exploited, a).reduce((n, x) => n + x.problems.length, 0);
  const due = ofApp(o.deadlines, a)[0];
  return (
    <article className="flex flex-col gap-2 py-4" aria-label={a.title}>
      <div className="flex flex-wrap items-center gap-3">
        <h3 className="m-0 text-[16px]">
          <AppLink a={a} />
        </h3>
        {reach?.priority && <PriorityTag p={reach.priority} />}
        {reach?.priority ? (
          <button type="button" className="btn md:ml-auto" onClick={() => onDetail(a.id)}>
            {t("posture.m.fix")}
          </button>
        ) : (
          (used > 0 || due) && (
            <Link to="/devsecops/vulnerabilities" search={{ q: a.key }} className="btn no-underline md:ml-auto">
              {t("posture.m.fix")}
            </Link>
          )
        )}
      </div>
      {reach?.priority && (
        <span>
          {whyText(reach)} {!due && <DueText a={reach} />}
        </span>
      )}
      {used > 0 && <span className="font-semibold text-danger">{t("posture.m.exploited", { count: used })}</span>}
      {due && (
        <span>
          {due.late > 0 && <strong className="text-danger">{t("posture.m.late", { count: due.late })} </strong>}
          {due.soon > 0 && t("posture.m.soon", { count: due.soon })}{" "}
          {due.late === 0 && t("posture.m.next", { date: giorno(due.due_at) })}
        </span>
      )}
      {ofApp(o.waivers, a).map((w) => (
        <span key={w.id} className="flex flex-wrap items-center gap-2">
          <span>
            {w.pending
              ? t("posture.m.waiverPending", { names: w.waiting.join(", ") })
              : t("posture.m.waiver", { date: giorno(w.until) })}
            {!w.pending && <> {expiryNote(w)}</>}
            {w.newly_exploited && <strong className="text-danger"> {t("posture.i.newlyExploited")}</strong>}
          </span>
          {d.marks[w.id] ? (
            <span className="font-semibold text-ok">{d.marks[w.id]}</span>
          ) : (
            (w.pending || w.can_renew || w.can_revoke) && (
              <button type="button" className="btn" onClick={() => onWaiver(w)}>
                {t(!w.pending ? expiryAction(w) : w.can_decide ? "posture.a.decide" : "posture.a.view")}
              </button>
            )
          )}
        </span>
      ))}
      {ofApp(uncovered(o), a).flatMap((c) => missing(c).map((x) => <span key={x.kind}>{controlText(x)}</span>))}
      {ofApp(unseen(o), a).length > 0 && (
        <ul className="m-0 list-none p-0">
          {ofApp(unseen(o), a).map((x) => (
            <InstallRow key={x.id} x={x} d={d} secures={false} />
          ))}
        </ul>
      )}
    </article>
  );
}
