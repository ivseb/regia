// Una campagna di revisione degli accessi: perimetro e revisori in bozza, avanzamento, voci da
// decidere, revoche da applicare o da fare fuori da Regia, chiusura con l'evidenza e storico.
import { useMemo, useState } from "react";
import { Link, useNavigate } from "@tanstack/react-router";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { PageHeader } from "../../shell";
import { ErrorNote, Loading, SectionTitle } from "../../ui";
import { Select } from "../../select";
import { useT } from "../../i18n/react";
import { fmtDate, fmtDateTime } from "../../i18n/format";
import { api } from "../../api";
import { accessApi, OPEN_OUTCOMES, progress, type Campaign, type Item, type ItemFilter } from "../../accessApi";
import { ConfirmButton, KV } from "../adminUi";
import { DecideButtons, DecisionChip, DueText, ItemHints, OutcomeChip, ReviewsNav, StatusChip, itemTitle } from "./ui";
import { Markdown } from "../../markdown";

export function CampaignPage({ number }: { number: string }) {
  const t = useT();
  const c = useQuery({ queryKey: ["access", "campaign", number], queryFn: () => accessApi.campaign(number) });
  return (
    <>
      <PageHeader path={t("accessi.path")} title={c.data ? c.data.title : t("accessi.title")} />
      <ReviewsNav active="campagna" />
      <div className="flex max-w-[1100px] flex-col gap-6 px-4 py-4 md:px-7">
        {c.isPending && <Loading />}
        <ErrorNote error={c.error} />
        {c.data && <CampaignBody c={c.data} />}
      </div>
    </>
  );
}

