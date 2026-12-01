// Casi di test proposti dall'AI nella scheda «Test» di una story (funzione «casi_test»): la
// persona chiede le proposte, sceglie quali creare (anche cambiando il titolo) e scarta le altre.
// Compare solo con l'AI accesa, la funzione configurata, il modulo «testing» acceso (la scheda
// «Test» c'è solo allora) e il permesso di scrivere casi.
import { useState } from "react";
import { Link } from "@tanstack/react-router";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { aiApi } from "../../aiApi";
import { testingApi, type AICaseDecided, type AICaseProposal } from "../../testingApi";
import { ErrorNote } from "../../ui";
import { useT } from "../../i18n/react";
import type { Key } from "../../i18n/core";

const confCls: Record<string, string> = { alta: "text-ok", media: "text-fg", bassa: "text-flag" };

export function AiCaseProposals({ story }: { story: string }) {
  const t = useT();
  const qc = useQueryClient();
  const status = useQuery({ queryKey: ["ai-status"], queryFn: aiApi.status, staleTime: 60_000, retry: false });
  const ready = status.data?.features?.casi_test === true;
  const open = useQuery({ queryKey: ["testing", "ai-proposals", story], queryFn: () => testingApi.aiOpen(story), enabled: ready, retry: false });
  const [picked, setPicked] = useState<Record<string, boolean>>({});
  const [titles, setTitles] = useState<Record<string, string>>({});
  const [done, setDone] = useState<AICaseDecided | null>(null);
  const [skipped, setSkipped] = useState<number | null>(null);

  const propose = useMutation({
    mutationFn: () => testingApi.aiPropose(story),
    onSuccess: (r) => {
      qc.setQueryData(["testing", "ai-proposals", story], r);
      setPicked({});
      setTitles({});
      setDone(null);
      setSkipped(r.skipped ?? 0);
    },
  });
  const decide = useMutation({
    mutationFn: (discard: boolean) => {
      const ids = (open.data?.proposals ?? []).filter((p) => picked[p.id]).map((p) => p.id);
      return discard
        ? testingApi.aiDecide({ element: story, discard: ids })
        : testingApi.aiDecide({ element: story, accept: ids.map((id) => (titles[id] !== undefined ? { id, title: titles[id] } : { id })) });
    },
    onSuccess: (r) => {
      setDone(r);
      setPicked({});
      if (open.data) qc.setQueryData(["testing", "ai-proposals", story], { ...open.data, proposals: r.proposals });
      void qc.invalidateQueries({ queryKey: ["testing", "coverage", story] });
    },
  });

  if (!ready) return null;
  const props = open.data?.proposals ?? [];
  const n = props.filter((p) => picked[p.id]).length;
  const busy = propose.isPending || decide.isPending;
  return (
    <section className="flex flex-col gap-2 border border-hair p-3" aria-label={t("ai.casiTest.title")} data-testid="proposte-casi">
      <div className="flex flex-wrap items-center gap-2">
        <h3 className="label m-0 flex-1">{t("ai.casiTest.title")}</h3>
        <button type="button" className="btn py-1.5" disabled={busy} onClick={() => propose.mutate()}>
          {props.length > 0 ? t("ai.casiTest.again") : t("ai.casiTest.propose")}
        </button>
      </div>
      {props.length === 0 && !propose.isPending && <p className="m-0 text-[12.5px] text-muted">{t("ai.casiTest.help")}</p>}
      {propose.isPending && (
        <p className="m-0 text-muted" role="status">
          {t("ai.casiTest.working")}
        </p>
      )}
      <ErrorNote error={propose.error ?? decide.error ?? open.error} />
      {skipped !== null && !propose.isPending && (
        <p className="m-0 text-[12.5px] text-muted" role="status">
          {props.length === 0 ? t("ai.casiTest.nothing") : t("ai.casiTest.result", { n: props.length })}
          {skipped > 0 ? ` ${t("ai.casiTest.skipped", { n: skipped })}` : ""}
        </p>
      )}
      {done && (
        <div className="flex flex-col gap-1 text-[13px]" role="status">
          {done.created.length > 0 && (
            <p className="m-0">
              {t("ai.casiTest.created", { n: done.created.length })}{" "}
              {done.created.map((c, i) => (
                <span key={c.id}>
                  {i > 0 && ", "}
                  <Link to="/e/$key" params={{ key: c.case_key }} className="font-mono text-accent">
                    {c.case_key}
                  </Link>
                </span>
              ))}
            </p>
          )}
          {done.discarded > 0 && <p className="m-0 text-muted">{t("ai.casiTest.discarded", { n: done.discarded })}</p>}
          {done.failed.map((f) => (
            <p key={f.id} className="m-0 text-danger">
              {t("ai.casiTest.failed", { title: f.title, error: f.error })}
            </p>
          ))}
        </div>
      )}
      {props.length > 0 && (
        <>
          <ul className="m-0 flex list-none flex-col gap-3 p-0">
            {props.map((p) => (
              <ProposalItem
                key={p.id}
                p={p}
                picked={!!picked[p.id]}
                onPick={(v) => setPicked((s) => ({ ...s, [p.id]: v }))}
                title={titles[p.id] ?? p.title}
                onTitle={(v) => setTitles((s) => ({ ...s, [p.id]: v }))}
              />
            ))}
          </ul>
          <div className="flex flex-wrap gap-2">
            <button type="button" className="btn btn-primary py-1.5" disabled={busy || n === 0} onClick={() => decide.mutate(false)}>
              {t("ai.casiTest.create", { n })}
            </button>
            <button type="button" className="btn py-1.5" disabled={busy || n === 0} onClick={() => decide.mutate(true)}>
              {t("ai.casiTest.discard")}
            </button>
          </div>
          <p className="m-0 text-[12px] text-muted">{t("ai.casiTest.note")}</p>
        </>
      )}
    </section>
  );
}

