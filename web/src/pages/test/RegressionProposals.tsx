import { AiMark } from "../../AiMark";
// Regressione per rischio nella pagina del ciclo: Regia propone i casi da aggiungere con il
// punteggio e i motivi calcolati (elementi cambiati, file in comune, fallimenti recenti, bug
// aperti, applicazioni dipendenti); con la funzione «regressione» dell'AI pronta, l'ordine e una
// riga di spiegazione vengono dal modello. La persona spunta i casi da aggiungere al ciclo.
// Compare a chi scrive nel ciclo aperto.
import { useState } from "react";
import { Link } from "@tanstack/react-router";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import {
  testingApi,
  type CycleView,
  type RegressionDecided,
  type RegressionProposal,
  type RegressionView,
  type RiskReason,
} from "../../testingApi";
import { ErrorNote, date } from "../../ui";
import { useT } from "../../i18n/react";

type T = ReturnType<typeof useT>;

function reasonText(t: T, r: RiskReason): string {
  const more = r.more ? ` ${t("ai.regressione.more", { n: r.more })}` : "";
  switch (r.kind) {
    case "changed":
      return t("ai.regressione.reason.changed", { ref: r.ref ?? "", title: r.title ?? "" }) + more;
    case "files":
      return t("ai.regressione.reason.files", { path: r.path ?? "" }) + more;
    case "failed":
      return t("ai.regressione.reason.failed", { date: date(r.at) });
    case "bugs":
      return t("ai.regressione.reason.bugs", { ref: r.ref ?? "", title: r.title ?? "" }) + more;
    case "dependent":
      return t("ai.regressione.reason.dependent", { title: r.title ?? "", via: r.via ?? "" });
    case "application":
      return t("ai.regressione.reason.application", { title: r.title ?? "" });
  }
  return r.kind;
}

export function RegressionProposals({ cycle }: { cycle: CycleView }) {
  const t = useT();
  const qc = useQueryClient();
  const key = ["testing", "regression", cycle.id];
  const open = useQuery({ queryKey: key, queryFn: () => testingApi.regressionOpen(cycle.id), retry: false });
  const [picked, setPicked] = useState<Record<string, boolean>>({});
  const [basis, setBasis] = useState<RegressionView | null>(null);
  const [done, setDone] = useState<RegressionDecided | null>(null);

  const propose = useMutation({
    mutationFn: () => testingApi.regressionPropose(cycle.id),
    onSuccess: (r) => {
      qc.setQueryData(key, r);
      setBasis(r);
      setPicked({});
      setDone(null);
    },
  });
  const decide = useMutation({
    mutationFn: (discard: boolean) => {
      const ids = (open.data?.proposals ?? []).filter((p) => picked[p.id]).map((p) => p.id);
      return testingApi.regressionDecide(cycle.id, discard ? { discard: ids } : { accept: ids });
    },
    onSuccess: (r) => {
      setDone(r);
      setPicked({});
      if (open.data) qc.setQueryData(key, { ...open.data, proposals: r.proposals });
      void qc.invalidateQueries({ queryKey: ["testing", "cycle", cycle.id] });
    },
  });

  const props = open.data?.proposals ?? [];
  const n = props.filter((p) => picked[p.id]).length;
  const busy = propose.isPending || decide.isPending;
  const noApp = !cycle.application;
  const aiReady = open.data?.ai_ready === true;
  return (
    <section
      className="flex flex-col gap-2 border border-hair p-3"
      aria-label={t("ai.regressione.title")}
      data-testid="regressione"
    >
      <div className="flex flex-wrap items-center gap-2">
        <h3 className="label m-0 flex-1">{t("ai.regressione.title")}</h3>
        <button type="button" className="btn py-1.5" disabled={busy || noApp} onClick={() => propose.mutate()}>
          {aiReady && <AiMark busy={propose.isPending} />}{" "}
          {props.length > 0 ? t("ai.regressione.again") : t("ai.regressione.propose")}
        </button>
      </div>
      {noApp ? (
        <p className="m-0 text-[12.5px] text-muted">{t("ai.regressione.noApplication")}</p>
      ) : (
        props.length === 0 &&
        !propose.isPending &&
        !basis && (
          <p className="m-0 text-[12.5px] text-muted">
            {aiReady ? t("ai.regressione.helpAI") : t("ai.regressione.help")}
          </p>
        )
      )}
      {propose.isPending && (
        <p className="m-0 text-muted" role="status">
          {t("ai.regressione.working")}
        </p>
      )}
      <ErrorNote error={propose.error ?? decide.error ?? open.error} />
      {basis && !propose.isPending && <Basis v={basis} />}
      {done && (
        <div className="flex flex-col gap-1 text-[13px]" role="status">
          {done.added.length > 0 && (
            <p className="m-0">{t("ai.regressione.added", { n: done.added.length, keys: done.added.join(", ") })}</p>
          )}
          {done.discarded > 0 && (
            <p className="m-0 text-muted">{t("ai.regressione.discarded", { n: done.discarded })}</p>
          )}
          {done.failed.map((f) => (
            <p key={f.id} className="m-0 text-danger">
              {t("ai.regressione.failed", { key: f.case_key, error: f.error })}
            </p>
          ))}
        </div>
      )}
      {props.length > 0 && (
        <>
          <div className="flex flex-wrap items-center gap-2 text-[12.5px]">
            <button
              type="button"
              className="text-accent underline"
              onClick={() => setPicked(Object.fromEntries(props.map((p) => [p.id, n < props.length])))}
            >
              {n < props.length ? t("ai.regressione.pickAll") : t("ai.regressione.pickNone")}
            </button>
            {props[0]?.ai && <span className="text-muted">{t("ai.regressione.byAI")}</span>}
          </div>
          <ul className="m-0 flex list-none flex-col p-0">
            {props.map((p) => (
              <Item key={p.id} p={p} picked={!!picked[p.id]} onPick={(v) => setPicked((s) => ({ ...s, [p.id]: v }))} />
            ))}
          </ul>
          <div className="flex flex-wrap gap-2">
            <button
              type="button"
              className="btn btn-primary py-1.5"
              disabled={busy || n === 0}
              onClick={() => decide.mutate(false)}
            >
              {t("ai.regressione.add", { n })}
            </button>
            <button type="button" className="btn py-1.5" disabled={busy || n === 0} onClick={() => decide.mutate(true)}>
              {t("ai.regressione.discard")}
            </button>
          </div>
        </>
      )}
    </section>
  );
}