function CampaignBody({ c }: { c: Campaign }) {
  const t = useT();
  const qc = useQueryClient();
  const nav = useNavigate();
  const refresh = () => void qc.invalidateQueries({ queryKey: ["access"] });
  const launch = useMutation({ mutationFn: () => accessApi.launch(c.number), onSuccess: refresh });
  const close = useMutation({ mutationFn: () => accessApi.close(c.number), onSuccess: refresh });
  const remove = useMutation({
    mutationFn: () => accessApi.remove(c.number),
    onSuccess: () => {
      refresh();
      nav({ to: "/configurazione/revisioni-accessi" });
    },
  });
  const autoN = (c.counts.auto_keep ?? 0) + (c.counts.auto_revoke ?? 0);
  const open = c.counts.to_apply + c.counts.idp_todo + c.counts.app_requested + c.counts.failed;
  return (
    <>
      <div className="flex flex-col gap-2">
        <span className="flex flex-wrap items-center gap-2">
          <span className="font-mono text-[12px] text-muted">{t("accessi.number", { n: c.number })}</span>
          <StatusChip c={c} />
          <span className="text-[12.5px] text-muted">{t(`accessi.kind.${c.kind}`)}</span>
        </span>
        {c.description && (
          <div className="max-w-3xl">
            <Markdown text={c.description} />
          </div>
        )}
      </div>
      <section className="grid grid-cols-1 gap-x-8 md:grid-cols-2">
        <dl className="m-0">
          <KV label={t("accessi.field.due")}>
            <DueText due={c.due_on} status={c.status} />
          </KV>
          <KV label={t("accessi.field.reminder")}>{t("accessi.field.reminderValue", { count: c.reminder_days })}</KV>
          <KV label={t("accessi.field.undecided")}>{t(`accessi.undecided.${c.undecided}`)}</KV>
          <KV label={t("accessi.field.reviewer")}>{c.default_reviewer?.name ?? t("accessi.form.reviewerNone")}</KV>
        </dl>
        <dl className="m-0">
          {c.launched_at && (
            <KV label={t("accessi.field.launched")}>
              {t("accessi.field.byOn", { name: c.launched_by?.name ?? "", date: fmtDateTime(c.launched_at) })}
            </KV>
          )}
          {c.closed_at && (
            <KV label={t("accessi.field.closed")}>
              {t("accessi.field.byOn", { name: c.closed_by?.name ?? "", date: fmtDateTime(c.closed_at) })}
            </KV>
          )}
          {c.status !== "draft" && (
            <KV label={t("accessi.field.progress")}>
              {autoN > 0
                ? t("lavoro.minori.accessi.progressChiusa", {
                    done: c.counts.total - autoN,
                    auto: autoN,
                    total: c.counts.total,
                  })
                : t("accessi.progress", {
                    pct: progress(c.counts),
                    done: c.counts.total - c.counts.pending,
                    total: c.counts.total,
                  })}
            </KV>
          )}
          {c.status !== "draft" && (
            <KV label={t("accessi.field.outcomes")}>
              {autoN > 0
                ? t("lavoro.minori.accessi.esitiChiusa", {
                    keep: c.counts.keep - c.counts.auto_keep,
                    revoke: c.counts.revoke - c.counts.auto_revoke,
                    autoKeep: c.counts.auto_keep,
                    autoRevoke: c.counts.auto_revoke,
                    open,
                  })
                : t("accessi.field.outcomesValue", { keep: c.counts.keep, revoke: c.counts.revoke, open })}
            </KV>
          )}
          {c.status === "closed" && (
            <KV label={t("accessi.field.evidence")}>
              {c.evidence.length > 0 ? (
                <span className="flex flex-wrap gap-2">
                  {c.evidence.map((e) => (
                    <Link key={e.key} to="/e/$key" params={{ key: e.key }} className="font-mono text-[12.5px]">
                      {e.key}
                    </Link>
                  ))}
                </span>
              ) : (
                <span className="text-muted">{c.evidence_note || t("accessi.field.noEvidence")}</span>
              )}
            </KV>
          )}
        </dl>
      </section>
      {c.status === "draft" && c.can_manage && <DraftScope c={c} onSaved={refresh} />}
      <ErrorNote error={launch.error ?? close.error ?? remove.error} />
      {c.can_manage && (
        <div className="flex flex-wrap gap-2">
          {c.status === "draft" && (
            <>
              <ConfirmButton
                label={t("accessi.action.launch")}
                confirm={t("accessi.action.launchConfirm")}
                pending={launch.isPending}
                onConfirm={() => launch.mutate()}
              />
              <ConfirmButton
                label={t("accessi.action.delete")}
                confirm={t("accessi.action.deleteConfirm")}
                danger
                pending={remove.isPending}
                onConfirm={() => remove.mutate()}
              />
            </>
          )}
          {c.status === "open" && (
            <ConfirmButton
              label={t("accessi.action.close")}
              confirm={
                c.counts.pending > 0
                  ? t(`accessi.action.closeConfirm.${c.undecided}`, { count: c.counts.pending })
                  : t("accessi.action.closeConfirmNone")
              }
              danger={c.undecided === "revoke" && c.counts.pending > 0}
              pending={close.isPending}
              onConfirm={() => close.mutate()}
            />
          )}
          {c.status !== "draft" && (
            <a className="btn" href={accessApi.exportURL(c.number)} download>
              {t("accessi.action.export")}
            </a>
          )}
        </div>
      )}
      {c.status !== "draft" && <Items key={c.status} c={c} />}
    </>
  );
}

