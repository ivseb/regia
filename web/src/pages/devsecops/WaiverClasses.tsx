// Configurazione → Deroghe ed eccezioni (docs/waivers.md): le classi che dicono quanto dura una deroga, quante
// volte si rinnova, con quanto preavviso, chi la decide e se si ratifica in seduta. La condizione si scrive
// con il costruttore comune.
import { useMemo, useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { portfolioApi, type FactInfo } from "../../api";
import { Select } from "../../components/select";
import { PageHeader, useMe } from "../../shell";
import { EmptyState } from "../../components/emptyState";
import { ErrorNote, Loading } from "../../components/ui";
import { useT } from "../../i18n/react";
import { tr } from "../../i18n/core";
import { waiversApi, WAIVER_KINDS, type WaiverClass, type WaiverClassInput } from "../../api/waiversApi";
import { ConditionBuilder } from "../processEditor/ConditionBuilder";

/** I dati su cui una classe sceglie (deadlines.Case.Facts). */
const facts = (): FactInfo[] => [
  {
    key: "type",
    name: tr("waivers.fact.type"),
    kind: "text",
    values: ["requirement", "vulnerability", "remediation_plan"],
    source: "base",
  },
  {
    key: "severity",
    name: tr("waivers.fact.severity"),
    kind: "text",
    values: ["low", "medium", "high", "critical"],
    source: "base",
  },
  { key: "risk_level", name: tr("waivers.fact.risk_level"), kind: "text", source: "base" },
  { key: "criticality", name: tr("waivers.fact.criticality"), kind: "text", source: "base" },
  { key: "renewal", name: tr("waivers.fact.renewal"), kind: "number", source: "base" },
];

const blank = (): WaiverClassInput => ({
  key: "",
  name: "",
  applies_to: ["requirement"],
  condition: "",
  max_days: 90,
  max_renewals: 1,
  notice_days: 30,
  body_kind: "",
  ratify_in_meeting: false,
  source: "",
});

const toInput = (c: WaiverClass): WaiverClassInput => ({
  key: c.key,
  name: c.name,
  applies_to: c.applies_to,
  condition: c.condition,
  max_days: c.max_days,
  max_renewals: c.max_renewals,
  notice_days: c.notice_days,
  body_kind: c.body_kind ?? "",
  ratify_in_meeting: c.ratify_in_meeting,
  source: c.source,
  archived: c.archived,
});

export function DerogheClassiPage() {
  const t = useT();
  const list = useQuery({ queryKey: ["waiver-classes"], queryFn: waiversApi.classes });
  const [sel, setSel] = useState<string>("");
  const items = list.data?.items ?? [];
  // Gli stessi permessi del server: chi non li ha legge le classi senza comandi che finirebbero in un rifiuto.
  const perms = useMe().data?.active_tenant?.permissions ?? [];
  const canEdit = ["*", "tenant.admin", "process.admin", "devsecops.admin"].some((p) => perms.includes(p));
  return (
    <>
      <PageHeader
        path={t("waivers.classes.path")}
        title={t("waivers.classes.title")}
        aiuto={t("waivers.classes.intro")}
      />
      <div className="flex min-w-0 flex-col gap-5 px-4 pb-10 md:px-7" data-testid="deroghe-classi">
        <ErrorNote error={list.error} />
        {list.isPending && <Loading className="m-0 text-muted" />}
        {list.data && items.length === 0 && sel !== "new" && (
          <EmptyState
            title={t("waivers.classes.emptyTitle")}
            text={t(canEdit ? "waivers.classes.emptyText" : "waivers.classes.emptyTextRead")}
          />
        )}
        {items.map((c) => (
          <div key={c.id} className="flex min-w-0 flex-col gap-2 border border-hair p-3" data-testid="deroghe-classe">
            <button
              type="button"
              className="flex min-w-0 flex-wrap items-baseline gap-x-3 gap-y-1 bg-transparent p-0 text-left"
              aria-expanded={sel === c.id}
              onClick={() => setSel(sel === c.id ? "" : c.id)}
            >
              <span className="font-semibold">{c.name}</span>
              <span className="font-mono text-[12px] text-muted">{c.key}</span>
              <span className="text-[12.5px] text-muted">
                {t("waivers.classes.summary", { days: c.max_days, renewals: c.max_renewals, notice: c.notice_days })}
              </span>
              {c.archived && (
                <span className="border border-hair px-1.5 text-[11px] text-muted">
                  {t("waivers.classes.archived")}
                </span>
              )}
            </button>
            {sel === c.id && <Editor cls={c} canEdit={canEdit} onDone={() => setSel("")} />}
          </div>
        ))}
        {canEdit && sel === "new" && <Editor cls={null} canEdit onDone={() => setSel("")} />}
        {canEdit && sel !== "new" && (
          <button
            type="button"
            className="btn touch-44 self-start"
            onClick={() => setSel("new")}
            data-testid="deroghe-classe-nuova"
          >
            {t("waivers.classes.new")}
          </button>
        )}
      </div>
    </>
  );
}

function Editor({ cls, canEdit, onDone }: { cls: WaiverClass | null; canEdit: boolean; onDone: () => void }) {
  const t = useT();
  const qc = useQueryClient();
  const [d, setD] = useState<WaiverClassInput>(() => (cls ? toInput(cls) : blank()));
  const bodies = useQuery({ queryKey: ["bodies"], queryFn: portfolioApi.bodies });
  const kinds = bodies.data?.kinds ?? {};
  const patch = (p: Partial<WaiverClassInput>) => setD({ ...d, ...p });
  const save = useMutation({
    mutationFn: () => (cls ? waiversApi.saveClass(cls.id, d) : waiversApi.createClass(d)),
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: ["waiver-classes"] });
      onDone();
    },
  });
  const ok = d.key.trim() !== "" && d.name.trim() !== "" && d.applies_to.length > 0 && d.max_days > 0;
  const factList = useMemo(facts, []);
  const toggle = (k: string) =>
    patch({ applies_to: d.applies_to.includes(k) ? d.applies_to.filter((x) => x !== k) : [...d.applies_to, k] });
  return (
    <form
      className="flex min-w-0 flex-col gap-4 border-l-2 border-accent pl-3"
      onSubmit={(e) => {
        e.preventDefault();
        if (ok) save.mutate();
      }}
      data-testid="deroghe-classe-editor"
    >
      <fieldset disabled={!canEdit} className="m-0 flex min-w-0 flex-col gap-4 border-0 p-0">
        <div className="grid min-w-0 grid-cols-1 gap-3 md:grid-cols-2">
          <label className="flex min-w-0 flex-col gap-1">
            <span className="label">{t("waivers.classes.f.name")}</span>
            <input
              className="field"
              required
              maxLength={100}
              value={d.name}
              onChange={(e) => patch({ name: e.target.value })}
            />
          </label>
          <label className="flex min-w-0 flex-col gap-1">
            <span className="label">{t("waivers.classes.f.key")}</span>
            <input
              className="field font-mono"
              required
              disabled={!!cls}
              pattern="[a-z][a-z0-9_]*"
              value={d.key}
              onChange={(e) => patch({ key: e.target.value })}
            />
            <span className="text-[12px] text-muted">{t("waivers.classes.f.keyHint")}</span>
          </label>
        </div>
        <fieldset className="m-0 flex min-w-0 flex-wrap gap-x-5 gap-y-1 border-0 p-0">
          <legend className="label pb-1">{t("waivers.classes.f.appliesTo")}</legend>
          {WAIVER_KINDS.map((k) => (
            <label key={k} className="flex min-h-11 items-center gap-2 md:min-h-0">
              <input
                type="checkbox"
                className="size-4 accent-[var(--accent)]"
                checked={d.applies_to.includes(k)}
                onChange={() => toggle(k)}
              />
              {t(`waivers.kind.${k}`)}
            </label>
          ))}
        </fieldset>
        <div className="min-w-0">
          <ConditionBuilder
            label={t("waivers.classes.f.condition")}
            value={d.condition}
            onChange={(v) => patch({ condition: v })}
            facts={factList}
            empty={t("waivers.classes.f.always")}
          />
        </div>
        <div className="grid min-w-0 grid-cols-1 gap-3 sm:grid-cols-3">
          <label className="flex min-w-0 flex-col gap-1">
            <span className="label">{t("waivers.classes.f.maxDays")}</span>
            <input
              className="field tabular"
              type="number"
              min={1}
              max={3650}
              value={d.max_days}
              onChange={(e) => patch({ max_days: Number(e.target.value) })}
            />
          </label>
          <label className="flex min-w-0 flex-col gap-1">
            <span className="label">{t("waivers.classes.f.maxRenewals")}</span>
            <input
              className="field tabular"
              type="number"
              min={0}
              max={20}
              value={d.max_renewals}
              onChange={(e) => patch({ max_renewals: Number(e.target.value) })}
            />
          </label>
          <label className="flex min-w-0 flex-col gap-1">
            <span className="label">{t("waivers.classes.f.notice")}</span>
            <input
              className="field tabular"
              type="number"
              min={0}
              max={365}
              value={d.notice_days ?? 0}
              onChange={(e) => patch({ notice_days: Number(e.target.value) })}
            />
          </label>
        </div>
        <div className="grid min-w-0 grid-cols-1 gap-3 md:grid-cols-2">
          <label className="flex min-w-0 flex-col gap-1">
            <span className="label">{t("waivers.classes.f.body")}</span>
            <Select className="field" value={d.body_kind} onChange={(e) => patch({ body_kind: e.target.value })}>
              <option value="">{t("waivers.classes.f.bodyNone")}</option>
              {Object.entries(kinds).map(([k, v]) => (
                <option key={k} value={k}>
                  {v}
                </option>
              ))}
            </Select>
          </label>
          <label className="flex min-w-0 flex-col gap-1">
            <span className="label">{t("waivers.classes.f.source")}</span>
            <input
              className="field"
              maxLength={300}
              value={d.source}
              placeholder={t("waivers.classes.f.sourceHint")}
              onChange={(e) => patch({ source: e.target.value })}
            />
          </label>
        </div>
        <label className="flex min-h-11 items-start gap-2 md:min-h-0">
          <input
            type="checkbox"
            className="mt-1 size-4 accent-[var(--accent)]"
            checked={d.ratify_in_meeting}
            onChange={(e) => patch({ ratify_in_meeting: e.target.checked })}
          />
          <span className="flex flex-col">
            <span>{t("waivers.classes.f.ratify")}</span>
            <span className="text-[12.5px] text-muted">{t("waivers.classes.f.ratifyHint")}</span>
          </span>
        </label>
        {cls && (
          <label className="flex min-h-11 items-center gap-2 md:min-h-0">
            <input
              type="checkbox"
              className="size-4 accent-[var(--accent)]"
              checked={!!d.archived}
              onChange={(e) => patch({ archived: e.target.checked })}
            />
            {t("waivers.classes.f.archive")}
          </label>
        )}
      </fieldset>
      <ErrorNote error={save.error} />
      {canEdit && (
        <div className="flex flex-wrap gap-2">
          <button
            type="submit"
            className="btn btn-primary touch-44"
            disabled={!ok || save.isPending}
            data-testid="deroghe-classe-salva"
          >
            {t("waivers.classes.save")}
          </button>
          <button type="button" className="btn touch-44" onClick={onDone}>
            {t("waivers.scadenze.p.cancel")}
          </button>
        </div>
      )}
    </form>
  );
}
