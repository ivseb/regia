import { AiMark } from "../../components/AiMark";
// Casi di test proposti dall'AI nella scheda «Test» di una story (funzione «test_cases»): la
// persona chiede le proposte, sceglie quali creare (anche cambiando titolo, precondizioni e passi)
// e scarta le altre.
// Compare solo con l'AI accesa, la funzione configurata, il modulo «testing» acceso (la scheda
// «Test» c'è solo allora) e il permesso di scrivere casi. Con il server MCP acceso compare anche
// quando ci sono proposte scritte da un assistente collegato, senza il pulsante per
// chiederne altre se la funzione non è pronta.
import { useState } from "react";
import { Link } from "@tanstack/react-router";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { aiApi } from "../../api/aiApi";
import {
  testingApi,
  type AICaseAccept,
  type AICaseDecided,
  type AICaseProposal,
  type Step,
} from "../../api/testingApi";
import { ErrorNote } from "../../components/ui";
import { OriginBadge } from "../ai/AiOrigin";
import { useT } from "../../i18n/react";
import type { Key } from "../../i18n/core";

const confCls: Record<string, string> = { alta: "text-ok", media: "text-fg", bassa: "text-flag" };

export function AiCaseProposals({ story }: { story: string }) {
  const t = useT();
  const qc = useQueryClient();
  const status = useQuery({ queryKey: ["ai-status"], queryFn: aiApi.status, staleTime: 60_000, retry: false });
  const featureReady = status.data?.features?.test_cases === true;
  const ready = featureReady || status.data?.mcp === true;
  const open = useQuery({
    queryKey: ["testing", "ai-proposals", story],
    queryFn: () => testingApi.aiOpen(story),
    enabled: ready,
    retry: false,
  });
  const [picked, setPicked] = useState<Record<string, boolean>>({});
  const [drafts, setDrafts] = useState<Record<string, Draft>>({});
  const [done, setDone] = useState<AICaseDecided | null>(null);
  const [skipped, setSkipped] = useState<number | null>(null);

  const propose = useMutation({
    mutationFn: () => testingApi.aiPropose(story),
    onSuccess: (r) => {
      qc.setQueryData(["testing", "ai-proposals", story], r);
      setPicked({});
      setDrafts({});
      setDone(null);
      setSkipped(r.skipped ?? 0);
    },
  });
  const decide = useMutation({
    mutationFn: (discard: boolean) => {
      const ids = (open.data?.proposals ?? []).filter((p) => picked[p.id]).map((p) => p.id);
      return discard
        ? testingApi.aiDecide({ element: story, discard: ids })
        : testingApi.aiDecide({ element: story, accept: ids.map((id) => ({ id, ...drafts[id] })) });
    },
    onSuccess: (r) => {
      setDone(r);
      setPicked({});
      if (open.data) qc.setQueryData(["testing", "ai-proposals", story], { ...open.data, proposals: r.proposals });
      void qc.invalidateQueries({ queryKey: ["testing", "coverage", story] });
    },
  });

  const props = open.data?.proposals ?? [];
  if (!ready || (!featureReady && props.length === 0 && !done)) return null;
  const n = props.filter((p) => picked[p.id]).length;
  const busy = propose.isPending || decide.isPending;
  return (
    <section
      className="flex flex-col gap-2 border border-hair p-3"
      aria-label={t("ai.testCases.title")}
      data-testid="proposte-casi"
    >
      <div className="flex flex-wrap items-center gap-2">
        <h3 className="label m-0 flex-1">{t("ai.testCases.title")}</h3>
        {featureReady && (
          <button type="button" className="btn py-1.5" disabled={busy} onClick={() => propose.mutate()}>
            <AiMark busy={propose.isPending} /> {props.length > 0 ? t("ai.testCases.again") : t("ai.testCases.propose")}
          </button>
        )}
      </div>
      {!featureReady && <p className="m-0 text-[12.5px] text-muted">{t("ai.origin.mcpOnly")}</p>}
      {featureReady && props.length === 0 && !propose.isPending && (
        <p className="m-0 text-[12.5px] text-muted">{t("ai.testCases.help")}</p>
      )}
      {propose.isPending && (
        <p className="m-0 text-muted" role="status">
          {t("ai.testCases.working")}
        </p>
      )}
      <ErrorNote error={propose.error ?? decide.error ?? open.error} />
      {skipped !== null && !propose.isPending && (
        <p className="m-0 text-[12.5px] text-muted" role="status">
          {props.length === 0 ? t("ai.testCases.nothing") : t("ai.testCases.result", { n: props.length })}
          {skipped > 0 ? ` ${t("ai.testCases.skipped", { n: skipped })}` : ""}
        </p>
      )}
      {done && (
        <div className="flex flex-col gap-1 text-[13px]" role="status">
          {done.created.length > 0 && (
            <p className="m-0">
              {t("ai.testCases.created", { n: done.created.length })}{" "}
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
          {done.discarded > 0 && <p className="m-0 text-muted">{t("ai.testCases.discarded", { n: done.discarded })}</p>}
          {done.failed.map((f) => (
            <p key={f.id} className="m-0 text-danger">
              {t("ai.testCases.failed", { title: f.title, error: f.error })}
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
                draft={drafts[p.id] ?? {}}
                onDraft={(d) => setDrafts((s) => ({ ...s, [p.id]: { ...s[p.id], ...d } }))}
              />
            ))}
          </ul>
          <div className="flex flex-wrap gap-2">
            <button
              type="button"
              className="btn btn-primary py-1.5"
              disabled={busy || n === 0}
              onClick={() => decide.mutate(false)}
            >
              {t("ai.testCases.create", { n })}
            </button>
            <button type="button" className="btn py-1.5" disabled={busy || n === 0} onClick={() => decide.mutate(true)}>
              {t("ai.testCases.discard")}
            </button>
          </div>
          <p className="m-0 text-[12px] text-muted">{t("ai.testCases.note")}</p>
        </>
      )}
    </section>
  );
}

// Draft: solo ciò che la persona ha cambiato.
type Draft = Omit<AICaseAccept, "id">;

function ProposalItem({
  p,
  picked,
  onPick,
  draft,
  onDraft,
}: {
  p: AICaseProposal;
  picked: boolean;
  onPick: (v: boolean) => void;
  draft: Draft;
  onDraft: (d: Draft) => void;
}) {
  const t = useT();
  const id = `proposta-${p.id}`;
  const [editing, setEditing] = useState(false);
  const title = draft.title ?? p.title;
  const pre = draft.preconditions ?? p.preconditions;
  const steps = draft.steps ?? p.steps;
  const setStep = (i: number, v: Partial<Step>) =>
    onDraft({ steps: steps.map((s, j) => (j === i ? { ...s, ...v } : s)) });
  return (
    <li className="flex flex-col gap-1.5 border-b border-hair pb-3" data-testid="proposta-caso">
      <div className="flex items-start gap-2">
        <input
          id={`${id}-scelta`}
          type="checkbox"
          className="mt-2.5"
          checked={picked}
          onChange={(e) => onPick(e.target.checked)}
          aria-label={t("ai.testCases.pick", { title })}
        />
        <div className="flex min-w-0 flex-1 flex-col gap-1">
          <label htmlFor={`${id}-titolo`} className="sr-only">
            {t("ai.testCases.titleLabel")}
          </label>
          <input
            id={`${id}-titolo`}
            className="field"
            value={title}
            maxLength={500}
            onChange={(e) => onDraft({ title: e.target.value })}
          />
          <span className="flex flex-wrap items-center gap-x-2 text-[12px]">
            <span className={confCls[p.confidence] ?? "text-muted"}>
              {t(`ai.testCases.confidence.${p.confidence}` as Key)}
            </span>
            <OriginBadge origin={p.origin} />
            {p.reason && <span className="min-w-0 break-words text-muted">{p.reason}</span>}
            <button
              type="button"
              className="btn ml-auto px-2 py-0.5 text-[12px]"
              aria-expanded={editing}
              aria-controls={`${id}-modifica`}
              onClick={() => setEditing((v) => !v)}
            >
              {editing ? t("ai.testCases.editDone") : t("ai.testCases.edit")}
            </button>
          </span>
        </div>
      </div>
      {editing ? (
        <div id={`${id}-modifica`} className="flex flex-col gap-2 pl-6">
          <label className="flex flex-col gap-1">
            <span className="label">{t("testing.steps.preconditions")}</span>
            <textarea
              className="field min-h-[3rem]"
              maxLength={4000}
              value={pre}
              onChange={(e) => onDraft({ preconditions: e.target.value })}
            />
          </label>
          <ol className="m-0 flex list-none flex-col gap-2 p-0">
            {steps.map((s, i) => (
              <li key={i} className="flex flex-col gap-1.5 border-l-2 border-hair pl-2">
                <div className="flex items-baseline gap-2">
                  <span className="font-mono text-[12px] font-bold">{t("testing.steps.n", { n: i + 1 })}</span>
                  <button
                    type="button"
                    className="btn ml-auto px-2 py-0.5 text-[12px]"
                    aria-label={t("testing.steps.remove", { n: i + 1 })}
                    disabled={steps.length <= 1}
                    onClick={() => onDraft({ steps: steps.filter((_, j) => j !== i) })}
                  >
                    ×
                  </button>
                </div>
                <div className="grid gap-1.5 md:grid-cols-3">
                  <label className="flex flex-col gap-0.5">
                    <span className="label">{t("testing.steps.action")}</span>
                    <textarea
                      className="field min-h-[2.5rem]"
                      maxLength={1000}
                      value={s.action}
                      onChange={(e) => setStep(i, { action: e.target.value })}
                    />
                  </label>
                  <label className="flex flex-col gap-0.5">
                    <span className="label">{t("testing.steps.expected")}</span>
                    <textarea
                      className="field min-h-[2.5rem]"
                      maxLength={1000}
                      value={s.expected}
                      onChange={(e) => setStep(i, { expected: e.target.value })}
                    />
                  </label>
                  <label className="flex flex-col gap-0.5">
                    <span className="label">{t("testing.steps.data")}</span>
                    <textarea
                      className="field min-h-[2.5rem]"
                      maxLength={1000}
                      value={s.data}
                      onChange={(e) => setStep(i, { data: e.target.value })}
                    />
                  </label>
                </div>
              </li>
            ))}
          </ol>
          <div>
            <button
              type="button"
              className="btn px-2 py-0.5 text-[12px]"
              disabled={steps.length >= 20}
              onClick={() => onDraft({ steps: [...steps, { action: "", expected: "", data: "" }] })}
            >
              {t("testing.steps.add")}
            </button>
          </div>
        </div>
      ) : (
        <>
          {pre && (
            <p className="m-0 pl-6 text-[12.5px] break-words">
              <span className="text-muted">{t("ai.testCases.preconditions")}</span> {pre}
            </p>
          )}
          <ol className="m-0 flex flex-col gap-0.5 pl-10 text-[12.5px]">
            {steps.map((s, i) => (
              <li key={i} className="break-words">
                {s.action}
                {s.expected && <span className="text-muted"> → {s.expected}</span>}
                {s.data && <span className="text-muted"> ({t("ai.testCases.data", { data: s.data })})</span>}
              </li>
            ))}
          </ol>
        </>
      )}
    </li>
  );
}