/** Che cosa verrà rivisto e da chi, prima del lancio: le voci scelte e i revisori. */
function DraftSummary({ c }: { c: Campaign }) {
  const t = useT();
  const apps = useQuery({
    queryKey: ["access", "apps"],
    queryFn: accessApi.applications,
    enabled: c.kind === "applications",
  });
  const groups = useQuery({
    queryKey: ["groups-public"],
    queryFn: accessApi.groups,
    enabled: c.kind === "regia" && c.scope.groups.length > 0,
  });
  const appName = (ref: string) => {
    const a = (apps.data?.items ?? []).find((x) => x.id === ref || x.key === ref);
    return a ? a.title : ref;
  };
  const groupName = (id: string) => (groups.data?.items ?? []).find((g) => g.id === id)?.name ?? id;
  const reviewer = c.default_reviewer?.name ?? t("accessi.form.reviewerNone");
  return (
    <div
      className="flex flex-col gap-1.5 border-l-2 border-rule pl-3"
      aria-label={t("lavoro.minori.accessi.bozzaTitolo")}
    >
      <SectionTitle>{t("lavoro.minori.accessi.bozzaTitolo")}</SectionTitle>
      {c.kind === "regia" ? (
        <>
          <p className="m-0">{t("lavoro.minori.accessi.bozzaVoci")}</p>
          <ul className="m-0 flex list-disc flex-col gap-0.5 pl-5">
            {c.scope.parts.map((p) => (
              <li key={p}>{t(`accessi.part.${p}`)}</li>
            ))}
          </ul>
          {c.scope.parts.length === 0 && (
            <p className="m-0 text-danger">{t("lavoro.minori.accessi.bozzaNessunaVoce")}</p>
          )}
          <p className="m-0 text-[12.5px] text-muted">
            {c.scope.roles.length > 0
              ? t("lavoro.minori.accessi.bozzaSoloRuoli", { roles: c.scope.roles.join(", ") })
              : t("lavoro.minori.accessi.bozzaTuttiRuoli")}{" "}
            {c.scope.groups.length > 0
              ? t("lavoro.minori.accessi.bozzaSoloGruppi", { groups: c.scope.groups.map(groupName).join(", ") })
              : t("lavoro.minori.accessi.bozzaTuttiGruppi")}
          </p>
        </>
      ) : (
        <>
          <p className="m-0">{t("lavoro.minori.accessi.bozzaApplicazioni", { count: c.scope.applications.length })}</p>
          <ul className="m-0 flex list-disc flex-col gap-0.5 pl-5">
            {c.scope.applications.map((a) => (
              <li key={a}>{appName(a)}</li>
            ))}
          </ul>
          {c.scope.applications.length === 0 && (
            <p className="m-0 text-danger">{t("lavoro.minori.accessi.bozzaNessunaApp")}</p>
          )}
        </>
      )}
      <p className="m-0 text-[12.5px] text-muted">
        {t("lavoro.minori.accessi.bozzaRevisori", { name: reviewer })}{" "}
        {t("lavoro.minori.accessi.bozzaRegola", { rule: t(`accessi.undecided.${c.undecided}`).toLowerCase() })}
      </p>
    </div>
  );
}

