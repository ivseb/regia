import { AiMark } from "../../components/AiMark";
// Story proposte dall'AI nella scheda di un epic, sotto la descrizione (funzione «stories»): la persona chiede
// le proposte, sceglie quali creare (anche cambiando titolo, criteri, descrizione e punti) e scarta
// le altre. Compare solo con l'AI accesa, la funzione pronta, il modulo «work» acceso e il
// permesso di creare elementi di lavoro (element.write, come la board). Con il server MCP acceso
// compare anche quando ci sono proposte scritte da un assistente collegato, senza il
// pulsante per chiederne altre se la funzione non è pronta.
import { useState } from "react";
import { Link } from "@tanstack/react-router";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { aiApi } from "../../api/aiApi";
import { storiesAiApi, type AIStoryAccept, type AIStoryDecided, type AIStoryProposal } from "../../api/storiesAiApi";
import { moduleOn } from "../../modules";
import { useMe } from "../../shell";
import { Markdown } from "../../components/markdown";
import { ErrorNote } from "../../components/ui";
import { OriginBadge } from "./AiOrigin";
import { useT } from "../../i18n/react";
import type { Key } from "../../i18n/core";

const confCls: Record<string, string> = { alta: "text-ok", media: "text-fg", bassa: "text-flag" };

export function AiStoryProposals({ epic }: { epic: string }) {
  const t = useT();
  const qc = useQueryClient();
  const me = useMe();
  const perms = me.data?.active_tenant?.permissions ?? [];
  const canWork = perms.includes("*") || perms.includes("element.write");
  const status = useQuery({ queryKey: ["ai-status"], queryFn: aiApi.status, staleTime: 60_000, retry: false });
  const allowed = canWork && moduleOn(me.data, "work");
  const featureReady = allowed && status.data?.features?.stories === true;
  const ready = featureReady || (allowed && status.data?.mcp === true);
  const qk = ["ai-stories", epic];
  const open = useQuery({ queryKey: qk, queryFn: () => storiesAiApi.open(epic), enabled: ready, retry: false });
  const [picked, setPicked] = useState<Record<string, boolean>>({});
  const [drafts, setDrafts] = useState<Record<string, Draft>>({});
  const [done, setDone] = useState<AIStoryDecided | null>(null);
  const [skipped, setSkipped] = useState<number | null>(null);

  const propose = useMutation({
    mutationFn: () => storiesAiApi.propose(epic),
    onSuccess: (r) => {
      qc.setQueryData(qk, r);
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
        ? storiesAiApi.decide(epic, { discard: ids })
        : storiesAiApi.decide(epic, { accept: ids.map((id) => ({ id, ...drafts[id] })) });
    },
    onSuccess: (r) => {
      setDone(r);
      setPicked({});
      if (open.data) qc.setQueryData(qk, { ...open.data, proposals: r.proposals });
      if (r.created.length > 0) {
        void qc.invalidateQueries({ queryKey: ["links", epic] });
        void qc.invalidateQueries({ queryKey: ["work"] });
        void qc.invalidateQueries({ queryKey: ["element", epic] });
      }
    },
  });

  const props = open.data?.proposals ?? [];
  if (!ready || (!featureReady && props.length === 0 && !done)) return null;
  const n = props.filter((p) => picked[p.id]).length;
  const busy = propose.isPending || decide.isPending;
  const read = propose.data?.read;
  return (
    <section
      className="flex flex-col gap-2 border border-hair p-3"
      aria-label={t("ai.story.title")}
      data-testid="proposte-story"
    >
      <div className="flex flex-wrap items-center gap-2">
        <h3 className="label m-0 flex-1">{t("ai.story.title")}</h3>
        {featureReady && (
          <button type="button" className="btn py-1.5" disabled={busy} onClick={() => propose.mutate()}>
            <AiMark busy={propose.isPending} /> {props.length > 0 ? t("ai.story.again") : t("ai.story.propose")}
          </button>
        )}
      </div>
      {!featureReady && <p className="m-0 text-[12.5px] text-muted">{t("ai.origin.mcpOnly")}</p>}
      {featureReady && props.length === 0 && !propose.isPending && !done && (
        <p className="m-0 text-[12.5px] text-muted">{t("ai.story.help")}</p>
      )}
      {propose.isPending && (
        <p className="m-0 text-muted" role="status">
          {t("ai.story.working")}
        </p>
      )}
      <ErrorNote error={propose.error ?? decide.error ?? open.error} />
      {skipped !== null && !propose.isPending && (
        <p className="m-0 text-[12.5px] text-muted" role="status">
          {props.length === 0 ? t("ai.story.nothing") : t("ai.story.result", { n: props.length })}
          {read
            ? ` ${t("ai.story.read", { existing: read.existing, applications: read.applications, origin: read.origin.length > 0 ? read.origin.join(", ") : "—" })}`
            : ""}
          {skipped > 0 ? ` ${t("ai.story.skipped", { n: skipped })}` : ""}
        </p>
      )}
      {done && (
        <div className="flex flex-col gap-1 text-[13px]" role="status">
          {done.created.length > 0 && (
            <p className="m-0">
              {t("ai.story.created", { n: done.created.length })}{" "}
              {done.created.map((c, i) => (
                <span key={c.id}>
                  {i > 0 && ", "}
                  <Link to="/e/$key" params={{ key: c.story_key }} className="font-mono text-accent">
                    {c.story_key}
                  </Link>
                </span>
              ))}
            </p>
          )}
          {done.discarded > 0 && <p className="m-0 text-muted">{t("ai.story.discarded", { n: done.discarded })}</p>}
          {done.failed.map((f) => (
            <p key={f.id} className="m-0 text-danger">
              {t("ai.story.failed", { title: f.title, error: f.error })}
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
                withPoints={open.data?.points === true}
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
              {t("ai.story.create", { n })}
            </button>
            <button type="button" className="btn py-1.5" disabled={busy || n === 0} onClick={() => decide.mutate(true)}>
              {t("ai.story.discard")}
            </button>
          </div>
          <p className="m-0 text-[12px] text-muted">
            {open.data?.criteria === false ? t("ai.story.noteNoField") : t("ai.story.note")}
          </p>
        </>
      )}
    </section>
  );
}

// Draft: solo ciò che la persona ha cambiato.
type Draft = Omit<AIStoryAccept, "id">;

function ProposalItem({
  p,
  withPoints,
  picked,
  onPick,
  draft,
  onDraft,
}: {
  p: AIStoryProposal;
  withPoints: boolean;
  picked: boolean;
  onPick: (v: boolean) => void;
  draft: Draft;
  onDraft: (d: Draft) => void;
}) {
  const t = useT();
  const id = `proposta-story-${p.id}`;
  const [editing, setEditing] = useState(false);
  const title = draft.title ?? p.title;
  const criteria = draft.criteria ?? p.criteria;
  const desc = draft.description ?? p.description;
  const points = draft.no_points ? null : (draft.points ?? p.points);
  return (
    <li className="flex flex-col gap-1.5 border-b border-hair pb-3" data-testid="proposta-story">
      <div className="flex items-start gap-2">
        <input
          id={`${id}-scelta`}
          type="checkbox"
          className="mt-2.5"
          checked={picked}
          onChange={(e) => onPick(e.target.checked)}
          aria-label={t("ai.story.pick", { title })}
        />
        <div className="flex min-w-0 flex-1 flex-col gap-1">
          <label htmlFor={`${id}-titolo`} className="sr-only">
            {t("ai.story.titleLabel")}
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
              {t(`ai.story.confidence.${p.confidence}` as Key)}
            </span>
            <OriginBadge origin={p.origin} />
            {withPoints && points != null && (
              <span className="font-mono tabular">{t("ai.story.points", { n: points })}</span>
            )}
            {p.reason && <span className="min-w-0 break-words text-muted">{p.reason}</span>}
            <button
              type="button"
              className="btn ml-auto px-2 py-0.5 text-[12px]"
              aria-expanded={editing}
              aria-controls={`${id}-modifica`}
              onClick={() => setEditing((v) => !v)}
            >
              {editing ? t("ai.story.editDone") : t("ai.story.edit")}
            </button>
          </span>
        </div>
      </div>
      {editing ? (
        <div id={`${id}-modifica`} className="flex flex-col gap-2 pl-6">
          <label className="flex flex-col gap-1">
            <span className="label">{t("ai.story.criteria")}</span>
            <textarea
              className="field min-h-[6rem] font-mono text-[12.5px]"
              maxLength={8000}
              value={criteria}
              onChange={(e) => onDraft({ criteria: e.target.value })}
            />
            <span className="text-[12px] text-muted">{t("ai.story.criteriaHelp")}</span>
          </label>
          <label className="flex flex-col gap-1">
            <span className="label">{t("ai.story.description")}</span>
            <textarea
              className="field min-h-[3rem]"
              maxLength={4000}
              value={desc}
              onChange={(e) => onDraft({ description: e.target.value })}
            />
          </label>
          {withPoints && (
            <label className="flex flex-col gap-1">
              <span className="label">{t("ai.story.pointsLabel")}</span>
              <input
                type="number"
                className="field w-28"
                min={0}
                max={100}
                step="any"
                value={points ?? ""}
                onChange={(e) =>
                  onDraft(
                    e.target.value === ""
                      ? { no_points: true, points: undefined }
                      : { no_points: false, points: Number(e.target.value) },
                  )
                }
              />
            </label>
          )}
        </div>
      ) : (
        <div className="flex flex-col gap-1 pl-6 text-[12.5px] break-words">
          {desc && <p className="m-0 text-muted">{desc}</p>}
          <span className="label text-muted">{t("ai.story.criteria")}</span>
          <div className="min-w-0">
            <Markdown text={criteria} />
          </div>
        </div>
      )}
    </li>
  );
}