function ProposalItem({ p, picked, onPick, title, onTitle }: { p: AICaseProposal; picked: boolean; onPick: (v: boolean) => void; title: string; onTitle: (v: string) => void }) {
  const t = useT();
  const id = `proposta-${p.id}`;
  return (
    <li className="flex flex-col gap-1.5 border-b border-hair pb-3" data-testid="proposta-caso">
      <div className="flex items-start gap-2">
        <input id={`${id}-scelta`} type="checkbox" className="mt-2.5" checked={picked} onChange={(e) => onPick(e.target.checked)} aria-label={t("ai.casiTest.pick", { title })} />
        <div className="flex min-w-0 flex-1 flex-col gap-1">
          <label htmlFor={`${id}-titolo`} className="sr-only">
            {t("ai.casiTest.titleLabel")}
          </label>
          <input id={`${id}-titolo`} className="field" value={title} maxLength={500} onChange={(e) => onTitle(e.target.value)} />
          <span className="flex flex-wrap gap-x-2 text-[12px]">
            <span className={confCls[p.confidence] ?? "text-muted"}>{t(`ai.casiTest.confidence.${p.confidence}` as Key)}</span>
            {p.reason && <span className="min-w-0 break-words text-muted">{p.reason}</span>}
          </span>
        </div>
      </div>
      {p.preconditions && (
        <p className="m-0 pl-6 text-[12.5px] break-words">
          <span className="text-muted">{t("ai.casiTest.preconditions")}</span> {p.preconditions}
        </p>
      )}
      <ol className="m-0 flex flex-col gap-0.5 pl-10 text-[12.5px]">
        {p.steps.map((s, i) => (
          <li key={i} className="break-words">
            {s.action}
            {s.expected && <span className="text-muted"> → {s.expected}</span>}
            {s.data && <span className="text-muted"> ({t("ai.casiTest.data", { data: s.data })})</span>}
          </li>
        ))}
      </ol>
    </li>
  );
}