/** Perimetro e revisori della bozza: si cambiano fino al lancio. */
function DraftScope({ c, onSaved }: { c: Campaign; onSaved: () => void }) {
  const t = useT();
  const members = useQuery({ queryKey: ["members"], queryFn: api.members });
  const groups = useQuery({ queryKey: ["groups-public"], queryFn: accessApi.groups });
  const [group, setGroup] = useState("");
  const [who, setWho] = useState("");
  const [externals, setExternals] = useState(c.reviewers.externals ?? "");
  const save = useMutation({
    mutationFn: (reviewers: Record<string, string>) => accessApi.update(c.number, { reviewers }),
    onSuccess: onSaved,
  });
  const names = new Map((members.data?.items ?? []).map((m) => [m.id, m.display_name]));
  const groupNames = new Map((groups.data?.items ?? []).map((g) => [g.id, g.name]));
  const entries = Object.entries(c.reviewers).filter(
    ([k]) => k.startsWith("group:") || k.startsWith("app:") || k.startsWith("role:"),
  );
  return (
    <section className="flex max-w-[720px] flex-col gap-3">
      <DraftSummary c={c} />
      <SectionTitle>{t("accessi.draft.reviewers")}</SectionTitle>
      <p className="m-0 text-[12.5px] text-muted">
        {c.kind === "regia" ? t("accessi.form.reviewerHelpRegia") : t("accessi.form.reviewerHelpApps")}
      </p>
      {c.kind === "regia" && (
        <>
          <ul className="m-0 flex list-none flex-col p-0">
            {entries.map(([k, v]) => (
              <li key={k} className="flex items-center gap-2 border-b border-hair py-1.5">
                <span className="flex-1">
                  {t("accessi.draft.groupReviewer", {
                    group: groupNames.get(k.slice(6)) ?? k,
                    name: c.reviewer_names[k] ?? names.get(v) ?? v,
                  })}
                </span>
                <button
                  type="button"
                  className="text-[12px] text-muted underline hover:text-danger"
                  onClick={() => {
                    const next = { ...c.reviewers };
                    delete next[k];
                    save.mutate(next);
                  }}
                >
                  {t("configurazione.common.togli2")}
                </button>
              </li>
            ))}
          </ul>
          <form
            className="flex flex-wrap gap-2"
            onSubmit={(e) => {
              e.preventDefault();
              if (group && who) save.mutate({ ...c.reviewers, ["group:" + group]: who });
            }}
          >
            <Select
              className="field min-w-0 flex-1"
              aria-label={t("configurazione.common.gruppo")}
              value={group}
              onChange={(e) => setGroup(e.target.value)}
            >
              <option value="">{t("accessi.draft.pickGroup")}</option>
              {(groups.data?.items ?? []).map((g) => (
                <option key={g.id} value={g.id}>
                  {g.name}
                </option>
              ))}
            </Select>
            <Select
              className="field min-w-0 flex-1"
              aria-label={t("accessi.field.reviewer")}
              value={who}
              onChange={(e) => setWho(e.target.value)}
            >
              <option value="">{t("accessi.draft.pickPerson")}</option>
              {(members.data?.items ?? []).map((m) => (
                <option key={m.id} value={m.id}>
                  {m.display_name}
                </option>
              ))}
            </Select>
            <button className="btn py-1.5" disabled={!group || !who || save.isPending}>
              {t("configurazione.common.aggiungi")}
            </button>
          </form>
          <label className="flex flex-col gap-1">
            <span className="label">{t("accessi.draft.externals")}</span>
            <Select
              className="field max-w-sm"
              value={externals}
              onChange={(e) => {
                setExternals(e.target.value);
                const next = { ...c.reviewers };
                if (e.target.value) next.externals = e.target.value;
                else delete next.externals;
                save.mutate(next);
              }}
            >
              <option value="">{t("accessi.draft.sameAsDefault")}</option>
              {(members.data?.items ?? []).map((m) => (
                <option key={m.id} value={m.id}>
                  {m.display_name}
                </option>
              ))}
            </Select>
          </label>
        </>
      )}
      <ErrorNote error={save.error} />
    </section>
  );
}

