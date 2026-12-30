// Impatti proposti dall'AI nella sezione «Analisi tecnica» della richiesta (funzione «impacts»):
// la persona chiede le proposte, sceglie quali creare (anche cambiando il tipo di intervento) e
// scarta le altre. Serve il permesso di creare gli impatti della richiesta (can_edit dell'analisi) e
// l'architettura accesa. Le proposte già scritte (da Discovery, da un assistente collegato) si vedono
// anche con l'AI spenta, senza i pulsanti per chiederne altre.
import { useState } from "react";
import { AiMark } from "../../components/AiMark";
import { Link } from "@tanstack/react-router";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { aiApi } from "../../api/aiApi";
import {
  impactsAiApi,
  type AIImpactDecided,
  type AIImpactProposal,
  type AIImpactProposals,
  type ImpactSource,
} from "../../api/impactsAiApi";
import { moduleOn } from "../../modules";
import { useMe } from "../../shell";
import { Select } from "../../components/select";
import { CHANGE_KINDS, ErrorNote } from "../../components/ui";
import { OriginBadge } from "./AiOrigin";
import { ImpactChanges } from "./ImpactChanges";
import { useT } from "../../i18n/react";
import type { Key } from "../../i18n/core";

const confCls: Record<string, string> = {
  high: "text-ok",
  medium: "text-fg",
  low: "text-flag",
};