// Basis: su cosa si basa la proposta appena calcolata.
function Basis({ v }: { v: RegressionView }) {
  const t = useT();
  return (
    <div className="flex flex-col gap-0.5 text-[12.5px] text-muted" role="status">
      <p className="m-0">
        {v.proposals.length === 0 ? t("ai.regressione.nothing") : t("ai.regressione.result", { n: v.proposals.length })}{" "}
        {t("ai.regressione.basis", { changed: v.changed ?? 0, files: v.files ?? 0, dependents: v.dependents ?? 0 })}
      </p>
      {(v.services ?? []).map((s) => (
        <p key={s.service_id} className="m-0 break-words">
          {s.basis === "release"
            ? t("ai.regressione.window.release", { service: s.service, n: s.commits })
            : t("ai.regressione.window.unreleased", { service: s.service, n: s.commits })}
        </p>
      ))}
      {(v.services ?? []).length === 0 && <p className="m-0">{t("ai.regressione.noServices")}</p>}
      {v.ai_error && <p className="m-0 text-flag">{t("ai.regressione.aiError")}</p>}
    </div>
  );
}

function Item({ p, picked, onPick }: { p: RegressionProposal; picked: boolean; onPick: (v: boolean) => void }) {
  const t = useT();
  return (
    <li className="flex items-start gap-2 border-b border-hair py-2" data-testid="proposta-regressione">
      <input
        type="checkbox"
        className="mt-1"
        checked={picked}
        onChange={(e) => onPick(e.target.checked)}
        aria-label={t("ai.regressione.pick", { key: p.case_key, title: p.case_title })}
      />
      <div className="flex min-w-0 flex-1 flex-col gap-0.5">
        <span className="flex flex-wrap items-baseline gap-2">
          <Link
            to="/e/$key"
            params={{ key: p.case_key }}
            className="font-mono text-[12px] text-accent no-underline hover:underline"
          >
            {p.case_key}
          </Link>
          <span className="min-w-0 break-words">{p.case_title}</span>
          <span className="ml-auto font-mono text-[12px] text-muted">{t("ai.regressione.score", { n: p.score })}</span>
        </span>
        {p.ai_reason && <span className="text-[12.5px] break-words">{p.ai_reason}</span>}
        <ul className="m-0 flex list-none flex-col p-0 text-[12px] text-muted">
          {p.reasons.map((r, i) => (
            <li key={i} className="break-words">
              {reasonText(t, r)}
            </li>
          ))}
        </ul>
      </div>
    </li>
  );
}