function Items({ c }: { c: Campaign }) {
  const t = useT();
  const qc = useQueryClient();
  const [f, setF] = useState<ItemFilter>({ decision: c.status === "open" ? "pending" : "" });
  const [sel, setSel] = useState<string[]>([]);
  const [note, setNote] = useState("");
  const [reviewer, setReviewer] = useState("");
  const items = useQuery({ queryKey: ["access", "items", c.number, f], queryFn: () => accessApi.items(c.number, f) });
  const members = useQuery({ queryKey: ["members"], queryFn: api.members, enabled: c.can_manage });
  const done = () => {
    setSel([]);
    setNote("");
    void qc.invalidateQueries({ queryKey: ["access"] });
  };
  const decide = useMutation({
    mutationFn: (v: { ids: string[]; d: "keep" | "revoke"; note: string }) =>
      accessApi.decide(c.number, v.ids, v.d, v.note),
    onSuccess: done,
  });
  const apply = useMutation({ mutationFn: () => accessApi.apply(c.number, sel), onSuccess: done });
  const resolve = useMutation({ mutationFn: () => accessApi.resolve(c.number, sel, note), onSuccess: done });
  const reassign = useMutation({ mutationFn: () => accessApi.reassign(c.number, sel, reviewer), onSuccess: done });
  const list = useMemo(() => items.data?.items ?? [], [items.data]);
  const chosen = list.filter((i) => sel.includes(i.id));
  const canKeepAll = chosen.length > 0 && chosen.every((i) => i.can_decide);
  const toApply = chosen.filter((i) => i.outcome === "to_apply" || i.outcome === "failed");
  const outside = chosen.filter((i) => i.outcome === "idp_todo" || i.outcome === "app_requested");
  const toggle = (id: string, on: boolean) => setSel(on ? [...sel, id] : sel.filter((x) => x !== id));
  return (
    <section className="flex flex-col gap-3" aria-label={t("accessi.items.title")}>
      <SectionTitle aside={<span className="font-mono text-[11.5px] text-muted tabular">{list.length}</span>}>
        {t("accessi.items.title")}
      </SectionTitle>
      <div className="flex flex-wrap gap-2">
        <input
          className="field min-w-0 flex-1"
          type="search"
          aria-label={t("accessi.items.search")}
          placeholder={t("accessi.items.search")}
          value={f.q ?? ""}
          onChange={(e) => setF({ ...f, q: e.target.value })}
        />
        <Select
          className="field w-44"
          aria-label={t("accessi.items.decision")}
          value={f.decision ?? ""}
          onChange={(e) => setF({ ...f, decision: e.target.value })}
        >
          <option value="">{t("accessi.items.allDecisions")}</option>
          <option value="pending">{t("accessi.decision.pending")}</option>
          <option value="keep">{t("accessi.decision.keep")}</option>
          <option value="revoke">{t("accessi.decision.revoke")}</option>
        </Select>
        <Select
          className="field w-48"
          aria-label={t("accessi.items.outcome")}
          value={f.outcome ?? ""}
          onChange={(e) => setF({ ...f, outcome: e.target.value })}
        >
          <option value="">{t("accessi.items.allOutcomes")}</option>
          <option value="open">{t("accessi.items.openOutcomes")}</option>
          {OPEN_OUTCOMES.map((o) => (
            <option key={o} value={o}>
              {t(`accessi.outcome.${o}`)}
            </option>
          ))}
        </Select>
        {c.can_manage && c.counts.unassigned > 0 && (
          <button
            type="button"
            className="btn py-1"
            onClick={() => setF({ ...f, reviewer: f.reviewer === "none" ? "" : "none" })}
          >
            {t("accessi.items.unassigned", { count: c.counts.unassigned })}
          </button>
        )}
      </div>
      {chosen.length > 0 && (
        <div
          className="flex flex-col gap-2 border border-hair bg-sel/40 p-3"
          role="region"
          aria-label={t("accessi.items.bulk")}
        >
          <span className="text-[12.5px]">{t("accessi.items.selected", { count: chosen.length })}</span>
          <div className="flex flex-wrap items-center gap-2">
            {canKeepAll && (
              <button
                type="button"
                className="btn py-1"
                disabled={decide.isPending}
                onClick={() => decide.mutate({ ids: sel, d: "keep", note: "" })}
              >
                {t("accessi.decide.keepAll")}
              </button>
            )}
            {c.can_manage && toApply.length > 0 && (
              <button type="button" className="btn py-1" disabled={apply.isPending} onClick={() => apply.mutate()}>
                {t("accessi.items.apply", { count: toApply.length })}
              </button>
            )}
            {c.can_manage && c.status === "open" && (
              <>
                <Select
                  className="field w-52"
                  aria-label={t("accessi.items.reassignTo")}
                  value={reviewer}
                  onChange={(e) => setReviewer(e.target.value)}
                >
                  <option value="">{t("accessi.items.reassignTo")}</option>
                  {(members.data?.items ?? []).map((m) => (
                    <option key={m.id} value={m.id}>
                      {m.display_name}
                    </option>
                  ))}
                </Select>
                <button
                  type="button"
                  className="btn py-1"
                  disabled={!reviewer || reassign.isPending}
                  onClick={() => reassign.mutate()}
                >
                  {t("accessi.items.reassign")}
                </button>
              </>
            )}
          </div>
          {outside.length > 0 && (
            <form
              className="flex flex-wrap gap-2"
              onSubmit={(e) => {
                e.preventDefault();
                if (note.trim()) resolve.mutate();
              }}
            >
              <input
                className="field min-w-0 flex-1"
                aria-label={t("accessi.items.doneNote")}
                placeholder={t("accessi.items.doneNote")}
                value={note}
                onChange={(e) => setNote(e.target.value)}
              />
              <button className="btn py-1" disabled={!note.trim() || resolve.isPending}>
                {t("accessi.items.markDone", { count: outside.length })}
              </button>
            </form>
          )}
          <ErrorNote error={decide.error ?? apply.error ?? resolve.error ?? reassign.error} />
        </div>
      )}
      {items.isPending && <Loading />}
      <ErrorNote error={items.error} />
      {items.data && list.length === 0 && <p className="m-0 text-muted">{t("accessi.items.empty")}</p>}
      <ul className="m-0 flex list-none flex-col p-0">
        {list.map((it) => (
          <ItemRow
            key={it.id}
            it={it}
            checked={sel.includes(it.id)}
            onCheck={(on) => toggle(it.id, on)}
            pending={decide.isPending}
            onDecide={(d, n) => decide.mutate({ ids: [it.id], d, note: n })}
          />
        ))}
      </ul>
    </section>
  );
}