export function AiImpactProposals({
  request,
  canEdit,
  onCreated,
}: {
  request: string;
  canEdit: boolean;
  onCreated: () => void;
}) {
  const t = useT();
  const qc = useQueryClient();
  const me = useMe();
  const status = useQuery({
    queryKey: ["ai-status"],
    queryFn: aiApi.status,
    staleTime: 60_000,
    retry: false,
  });
  const allowed = canEdit && moduleOn(me.data, "architecture");
  const featureReady = allowed && status.data?.features?.impacts === true;
  const qk = ["ai-impacts", request];
  const open = useQuery({
    queryKey: qk,
    queryFn: () => impactsAiApi.open(request),
    enabled: allowed,
    retry: false,
  });
  const [picked, setPicked] = useState<Record<string, boolean>>({});
  const [kinds, setKinds] = useState<Record<string, string>>({});
  const [done, setDone] = useState<AIImpactDecided | null>(null);
  const [skipped, setSkipped] = useState<number | null>(null);

  const propose = useMutation({
    mutationFn: () => impactsAiApi.propose(request),
    onSuccess: (r) => {
      qc.setQueryData(qk, r);
      setPicked({});
      setKinds({});
      setDone(null);
      setSkipped(r.skipped ?? 0);
    },
  });
  const decide = useMutation({
    mutationFn: (discard: boolean) => {
      const ids = (open.data?.proposals ?? []).filter((p) => picked[p.id]).map((p) => p.id);
      return discard
        ? impactsAiApi.decide(request, { discard: ids })
        : impactsAiApi.decide(request, {
            accept: ids.map((id) => (kinds[id] ? { id, change_kind: kinds[id] } : { id })),
          });
    },
    onSuccess: (r) => {
      setDone(r);
      setPicked({});
      if (open.data) qc.setQueryData(qk, { ...open.data, proposals: r.proposals });
      if (r.created.length > 0) onCreated();
    },
  });

  const props = open.data?.proposals ?? [];
  if (!allowed || (!featureReady && props.length === 0 && !done)) return null;
  const n = props.filter((p) => picked[p.id]).length;
  const busy = propose.isPending || decide.isPending;
  return (
    <section
      id="impatti-proposti"
      className="flex scroll-mt-4 flex-col gap-2 border border-hair p-3"
      aria-label={t("ai.impacts.title")}
      data-testid="impact-proposals"
    >
      <div className="flex flex-wrap items-center gap-2">
        <h3 className="label m-0 flex-1">{t("ai.impacts.title")}</h3>
        {featureReady && (
          <button type="button" className="btn py-1.5" disabled={busy} onClick={() => propose.mutate()}>
            <AiMark busy={propose.isPending} /> {props.length > 0 ? t("ai.impacts.again") : t("ai.impacts.propose")}
          </button>
        )}
      </div>
      {!featureReady && props.some((p) => p.origin === "mcp") && (
        <p className="m-0 text-[12.5px] text-muted">{t("ai.origin.mcpOnly")}</p>
      )}
      {featureReady && props.length === 0 && !propose.isPending && !done && (
        <p className="m-0 text-[12.5px] text-muted">{t("ai.impacts.help")}</p>
      )}
      {propose.isPending && (
        <p className="m-0 text-muted" role="status">
          {t("ai.impacts.working")}
        </p>
      )}
      <ErrorNote error={propose.error ?? decide.error ?? open.error} />
      {skipped !== null && !propose.isPending && (
        <p className="m-0 text-[12.5px] text-muted" role="status">
          {props.length === 0 ? t("ai.impacts.nothing") : t("ai.impacts.result", { n: props.length })}
          {propose.data?.read ? ` ${t("ai.impacts.read", propose.data.read)}` : ""}
          {skipped > 0 ? ` ${t("ai.impacts.skipped", { n: skipped })}` : ""}
        </p>
      )}
      {done && (
        <div className="flex flex-col gap-1 text-[13px]" role="status">
          {done.created.length > 0 && (
            <p className="m-0">
              {t("ai.impacts.created", { n: done.created.length })}{" "}
              {done.created.map((c, i) => (
                <span key={c.id}>
                  {i > 0 && ", "}
                  <Link to="/e/$key" params={{ key: c.impact_key }} className="font-mono text-accent">
                    {c.impact_key}
                  </Link>{" "}
                  {c.application}
                </span>
              ))}
            </p>
          )}
          {done.discarded > 0 && <p className="m-0 text-muted">{t("ai.impacts.discarded", { n: done.discarded })}</p>}
          {done.failed.map((f) => (
            <p key={f.id} className="m-0 text-danger">
              {t("ai.impacts.failed", { app: f.application, error: f.error })}
            </p>
          ))}
        </div>
      )}
      {props.length > 0 && (
        <>
          <ul className="m-0 flex list-none flex-col gap-2 p-0">
            {props.map((p) => (
              <ProposalItem
                key={p.id}
                p={p}
                request={request}
                canAsk={featureReady}
                onSaved={(r) => qc.setQueryData(qk, r)}
                picked={!!picked[p.id]}
                onPick={(v) => setPicked((s) => ({ ...s, [p.id]: v }))}
                kind={kinds[p.id] ?? p.change_kind}
                onKind={(k) => setKinds((s) => ({ ...s, [p.id]: k }))}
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
              {t("ai.impacts.create", { n })}
            </button>
            <button type="button" className="btn py-1.5" disabled={busy || n === 0} onClick={() => decide.mutate(true)}>
              {t("ai.impacts.discard")}
            </button>
          </div>
          <p className="m-0 text-[12px] text-muted">{t("ai.impacts.note")}</p>
        </>
      )}
    </section>
  );
}

function sourceText(t: ReturnType<typeof useT>, s: ImpactSource): string {
  const name = t(`ai.impacts.source.${s.kind}` as Key);
  return s.detail ? `${name}: ${s.detail}` : name;
}

function ProposalItem({
  p,
  request,
  canAsk,
  onSaved,
  picked,
  onPick,
  kind,
  onKind,
}: {
  p: AIImpactProposal;
  request: string;
  canAsk: boolean;
  onSaved: (r: AIImpactProposals) => void;
  picked: boolean;
  onPick: (v: boolean) => void;
  kind: string;
  onKind: (k: string) => void;
}) {
  const t = useT();
  const id = `proposta-impatto-${p.id}`;
  // Viene da ciò che le persone hanno controllato in Discovery: non è una stima del modello né l'analisi fatta all'invio.
  const fromDiscovery = p.sources.length > 0 && p.sources.every((s) => s.kind === "discovery");
  return (
    <li className="flex items-start gap-2 border-b border-hair pb-2" data-testid="impact-proposal">
      <input id={id} type="checkbox" className="mt-1" checked={picked} onChange={(e) => onPick(e.target.checked)} />
      <div className="flex min-w-0 flex-1 flex-col gap-1">
        <label htmlFor={id} className="flex flex-wrap items-baseline gap-x-2">
          <span className="font-medium">{p.application}</span>
          <span className="font-mono text-[12px] text-muted">{p.code ?? p.application_key}</span>
          <span className="text-[12px] text-muted">· {p.team ?? t("ai.impacts.noTeam")}</span>
        </label>
        {!fromDiscovery && (
          <span className="flex flex-wrap items-center gap-x-2 text-[12px]">
            <span className={confCls[p.confidence] ?? "text-muted"}>
              {t(`ai.impacts.confidence.${p.confidence}` as Key)}
            </span>
            <OriginBadge origin={p.origin} />
            {p.at_submit && (
              <span
                className="border border-rule px-1.5 text-[12px] whitespace-nowrap text-muted"
                title={t("ai.intake.badgeTitle")}
                data-testid="origine-invio"
              >
                {t("ai.intake.badge")}
              </span>
            )}
          </span>
        )}
        <ImpactChanges request={request} p={p} canAsk={canAsk} onSaved={onSaved} />
        <span className="text-[12px] break-words text-muted">
          {t("ai.impacts.sources")} {p.sources.map((s) => sourceText(t, s)).join(" · ")}
        </span>
        <Select
          aria-label={t("ai.impacts.kind", { app: p.application })}
          className="field w-48 py-1 text-[12.5px]"
          value={kind}
          onChange={(e) => onKind(e.target.value)}
        >
          {Object.entries(CHANGE_KINDS).map(([k, v]) => (
            <option key={k} value={k}>
              {v}
            </option>
          ))}
        </Select>
      </div>
    </li>
  );
}
