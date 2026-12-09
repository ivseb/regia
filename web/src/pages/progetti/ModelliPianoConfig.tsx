// Configurazione → Progetti → Modelli di piano: le fasi di partenza di un progetto. I quattro modelli di sempre sono di
// sistema e non si cambiano; l'organizzazione aggiunge i suoi (per esempio le fasi del suo SDLC a cascata), con il
// cancello acceso o spento fase per fase. Un modello archiviato non si offre più ai progetti nuovi.
import { useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { PageHeader } from "../../shell";
import { ErrorNote, Loading, SectionTitle } from "../../ui";
import { useT } from "../../i18n/react";
import { projectsApi } from "../../projectsApi";
import { pianodocApi, type PlanTemplate } from "../../pianodocApi";

const blank = (): PlanTemplate => ({ key: "", name: "", description: "", phases: [{ name: "", gate: false, build: false }], system: false, archived: false });

export function ModelliPianoPage() {
  const t = useT();
  return (
    <>
      <PageHeader path={t("pianodoc.config.path")} title={t("pianodoc.tpl.title")} />
      <div className="flex max-w-4xl flex-col gap-6 px-4 pb-12 md:px-7">
        <p className="m-0 max-w-2xl text-[13px] text-muted">{t("pianodoc.tpl.intro")}</p>
        <Templates />
      </div>
    </>
  );
}

function Templates() {
  const t = useT();
  const list = useQuery({ queryKey: ["pianodoc", "templates"], queryFn: pianodocApi.templates });
  const settings = useQuery({ queryKey: ["project-settings"], queryFn: projectsApi.settings, staleTime: 60_000 });
  const [edit, setEdit] = useState<PlanTemplate | null>(null);
  if (list.error) return <ErrorNote error={list.error} />;
  if (!list.data) return <Loading className="m-0 text-muted" />;
  const canEdit = settings.data?.can_edit ?? false;
  return (
    <section className="flex flex-col gap-4" aria-label={t("pianodoc.tpl.title")} data-testid="pianodoc-modelli">
      <ul className="m-0 flex list-none flex-col p-0">
        {list.data.items.map((x) => (
          <li key={x.key} className="flex flex-wrap items-start gap-x-4 gap-y-1 border-b border-hair py-2">
            <span className="flex min-w-48 flex-1 flex-col">
              <span className="font-semibold">
                {x.name}
                {x.system && <span className="ml-2 text-[11.5px] font-normal text-muted">{t("pianodoc.tpl.system")}</span>}
                {x.archived && <span className="ml-2 text-[11.5px] font-normal text-muted">{t("pianodoc.tpl.archived")}</span>}
              </span>
              <span className="font-mono text-[11.5px] text-muted">{x.key}</span>
              <span className="text-[12.5px] text-muted">{x.phases.map((p) => p.name + (p.gate ? " ◆" : "")).join(" → ")}</span>
            </span>
            {canEdit && !x.system && <button type="button" className="btn touch-44" onClick={() => setEdit(structuredClone(x))}>{t("pianodoc.tpl.edit")}</button>}
          </li>
        ))}
      </ul>
      <p className="m-0 text-[12px] text-muted">{t("pianodoc.tpl.legend")}</p>
      {canEdit && !edit && <div><button type="button" className="btn touch-44" onClick={() => setEdit(blank())}>{t("pianodoc.tpl.add")}</button></div>}
      {edit && <TemplateForm key={edit.key || "new"} value={edit} isNew={!list.data.items.some((x) => x.key === edit.key)} onClose={() => setEdit(null)} />}
    </section>
  );
}

function TemplateForm({ value, isNew, onClose }: { value: PlanTemplate; isNew: boolean; onClose: () => void }) {
  const t = useT();
  const qc = useQueryClient();
  const [tpl, setTpl] = useState(value);
  const save = useMutation({
    mutationFn: () => pianodocApi.saveTemplate({ ...tpl, phases: tpl.phases.filter((p) => p.name.trim()) }),
    onSuccess: () => {
      qc.invalidateQueries({ queryKey: ["pianodoc", "templates"] });
      onClose();
    },
  });
  const setPhase = (i: number, p: Partial<PlanTemplate["phases"][number]>) => setTpl({ ...tpl, phases: tpl.phases.map((x, j) => (j === i ? { ...x, ...p } : x)) });
  const move = (i: number, d: -1 | 1) => {
    const phases = [...tpl.phases];
    [phases[i], phases[i + d]] = [phases[i + d], phases[i]];
    setTpl({ ...tpl, phases });
  };
  return (
    <form className="flex flex-col gap-4 border-l-2 border-hair pl-3" aria-label={t("pianodoc.tpl.form")} onSubmit={(e) => { e.preventDefault(); save.mutate(); }}>
      <SectionTitle>{isNew ? t("pianodoc.tpl.add") : t("pianodoc.tpl.edit")}</SectionTitle>
      <div className="flex flex-wrap gap-3">
        <label className="flex min-w-56 flex-[2] flex-col gap-1">
          <span className="label">{t("pianodoc.tpl.name")}</span>
          <input className="field" required maxLength={200} value={tpl.name} onChange={(e) => setTpl({ ...tpl, name: e.target.value })} />
        </label>
        <label className="flex min-w-40 flex-1 flex-col gap-1">
          <span className="label">{t("pianodoc.tpl.key")}</span>
          <input className="field font-mono" required disabled={!isNew} maxLength={63} value={tpl.key} onChange={(e) => setTpl({ ...tpl, key: e.target.value })} />
        </label>
      </div>
      <label className="flex flex-col gap-1">
        <span className="label">{t("pianodoc.tpl.description")}</span>
        <input className="field" maxLength={1000} value={tpl.description} onChange={(e) => setTpl({ ...tpl, description: e.target.value })} />
      </label>
      <fieldset className="m-0 flex flex-col gap-2 border-0 p-0">
        <legend className="label mb-1 p-0">{t("pianodoc.tpl.phases")}</legend>
        {tpl.phases.map((p, i) => (
          <div key={i} className="flex flex-wrap items-center gap-x-4 gap-y-1">
            <input className="field min-w-48 flex-1" aria-label={t("pianodoc.tpl.phaseName", { n: i + 1 })} value={p.name} maxLength={200} onChange={(e) => setPhase(i, { name: e.target.value })} />
            <label className="flex items-center gap-1.5">
              <input type="checkbox" className="size-5 accent-[var(--accent)]" checked={p.gate} onChange={(e) => setPhase(i, { gate: e.target.checked })} />
              {t("pianodoc.tpl.gate")}
            </label>
            <label className="flex items-center gap-1.5">
              <input type="checkbox" className="size-5 accent-[var(--accent)]" checked={p.build} onChange={(e) => setPhase(i, { build: e.target.checked })} />
              {t("pianodoc.tpl.build")}
            </label>
            <span className="flex gap-1">
              <button type="button" className="btn btn-quiet touch-44" disabled={i === 0} aria-label={t("pianodoc.row.up", { name: p.name })} onClick={() => move(i, -1)}>↑</button>
              <button type="button" className="btn btn-quiet touch-44" disabled={i === tpl.phases.length - 1} aria-label={t("pianodoc.row.down", { name: p.name })} onClick={() => move(i, 1)}>↓</button>
              <button type="button" className="btn btn-quiet touch-44" aria-label={t("pianodoc.row.remove", { name: p.name })} onClick={() => setTpl({ ...tpl, phases: tpl.phases.filter((_, j) => j !== i) })}>×</button>
            </span>
          </div>
        ))}
        <div><button type="button" className="btn touch-44" onClick={() => setTpl({ ...tpl, phases: [...tpl.phases, { name: "", gate: false, build: false }] })}>{t("pianodoc.tpl.addPhase")}</button></div>
      </fieldset>
      {!isNew && (
        <label className="flex items-center gap-1.5">
          <input type="checkbox" className="size-5 accent-[var(--accent)]" checked={tpl.archived} onChange={(e) => setTpl({ ...tpl, archived: e.target.checked })} />
          {t("pianodoc.tpl.archive")}
        </label>
      )}
      <ErrorNote error={save.error} />
      <div className="flex gap-2">
        <button className="btn btn-primary touch-44" disabled={save.isPending}>{t("pianodoc.config.save")}</button>
        <button type="button" className="btn touch-44" onClick={onClose}>{t("pianodoc.tpl.cancel")}</button>
      </div>
    </form>
  );
}