export function ItemRow({
  it,
  checked,
  onCheck,
  onDecide,
  pending,
  showCampaign,
}: {
  it: Item;
  checked?: boolean;
  onCheck?: (on: boolean) => void;
  onDecide: (d: "keep" | "revoke", note: string) => void;
  pending: boolean;
  showCampaign?: boolean;
}) {
  const t = useT();
  return (
    <li className="flex items-start gap-3 border-b border-hair py-2.5">
      {onCheck && (
        <input
          type="checkbox"
          className="mt-1"
          checked={checked}
          onChange={(e) => onCheck(e.target.checked)}
          aria-label={t("accessi.items.select", { subject: it.subject })}
        />
      )}
      <div className="grid min-w-0 flex-1 grid-cols-1 gap-x-4 gap-y-1 md:grid-cols-[minmax(0,1fr)_14rem]">
        <div className="flex min-w-0 flex-col gap-0.5">
          {showCampaign && (
            <Link
              to="/configurazione/revisioni-accessi/$number"
              params={{ number: String(it.campaign_number) }}
              className="text-[12px] text-muted no-underline hover:underline"
            >
              {t("accessi.number", { n: it.campaign_number })} {it.campaign_title}
            </Link>
          )}
          <span className="min-w-0 break-words">
            <span className="font-semibold">{it.subject}</span> <span className="text-muted">·</span> {itemTitle(t, it)}
          </span>
          <ItemHints it={it} />
          {it.note && <span className="text-[12.5px]">«{it.note}»</span>}
          {it.outcome_note && (
            <span className="text-[12.5px] text-muted">
              {t("accessi.items.outcomeNote", { note: it.outcome_note })}
            </span>
          )}
          {it.decided_by && it.decided_at && (
            <span className="text-[11.5px] text-muted">
              {t("accessi.items.decidedBy", { name: it.decided_by.name, date: fmtDate(it.decided_at) })}
            </span>
          )}
        </div>
        <div className="flex flex-col items-start gap-1.5">
          <span className="flex flex-wrap gap-1">
            <DecisionChip it={it} />
            <OutcomeChip it={it} />
          </span>
          {it.reviewer && !showCampaign && (
            <span className="text-[11.5px] text-muted">{t("accessi.items.reviewer", { name: it.reviewer.name })}</span>
          )}
          {!it.reviewer && <span className="text-[11.5px] text-flag">{t("accessi.items.noReviewer")}</span>}
          {it.can_decide && <DecideButtons pending={pending} onDecide={onDecide} />}
        </div>
      </div>
    </li>
  );
}
