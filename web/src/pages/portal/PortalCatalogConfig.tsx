// Configurazione → Portale: il catalogo delle voci, l'editor visivo del modulo di ciascuna (passi, campi, testi,
// condizioni di visibilità) con l'anteprima dal vivo, e le regole di instradamento «se… allora assegna…».
// «Modifica → anteprima → pubblica»: il modulo si salva in bozza e il richiedente vede solo quello pubblicato.
import { OwnerLine } from "../../components/OwnersUi";
import { EntitySelect, Select } from "../../components/select";
import { useEffect, useMemo, useState } from "react";
import { keepPreviousData, useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { NewField } from "./PortalNewField";
import { SendbackSettings } from "./SendbackSettings";
import { PageHeader } from "../../shell";
import { LatestChanges } from "../../configHub/LatestChanges";
import { ErrorNote, Loading, SectionTitle, useSingleSubmission } from "../../components/ui";
import {
  catalogApi,
  type CatalogConfig,
  type Entry,
  type EntryForm,
  type EntryPreview,
  type FormField,
  type FormStep,
  type Priority,
  type Route,
  type SponsorMode,
} from "../../api/portalCatalogApi";
import { ConditionBuilder } from "../processEditor/ConditionBuilder";
import { CatalogIcon, EMPTY, FirstStep, ICONS, ReviewStep, StepBody, useStepTitle, type Form } from "./PortalForm";
import { SponsorField } from "./PortalSponsor";
import { useT } from "../../i18n/react";
import { fmtDateTime } from "../../i18n/format";
import { useDebounced } from "../../lib/useDebounced";

function clone<T>(x: T): T {
  return JSON.parse(JSON.stringify(x));
}
/** Forma confrontabile del modulo: chiavi in ordine e senza i valori vuoti, che il server non restituisce. */
function canon(v: unknown): unknown {
  if (Array.isArray(v)) return v.map(canon);
  if (v && typeof v === "object") {
    return Object.fromEntries(
      Object.entries(v as Record<string, unknown>)
        .filter(([, x]) => x !== "" && x !== false && x != null)
        .sort(([a], [b]) => (a < b ? -1 : 1))
        .map(([k, x]) => [k, canon(x)]),
    );
  }
  return v;
}
const norm = (f: EntryForm) => JSON.stringify(canon(f));

export function PortalCatalogConfig() {
  return <PortalCatalogConfigForm />;
}

export function PortalCatalogConfigForm({ embedded = false }: { embedded?: boolean }) {
  const t = useT();
  const cfg = useQuery({ queryKey: ["portal-catalog"], queryFn: catalogApi.config });
  const [sel, setSel] = useState<string | null>(null);
  return (
    <>
      {!embedded && <PageHeader path={t("settings.path.portale")} title={t("settings.portale.title")} />}
      <div className="flex max-w-6xl flex-col gap-8 px-4 pb-12 md:px-7">
        <ErrorNote error={cfg.error} />
        {!cfg.data && !cfg.error && <Loading className="m-0 text-muted" />}
        {cfg.data &&
          (sel && cfg.data.entries.some((e) => e.key === sel) ? (
            <EntryEditor key={sel} cfg={cfg.data} entryKey={sel} onBack={() => setSel(null)} />
          ) : (
            <EntryList cfg={cfg.data} onOpen={setSel} />
          ))}
        {cfg.data && !sel && cfg.data.can_edit !== false && <SendbackSettings />}
        {cfg.data && (
          <LatestChanges
            area="portal"
            kind={sel ? "portal_entry" : undefined}
            objectKey={sel ?? undefined}
            enabled={
              sel ? cfg.data.entries.find((e) => e.key === sel)?.can_edit !== false : cfg.data.can_edit !== false
            }
          />
        )}
      </div>
    </>
  );
}

// ---------------------------------------------------------------------
// L'elenco delle voci

function EntryList({ cfg, onOpen }: { cfg: CatalogConfig; onOpen: (key: string) => void }) {
  const t = useT();
  const qc = useQueryClient();
  const refresh = () =>
    Promise.all([
      qc.invalidateQueries({ queryKey: ["portal-catalog"] }),
      qc.invalidateQueries({ queryKey: ["portal"] }),
    ]);
  const toggle = useMutation({
    mutationFn: (v: { key: string; active: boolean }) => catalogApi.update(v.key, { active: v.active }),
    onSuccess: refresh,
  });
  const order = useMutation({ mutationFn: (keys: string[]) => catalogApi.reorder(keys), onSuccess: refresh });
  const [name, setName] = useState("");
  const [type, setType] = useState("");
  // Che cosa crea la voce lo decide la persona, non l'ordine dell'elenco; con un tipo solo non c'è scelta.
  const chosen = type || (cfg.types.length === 1 ? cfg.types[0].key : "");
  const create = useSingleSubmission({
    mutationFn: () => catalogApi.create({ label: name, type: chosen }),
    onSuccess: async (e) => {
      setName("");
      await refresh();
      onOpen(e.key);
    },
  });
  const move = (i: number, d: number) => {
    const keys = cfg.entries.map((e) => e.key);
    [keys[i], keys[i + d]] = [keys[i + d], keys[i]];
    order.mutate(keys);
  };
  const typeName = (k: string) => cfg.types.find((x) => x.key === k)?.name ?? k;
  // Nuove voci e ordine: chi configura tutto il portale. Chi è responsabile di una voce modifica solo quella.
  const whole = cfg.can_edit !== false;
  return (
    <>
      <p className="m-0 max-w-2xl text-muted">{t("settings.portale.intro")}</p>
      <section className="flex flex-col gap-2" aria-label={t("settings.portale.entries")}>
        <SectionTitle>{t("settings.portale.entries")}</SectionTitle>
        <ul className="m-0 flex list-none flex-col p-0">
          {cfg.entries.map((e, i) => (
            <li key={e.key} className="flex flex-wrap items-center gap-3 border-b border-hair py-3">
              <span className="text-accent">
                <CatalogIcon name={e.icon} />
              </span>
              <span className="flex min-w-0 flex-1 basis-48 flex-col">
                <span className="font-semibold">{e.label}</span>
                <OwnerLine area="portal" kind="portal_entry" objectKey={e.key} readOnly={e.can_edit === false} />
                <span className="text-[12.5px] text-muted">
                  {typeName(e.type)}
                  {e.category && ` · ${e.category}`}
                  {e.draft && ` · ${t("settings.portale.unpublished")}`}
                  {!e.active && ` · ${t("settings.portale.inactive")}`}
                </span>
              </span>
              <label className="flex min-h-11 items-center gap-2">
                <input
                  type="checkbox"
                  className="size-5 accent-[var(--accent)]"
                  checked={e.active}
                  disabled={toggle.isPending || e.can_edit === false}
                  aria-label={t("settings.portale.activeNamed", { name: e.label })}
                  onChange={(x) => toggle.mutate({ key: e.key, active: x.target.checked })}
                />
                <span>{t("settings.portale.active")}</span>
              </label>
              <span className="flex gap-1">
                <button
                  type="button"
                  className="btn"
                  disabled={i === 0 || order.isPending || !whole}
                  aria-label={t("settings.portale.moveUpNamed", { name: e.label })}
                  onClick={() => move(i, -1)}
                >
                  ↑
                </button>
                <button
                  type="button"
                  className="btn"
                  disabled={i === cfg.entries.length - 1 || order.isPending || !whole}
                  aria-label={t("settings.portale.moveDownNamed", { name: e.label })}
                  onClick={() => move(i, 1)}
                >
                  ↓
                </button>
              </span>
              <button
                type="button"
                className="btn"
                disabled={e.can_edit === false}
                aria-label={t("settings.portale.editNamed", { name: e.label })}
                onClick={() => onOpen(e.key)}
              >
                {t("settings.portale.edit")}
              </button>
            </li>
          ))}
        </ul>
        <ErrorNote error={toggle.error ?? order.error} />
      </section>
      {whole && (
        <section className="flex flex-col gap-3" aria-label={t("settings.portale.addTitle")}>
          <SectionTitle>{t("settings.portale.addTitle")}</SectionTitle>
          <form
            className="flex flex-wrap items-end gap-3"
            onSubmit={(e) => {
              e.preventDefault();
              if (name.trim() && chosen) create.mutate();
            }}
          >
            <label className="flex min-w-56 flex-1 flex-col gap-1">
              <span className="label">{t("settings.portale.addName")}</span>
              <input className="field" maxLength={80} value={name} onChange={(e) => setName(e.target.value)} />
            </label>
            <label className="flex min-w-56 flex-col gap-1">
              <span className="label">{t("settings.portale.addType")}</span>
              <Select className="field" value={chosen} onChange={(e) => setType(e.target.value)}>
                {!chosen && <option value="">{t("settings.portale.chooseType")}</option>}
                {cfg.types.map((x) => (
                  <option key={x.key} value={x.key}>
                    {x.name}
                  </option>
                ))}
              </Select>
            </label>
            <button className="btn btn-primary" disabled={!name.trim() || !chosen || create.isPending}>
              {t("settings.portale.addButton")}
            </button>
          </form>
          <ErrorNote error={create.error} />
        </section>
      )}
    </>
  );
}

// ---------------------------------------------------------------------
// L'editor di una voce

type Meta = Pick<Entry, "label" | "description" | "category" | "icon" | "group_id" | "active">;
type Pos = { s: number; f: number };

function moveField(form: EntryForm, from: Pos, to: Pos): EntryForm {
  const next = clone(form);
  const [item] = next.steps[from.s].fields.splice(from.f, 1);
  next.steps[to.s].fields.splice(to.f, 0, item);
  return next;
}

function EntryEditor({ cfg, entryKey, onBack }: { cfg: CatalogConfig; entryKey: string; onBack: () => void }) {
  const t = useT();
  const qc = useQueryClient();
  const entry = cfg.entries.find((e) => e.key === entryKey)!;
  const typeInfo = cfg.types.find((x) => x.key === entry.type);
  const [meta, setMeta] = useState<Meta>({
    label: entry.label,
    description: entry.description,
    category: entry.category,
    icon: entry.icon,
    group_id: entry.group_id,
    active: entry.active,
  });
  const [form, setForm] = useState<EntryForm>(() => clone(entry.draft ?? entry.form));
  const [tab, setTab] = useState<"edit" | "preview">("edit");
  const formDirty = norm(form) !== norm(entry.draft ?? entry.form);
  const metaDirty = (Object.keys(meta) as (keyof Meta)[]).some((k) => meta[k] !== entry[k]);
  const apply = (e: Entry) => {
    qc.setQueryData<CatalogConfig>(
      ["portal-catalog"],
      (c) => c && { ...c, entries: c.entries.map((x) => (x.key === e.key ? e : x)) },
    );
    qc.invalidateQueries({ queryKey: ["portal"] });
  };
  const patch = () => ({ ...meta, ...(formDirty ? { form } : {}) });
  const saveDraft = useMutation({ mutationFn: () => catalogApi.update(entryKey, patch()), onSuccess: apply });
  // Dopo «Pubblica» si dice che è online (il solo pulsante spento non bastava).
  const [justPublished, setJustPublished] = useState(false);
  const publish = useMutation({
    mutationFn: async () => {
      if (formDirty || metaDirty) await catalogApi.update(entryKey, patch());
      return catalogApi.publish(entryKey);
    },
    onSuccess: (e) => {
      apply(e);
      setJustPublished(true);
    },
  });
  const discard = useMutation({
    mutationFn: () => catalogApi.discard(entryKey),
    onSuccess: (e) => {
      apply(e);
      setForm(clone(e.form));
    },
  });
  const busy = saveDraft.isPending || publish.isPending || discard.isPending;
  const status =
    formDirty || metaDirty
      ? t("settings.portale.dirty")
      : entry.draft
        ? t("settings.portale.draftSaved")
        : justPublished
          ? t("settings.portale.justPublished")
          : entry.published_at
            ? entry.published_by
              ? t("settings.portale.liveBy", { when: fmtDateTime(entry.published_at), who: entry.published_by })
              : t("settings.portale.liveSince", { when: fmtDateTime(entry.published_at) })
            : t("settings.portale.live");

  const debounced = useDebounced(form, 500);
  const preview = useQuery({
    queryKey: ["portal-preview", entryKey, norm(debounced)],
    queryFn: () => catalogApi.preview(entryKey, debounced),
    placeholderData: keepPreviousData,
    retry: false,
  });

  return (
    <div className="flex flex-col gap-5">
      <div className="flex flex-wrap items-center gap-3">
        <button type="button" className="btn" onClick={onBack}>
          ← {t("settings.portale.back")}
        </button>
        <h2 className="m-0 min-w-0 flex-1 basis-40 text-[20px] font-bold">{entry.label}</h2>
        <span
          role="status"
          className={`text-[12.5px] ${justPublished && !entry.draft && !formDirty && !metaDirty ? "font-semibold text-ok" : "text-muted"}`}
          data-testid="modulo-stato"
        >
          {status}
        </span>
        <button
          type="button"
          className="btn"
          disabled={busy || (!formDirty && !metaDirty)}
          onClick={() => saveDraft.mutate()}
        >
          {t("settings.portale.saveDraft")}
        </button>
        <button
          type="button"
          className="btn btn-primary"
          disabled={busy || (!formDirty && !entry.draft)}
          onClick={() => publish.mutate()}
        >
          {t("settings.portale.publish")}
        </button>
        {entry.draft && !formDirty && (
          <button
            type="button"
            className="btn"
            disabled={busy}
            onClick={() => window.confirm(t("settings.portale.confirmDiscard")) && discard.mutate()}
          >
            {t("settings.portale.discard")}
          </button>
        )}
      </div>
      <ErrorNote error={saveDraft.error ?? publish.error ?? discard.error} />
      <p className="m-0 text-[12.5px] text-muted">{t("settings.portale.immediateNote")}</p>
      <div role="tablist" aria-label={t("settings.portale.title")} className="flex gap-2 lg:hidden">
        {(["edit", "preview"] as const).map((k) => (
          <button
            key={k}
            type="button"
            role="tab"
            aria-selected={tab === k}
            className={`btn flex-1 justify-center ${tab === k ? "btn-primary" : ""}`}
            onClick={() => setTab(k)}
          >
            {k === "edit" ? t("settings.portale.tabEdit") : t("settings.portale.tabPreview")}
          </button>
        ))}
      </div>
      <div className="grid grid-cols-1 gap-8 lg:grid-cols-[minmax(0,1fr)_minmax(0,420px)]">
        <div className={`min-w-0 flex-col gap-8 ${tab === "edit" ? "flex" : "hidden lg:flex"}`}>
          <MetaSection cfg={cfg} meta={meta} setMeta={setMeta} form={form} setForm={setForm} />
          <StepsSection cfg={cfg} entry={entry} typeFields={typeInfo?.fields ?? []} form={form} setForm={setForm} />
          <SponsorSection form={form} setForm={setForm} />
          <RoutingSection cfg={cfg} entry={entry} form={form} setForm={setForm} />
        </div>
        <aside
          className={`min-w-0 ${tab === "preview" ? "block" : "hidden lg:block"}`}
          aria-label={t("settings.portale.previewTitle")}
        >
          <div className="flex flex-col gap-3 lg:sticky lg:top-4">
            <SectionTitle>{t("settings.portale.previewTitle")}</SectionTitle>
            <ErrorNote error={preview.error} />
            {preview.data && <PreviewPane data={preview.data} />}
          </div>
        </aside>
      </div>
    </div>
  );
}

function MetaSection({
  cfg,
  meta,
  setMeta,
  form,
  setForm,
}: {
  cfg: CatalogConfig;
  meta: Meta;
  setMeta: (m: Meta) => void;
  form: EntryForm;
  setForm: (f: EntryForm) => void;
}) {
  const t = useT();
  const set = (k: keyof Meta, v: string | boolean) => setMeta({ ...meta, [k]: v } as Meta);
  return (
    <section className="flex flex-col gap-4" aria-label={t("settings.portale.sectionEntry")}>
      <SectionTitle>{t("settings.portale.sectionEntry")}</SectionTitle>
      <div className="grid grid-cols-1 gap-4 sm:grid-cols-2">
        <label className="flex flex-col gap-1">
          <span className="label">{t("settings.portale.name")}</span>
          <input className="field" maxLength={80} value={meta.label} onChange={(e) => set("label", e.target.value)} />
        </label>
        <label className="flex flex-col gap-1">
          <span className="label">{t("settings.portale.category")}</span>
          <input
            className="field"
            maxLength={60}
            value={meta.category}
            onChange={(e) => set("category", e.target.value)}
          />
        </label>
        <label className="flex flex-col gap-1 sm:col-span-2">
          <span className="label">{t("settings.portale.description")}</span>
          <input
            className="field"
            maxLength={400}
            value={meta.description}
            onChange={(e) => set("description", e.target.value)}
          />
        </label>
        <label className="flex flex-col gap-1">
          <span className="label">{t("settings.portale.icon")}</span>
          <Select className="field" value={meta.icon} onChange={(e) => set("icon", e.target.value)}>
            {ICONS.map((i) => (
              <option key={i} value={i}>
                {t(`settings.portale.icon.${i}`)}
              </option>
            ))}
          </Select>
        </label>
        <label className="flex flex-col gap-1">
          <span className="label">{t("settings.portale.visibleTo")}</span>
          <Select className="field" value={meta.group_id} onChange={(e) => set("group_id", e.target.value)}>
            <option value="">{t("settings.portale.everyone")}</option>
            {cfg.groups.map((g) => (
              <option key={g.key} value={g.key}>
                {g.name}
              </option>
            ))}
          </Select>
        </label>
      </div>
      <div className="grid grid-cols-1 gap-4">
        <label className="flex flex-col gap-1">
          <span className="label">{t("settings.portale.intro2")}</span>
          <textarea
            className="field min-h-20"
            maxLength={1000}
            value={form.intro ?? ""}
            onChange={(e) => setForm({ ...form, intro: e.target.value })}
          />
        </label>
        <div className="grid grid-cols-1 gap-4 sm:grid-cols-2">
          <label className="flex flex-col gap-1">
            <span className="label">{t("settings.portale.titleLabel")}</span>
            <input
              className="field"
              maxLength={120}
              value={form.title_label ?? ""}
              onChange={(e) => setForm({ ...form, title_label: e.target.value })}
            />
          </label>
          <label className="flex flex-col gap-1">
            <span className="label">{t("settings.portale.descLabel")}</span>
            <input
              className="field"
              maxLength={120}
              value={form.desc_label ?? ""}
              onChange={(e) => setForm({ ...form, desc_label: e.target.value })}
            />
          </label>
        </div>
        <span className="text-[12.5px] text-muted">{t("settings.portale.defaultsHint")}</span>
      </div>
    </section>
  );
}

function StepsSection({
  cfg,
  entry,
  typeFields,
  form,
  setForm,
}: {
  cfg: CatalogConfig;
  entry: Entry;
  typeFields: { key: string; name: string }[];
  form: EntryForm;
  setForm: (f: EntryForm) => void;
}) {
  const t = useT();
  const stepTitle = useStepTitle();
  const [drag, setDrag] = useState<Pos | null>(null);
  const [open, setOpen] = useState<string | null>(null);
  // Il passo in cui si sta creando un campo nuovo, e l'esito dell'ultima creazione.
  const [creating, setCreating] = useState<number | null>(null);
  const [created, setCreated] = useState<{ name: string; step: number } | null>(null);
  const typeName = cfg.types.find((x) => x.key === entry.type)?.name ?? entry.type;
  const isRequest = entry.type === "business_request";
  const used = new Set(form.steps.flatMap((s) => s.fields.map((f) => (f.std ? `std:${f.key}` : f.key))));
  const free: { id: string; std: boolean; key: string; name: string }[] = [
    ...(isRequest
      ? cfg.standard_fields
          .filter((f) => !used.has(`std:${f.key}`))
          .map((f) => ({ id: `std:${f.key}`, std: true, key: f.key, name: f.name }))
      : []),
    ...typeFields.filter((f) => !used.has(f.key)).map((f) => ({ id: f.key, std: false, key: f.key, name: f.name })),
  ];
  const nameOf = (f: FormField) =>
    (f.std ? cfg.standard_fields : typeFields).find((x) => x.key === f.key)?.name ?? f.key;
  const setStep = (si: number, patch: Partial<FormStep>) =>
    setForm({ ...form, steps: form.steps.map((s, i) => (i === si ? { ...s, ...patch } : s)) });
  const setField = (si: number, fi: number, patch: Partial<FormField>) =>
    setStep(si, { fields: form.steps[si].fields.map((f, i) => (i === fi ? { ...f, ...patch } : f)) });
  const swapSteps = (i: number, d: number) => {
    const steps = [...form.steps];
    [steps[i], steps[i + d]] = [steps[i + d], steps[i]];
    setForm({ ...form, steps });
  };
  const arrow = (si: number, fi: number, d: -1 | 1) => {
    const steps = form.steps;
    if (d === -1)
      setForm(
        fi > 0
          ? moveField(form, { s: si, f: fi }, { s: si, f: fi - 1 })
          : moveField(form, { s: si, f: fi }, { s: si - 1, f: steps[si - 1].fields.length }),
      );
    else
      setForm(
        fi < steps[si].fields.length - 1
          ? moveField(form, { s: si, f: fi }, { s: si, f: fi + 1 })
          : moveField(form, { s: si, f: fi }, { s: si + 1, f: 0 }),
      );
  };
  const canUp = (si: number, fi: number) => fi > 0 || si > 0;
  const canDown = (si: number, fi: number) => fi < form.steps[si].fields.length - 1 || si < form.steps.length - 1;
  const drop = (si: number, fi: number | null) => {
    if (!drag) return;
    const len = form.steps[si].fields.length;
    let to = fi ?? len;
    if (drag.s === si && drag.f < to) to -= 1;
    if (!(drag.s === si && drag.f === to)) setForm(moveField(form, drag, { s: si, f: Math.max(0, to) }));
    setDrag(null);
  };
  return (
    <section className="flex flex-col gap-4" aria-label={t("settings.portale.sectionSteps")}>
      <SectionTitle>{t("settings.portale.sectionSteps")}</SectionTitle>
      <p className="m-0 text-[12.5px] text-muted">{t("settings.portale.firstStepNote")}</p>
      <ol className="m-0 flex list-none flex-col gap-4 p-0">
        {form.steps.map((s, si) => (
          <li
            key={si}
            className="flex flex-col gap-3 border border-hair p-3"
            aria-label={t("settings.portale.stepNum", { n: si + 1 })}
          >
            <div className="flex flex-wrap items-center gap-2">
              <span className="font-mono text-[12px] text-muted tabular">{si + 1}</span>
              <input
                className="field min-w-0 flex-1 basis-40 font-semibold"
                maxLength={80}
                aria-label={t("settings.portale.stepTitleOf", { n: si + 1 })}
                placeholder={stepTitle({ ...s, title: "" }, si)}
                value={s.title ?? ""}
                onChange={(e) => setStep(si, { title: e.target.value })}
              />
              <button
                type="button"
                className="btn"
                disabled={si === 0}
                aria-label={t("settings.portale.stepUp", { n: si + 1 })}
                onClick={() => swapSteps(si, -1)}
              >
                ↑
              </button>
              <button
                type="button"
                className="btn"
                disabled={si === form.steps.length - 1}
                aria-label={t("settings.portale.stepDown", { n: si + 1 })}
                onClick={() => swapSteps(si, 1)}
              >
                ↓
              </button>
              <button
                type="button"
                className="btn btn-quiet"
                aria-label={t("settings.portale.stepRemove", { n: si + 1 })}
                onClick={() => setForm({ ...form, steps: form.steps.filter((_, i) => i !== si) })}
              >
                {t("settings.portale.remove")}
              </button>
            </div>
            <textarea
              className="field min-h-14"
              maxLength={1000}
              aria-label={t("settings.portale.stepIntroOf", { n: si + 1 })}
              placeholder={t("settings.portale.stepIntro")}
              value={s.intro ?? ""}
              onChange={(e) => setStep(si, { intro: e.target.value })}
            />
            <ul
              className={`m-0 flex list-none flex-col p-0 ${drag ? "min-h-10" : ""}`}
              onDragOver={(e) => drag && e.preventDefault()}
              onDrop={(e) => {
                e.preventDefault();
                drop(si, null);
              }}
            >
              {s.fields.length === 0 && (
                <li className="border border-dashed border-hair py-4 text-center text-[13px] text-muted">
                  {t("settings.portale.noFields")}
                </li>
              )}
              {s.fields.map((f, fi) => {
                const id = `${si}:${f.std ? "std:" : ""}${f.key}`;
                const name = nameOf(f);
                return (
                  <li
                    key={id}
                    className="flex flex-col gap-2 border-b border-hair py-2"
                    onDragOver={(e) => drag && e.preventDefault()}
                    onDrop={(e) => {
                      e.preventDefault();
                      e.stopPropagation();
                      drop(si, fi);
                    }}
                  >
                    <div className="flex flex-wrap items-center gap-2">
                      <span
                        draggable
                        role="img"
                        aria-label={t("settings.portale.dragHandle")}
                        title={t("settings.portale.dragHandle")}
                        className="cursor-grab select-none px-1 text-[16px] leading-none text-muted"
                        onDragStart={(e) => {
                          e.dataTransfer.setData("text/plain", f.key);
                          e.dataTransfer.effectAllowed = "move";
                          setDrag({ s: si, f: fi });
                        }}
                        onDragEnd={() => setDrag(null)}
                      >
                        ⋮⋮
                      </span>
                      <span className="min-w-0 flex-1 basis-32 font-semibold">
                        {name}
                        {f.std && (
                          <span className="ml-2 text-[11.5px] font-normal text-muted">
                            {t("settings.portale.stdBadge")}
                          </span>
                        )}
                      </span>
                      <label className="flex min-h-11 items-center gap-2">
                        <input
                          type="checkbox"
                          className="size-5 accent-[var(--accent)]"
                          checked={!!f.required}
                          aria-label={t("settings.portale.requiredNamed", { name })}
                          onChange={(e) => setField(si, fi, { required: e.target.checked })}
                        />
                        <span>{t("settings.portale.required")}</span>
                      </label>
                      <button
                        type="button"
                        className="btn"
                        disabled={!canUp(si, fi)}
                        aria-label={t("settings.portale.fieldUp", { name })}
                        onClick={() => arrow(si, fi, -1)}
                      >
                        ↑
                      </button>
                      <button
                        type="button"
                        className="btn"
                        disabled={!canDown(si, fi)}
                        aria-label={t("settings.portale.fieldDown", { name })}
                        onClick={() => arrow(si, fi, 1)}
                      >
                        ↓
                      </button>
                      <button
                        type="button"
                        className="btn"
                        aria-expanded={open === id}
                        aria-label={t("settings.portale.detailsNamed", { name })}
                        onClick={() => setOpen(open === id ? null : id)}
                      >
                        {t("settings.portale.details")}
                        {(f.label || f.help || f.visible_when) && <span aria-hidden="true">•</span>}
                      </button>
                      <button
                        type="button"
                        className="btn btn-quiet"
                        aria-label={t("settings.portale.removeNamed", { name })}
                        onClick={() => setStep(si, { fields: s.fields.filter((_, i) => i !== fi) })}
                      >
                        {t("settings.portale.remove")}
                      </button>
                    </div>
                    {open === id && (
                      <div className="flex flex-col gap-3 border-l-2 border-accent pl-3">
                        <label className="flex flex-col gap-1">
                          <span className="label">{t("settings.portale.fieldLabel")}</span>
                          <input
                            className="field"
                            maxLength={120}
                            placeholder={name}
                            value={f.label ?? ""}
                            onChange={(e) => setField(si, fi, { label: e.target.value })}
                          />
                        </label>
                        <label className="flex flex-col gap-1">
                          <span className="label">{t("settings.portale.fieldHelp")}</span>
                          <input
                            className="field"
                            maxLength={300}
                            value={f.help ?? ""}
                            onChange={(e) => setField(si, fi, { help: e.target.value })}
                          />
                        </label>
                        <ConditionBuilder
                          value={f.visible_when ?? ""}
                          onChange={(v) => setField(si, fi, { visible_when: v })}
                          type={entry.type}
                          label={t("settings.portale.visibleWhen")}
                          empty={t("settings.portale.alwaysShown")}
                          noun={t("settings.portale.noun")}
                          emptyNote={
                            f.std && f.key === "regulatory_deadline"
                              ? t("settings.portale.deadlineOnlyThen")
                              : undefined
                          }
                        />
                        {f.required && f.visible_when && (
                          <p className="m-0 text-[12.5px] text-muted">{t("settings.portale.requiredOnlyWhenShown")}</p>
                        )}
                        {f.std && f.key === "regulatory_deadline" && f.visible_when && (
                          <p className="m-0 text-[12.5px] text-muted">
                            {t("settings.portale.deadlineOnlyIfMandatory")}
                          </p>
                        )}
                      </div>
                    )}
                  </li>
                );
              })}
            </ul>
            <div className="flex flex-col gap-2">
              {free.length > 0 ? (
                <Select
                  className="field max-w-sm"
                  aria-label={t("settings.portale.addFieldTo", { n: si + 1 })}
                  value=""
                  onChange={(e) => {
                    const x = free.find((y) => y.id === e.target.value);
                    if (x) setStep(si, { fields: [...s.fields, x.std ? { key: x.key, std: true } : { key: x.key }] });
                  }}
                >
                  <option value="">{t("settings.portale.addField")}</option>
                  {free.map((x) => (
                    <option key={x.id} value={x.id}>
                      {x.name}
                    </option>
                  ))}
                </Select>
              ) : (
                <p className="m-0 text-[12.5px] text-muted" data-testid="nessun-campo-libero">
                  {t("settings.portale.noFreeFields", { type: typeName })}
                </p>
              )}
              {creating === si ? (
                <NewField
                  entryType={entry.type}
                  typeName={typeName}
                  onCancel={() => setCreating(null)}
                  onCreated={(f) => {
                    setStep(si, {
                      fields: [...s.fields, f.required ? { key: f.key, required: true } : { key: f.key }],
                    });
                    setCreating(null);
                    setCreated({ name: f.name, step: si });
                  }}
                />
              ) : (
                <button
                  type="button"
                  className="btn touch-44 self-start"
                  onClick={() => {
                    setCreating(si);
                    setCreated(null);
                  }}
                  data-testid={`campo-nuovo-apri-${si}`}
                >
                  {t("settings.portale.newField")}
                </button>
              )}
              {created?.step === si && (
                <p role="status" className="m-0 text-[12.5px] font-semibold text-ok" data-testid="campo-nuovo-esito">
                  {t("settings.portale.newFieldDone", { name: created.name, n: si + 1, type: typeName })}
                </p>
              )}
            </div>
          </li>
        ))}
      </ol>
      {form.steps.length < 8 && (
        <button
          type="button"
          className="btn self-start"
          onClick={() => setForm({ ...form, steps: [...form.steps, { title: "", fields: [] }] })}
        >
          {t("settings.portale.addStep")}
        </button>
      )}
    </section>
  );
}

const SPONSOR_MODES: SponsorMode[] = ["", "requester", "unit_manager", "member"];

/** «Chi è lo sponsor» delle richieste della voce: una scelta semplice invece di una regola. */
function SponsorSection({ form, setForm }: { form: EntryForm; setForm: (f: EntryForm) => void }) {
  const t = useT();
  const mode = form.sponsor?.mode ?? "";
  const set = (m: SponsorMode, member_id = "") =>
    setForm({ ...form, sponsor: m ? { mode: m, ...(m === "member" ? { member_id } : {}) } : {} });
  return (
    <section className="flex flex-col gap-3" aria-label={t("settings.portale.sponsor.title")}>
      <SectionTitle>{t("settings.portale.sponsor.title")}</SectionTitle>
      <p className="m-0 max-w-2xl text-[12.5px] text-muted">{t("settings.portale.sponsor.hint")}</p>
      <div role="radiogroup" aria-label={t("settings.portale.sponsor.title")} className="flex flex-col gap-1">
        {SPONSOR_MODES.map((m) => (
          <label key={m || "later"} className="flex min-h-11 items-start gap-2 py-1">
            <input
              type="radio"
              name="sponsor-mode"
              className="mt-0.5 size-5 shrink-0 accent-[var(--accent)]"
              checked={mode === m}
              onChange={() => set(m, form.sponsor?.member_id)}
            />
            <span className="flex flex-col">
              <span className="font-semibold">{t(`settings.portale.sponsor.mode.${m || "later"}`)}</span>
              <span className="text-[12.5px] text-muted">{t(`settings.portale.sponsor.modeHint.${m || "later"}`)}</span>
            </span>
          </label>
        ))}
      </div>
      {mode === "member" && (
        <div className="max-w-md">
          <EntitySelect
            kind="member"
            value={form.sponsor?.member_id ?? ""}
            onChange={(v) => set("member", v)}
            aria-label={t("settings.portale.sponsor.person")}
            placeholder={t("settings.portale.sponsor.person")}
          />
        </div>
      )}
    </section>
  );
}

function RoutingSection({
  cfg,
  entry,
  form,
  setForm,
}: {
  cfg: CatalogConfig;
  entry: Entry;
  form: EntryForm;
  setForm: (f: EntryForm) => void;
}) {
  const t = useT();
  const setRoute = (i: number, patch: Partial<Route>) =>
    setForm({ ...form, routes: form.routes.map((r, j) => (j === i ? { ...r, ...patch } : r)) });
  return (
    <section className="flex flex-col gap-4" aria-label={t("settings.portale.sectionRouting")}>
      <SectionTitle>{t("settings.portale.sectionRouting")}</SectionTitle>
      <p className="m-0 max-w-2xl text-[12.5px] text-muted">{t("settings.portale.routingHint")}</p>
      <ol className="m-0 flex list-none flex-col gap-4 p-0">
        {form.routes.map((r, i) => {
          return (
            <li
              key={i}
              className="flex flex-col gap-3 border border-hair p-3"
              aria-label={t("settings.portale.ruleN", { n: i + 1 })}
            >
              <ConditionBuilder
                value={r.when ?? ""}
                onChange={(v) => setRoute(i, { when: v })}
                type={entry.type}
                label={t("settings.portale.ruleIf")}
                empty={t("settings.portale.always")}
                noun={t("settings.portale.noun")}
              />
              <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
                <label className="flex flex-col gap-1">
                  <span className="label">{t("settings.portale.ruleRole")}</span>
                  <Select
                    className="field"
                    value={r.role ?? ""}
                    onChange={(e) => setRoute(i, { role: e.target.value })}
                  >
                    <option value="">{t("settings.portale.ruleNoAssign")}</option>
                    {cfg.roles.map((x) => (
                      <option key={x.key} value={x.key}>
                        {x.name}
                      </option>
                    ))}
                  </Select>
                </label>
                <label className="flex flex-col gap-1">
                  <span className="label">{t("settings.portale.ruleTarget")}</span>
                  <Select
                    className="field"
                    value={r.team_id || (r.group_id ? `g:${r.group_id}` : "")}
                    onChange={(e) => {
                      const v = e.target.value;
                      setRoute(
                        i,
                        v.startsWith("g:") ? { team_id: "", group_id: v.slice(2) } : { team_id: v, group_id: "" },
                      );
                    }}
                  >
                    <option value="">{t("settings.portale.chooseTarget")}</option>
                    <optgroup label={t("settings.portale.team")}>
                      {cfg.teams.map((x) => (
                        <option key={x.key} value={x.key}>
                          {x.name}
                        </option>
                      ))}
                    </optgroup>
                    <optgroup label={t("settings.portale.group")}>
                      {cfg.groups.map((x) => (
                        <option key={x.key} value={`g:${x.key}`}>
                          {x.name}
                        </option>
                      ))}
                    </optgroup>
                  </Select>
                </label>
              </div>
              <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
                <label className="flex flex-col gap-1">
                  <span className="label">{t("settings.portale.priority")}</span>
                  <Select
                    className="field"
                    value={r.priority ?? ""}
                    onChange={(e) => setRoute(i, { priority: e.target.value as Priority | "" })}
                  >
                    <option value="">{t("settings.portale.noPriority")}</option>
                    {cfg.priorities.map((p) => (
                      <option key={p} value={p}>
                        {t(`settings.portale.priority.${p}`)}
                      </option>
                    ))}
                  </Select>
                </label>
                <label className="flex flex-col gap-1">
                  <span className="label">{t("settings.portale.initialLabel")}</span>
                  <input
                    className="field"
                    maxLength={40}
                    value={r.label ?? ""}
                    onChange={(e) => setRoute(i, { label: e.target.value })}
                  />
                </label>
              </div>
              <button
                type="button"
                className="btn btn-quiet self-start"
                aria-label={t("settings.portale.removeRule", { n: i + 1 })}
                onClick={() => setForm({ ...form, routes: form.routes.filter((_, j) => j !== i) })}
              >
                {t("settings.portale.remove")}
              </button>
            </li>
          );
        })}
      </ol>
      {form.routes.length < 20 && (
        <button
          type="button"
          className="btn self-start"
          onClick={() =>
            setForm({
              ...form,
              routes: [...form.routes, { when: "", role: "", team_id: "", group_id: "", priority: "", label: "" }],
            })
          }
        >
          {t("settings.portale.addRule")}
        </button>
      )}
    </section>
  );
}

// ---------------------------------------------------------------------
// Anteprima dal vivo: il modulo come lo vedrebbe il richiedente (nulla si salva).

function PreviewPane({ data }: { data: EntryPreview }) {
  const t = useT();
  const stepTitle = useStepTitle();
  const entry = data.entry;
  const [f, setF] = useState<Form>({ ...EMPTY, requesting_unit_id: data.my_unit });
  const [custom, setCustom] = useState<Record<string, unknown>>({});
  const [idx, setIdx] = useState(0);
  const tabs = useMemo(
    () => [t("work.portal.stepWhat"), ...entry.steps.map((s, i) => stepTitle(s, i)), t("work.portal.stepReview")],
    // eslint-disable-next-line react-hooks/exhaustive-deps
    [entry.steps, t],
  );
  useEffect(() => {
    if (idx > tabs.length - 1) setIdx(tabs.length - 1);
  }, [idx, tabs.length]);
  const cur = Math.min(idx, tabs.length - 1);
  const stepView = cur >= 1 && cur <= entry.steps.length ? entry.steps[cur - 1] : undefined;
  const set = (k: keyof Form) => (e: { target: { value: string } }) => setF({ ...f, [k]: e.target.value });
  return (
    <div className="flex flex-col gap-4 border border-hair p-4" data-testid="portal-preview">
      <div className="flex flex-col gap-1">
        <span className="flex items-center gap-2 text-[17px] font-bold">
          <span className="text-accent">
            <CatalogIcon name={entry.icon} className="size-5" />
          </span>
          {entry.label}
        </span>
        {entry.description && <span className="text-[13px] text-muted">{entry.description}</span>}
      </div>
      <div role="tablist" aria-label={t("settings.portale.previewSteps")} className="flex flex-wrap gap-1">
        {tabs.map((label, i) => (
          <button
            key={i}
            type="button"
            role="tab"
            aria-selected={i === cur}
            className={`btn ${i === cur ? "btn-primary" : ""}`}
            onClick={() => setIdx(i)}
          >
            <span className="font-mono tabular">{i + 1}</span>
            <span className="min-w-0 [overflow-wrap:anywhere]">{label}</span>
          </button>
        ))}
      </div>
      <div className="flex flex-col gap-4" role="tabpanel">
        <h3 className="m-0 text-[18px] font-bold">{tabs[cur]}</h3>
        {cur === 0 && <FirstStep entry={entry} f={f} set={set} />}
        {cur === 0 && <SponsorField entry={entry} f={f} setF={setF} />}
        {stepView && (
          <StepBody
            entry={entry}
            step={stepView}
            f={f}
            setF={setF}
            custom={custom}
            setCustom={(k, v) => setCustom((c) => ({ ...c, [k]: v }))}
            units={data.units}
            myUnit={data.my_unit}
          />
        )}
        {cur === tabs.length - 1 && <ReviewStep entry={entry} f={f} custom={custom} units={data.units} />}
      </div>
    </div>
  );
}
