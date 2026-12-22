// Configurazione → Progetti → Modelli di piano: le fasi di partenza di un progetto. I quattro modelli di sempre sono di
// sistema e non si cambiano; l'organizzazione aggiunge i suoi (per esempio le fasi del suo SDLC a cascata), con il
// cancello acceso o spento fase per fase. Un modello archiviato non si offre più ai progetti nuovi.
import { useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { PageHeader } from "../../shell";
import { ErrorNote, Loading, SectionTitle } from "../../components/ui";
import { useT } from "../../i18n/react";
import { projectsApi } from "../../api/projectsApi";
import { plandocApi, type PlanTemplate } from "../../api/docplanApi";
import type { Key } from "../../i18n/core";
import { ConditionBuilder } from "../processEditor/ConditionBuilder";
import { factValueNames, humanFact } from "../processEditor/model";
import { phrase } from "../../configHub/groups";
import { useTypeFacts } from "../../api/configHubApi";

/** Le fasi dei modelli di sistema che hanno una riga di spiegazione. */
const FASI = [
  "Analisi",
  "Disegno",
  "Sviluppo",
  "Realizzazione",
  "Test",
  "Collaudo",
  "Rilascio",
  "Gara",
  "Esecuzione",
  "Accettazione",
];

/** La chiave si ricava dal nome: minuscole senza accenti, parole unite da «_», sempre unica tra i modelli esistenti. */
export function keyFromName(name: string, taken: string[]): string {
  let base = name
    .normalize("NFD")
    .replace(/[\u0300-\u036f]/g, "")
    .toLowerCase()
    .replace(/[^a-z0-9]+/g, "_")
    .replace(/^_+|_+$/g, "")
    .replace(/^[^a-z]+/, "")
    .slice(0, 56);
  if (!base) return "";
  let key = base;
  for (let n = 2; taken.includes(key); n++) key = `${base}_${n}`;
  return key;
}

/** «Dimensione del progetto è Grande»: la condizione di una fase in parole. */
function useWhen(): (when: string) => string {
  const t = useT();
  const facts = useTypeFacts("project");
  const names = Object.fromEntries(facts.facts.map((f) => [f.key, f.name || humanFact(f.key)]));
  const values = factValueNames(facts.facts);
  return (when) => (when.trim() ? phrase(when, names, values) : t("docplan.tpl.always"));
}

const blank = (): PlanTemplate => ({
  key: "",
  name: "",
  description: "",
  phases: [{ name: "", gate: false, build: false }],
  system: false,
  archived: false,
});

export function ModelliPianoPage() {
  const t = useT();
  return (
    <>
      <PageHeader path={t("docplan.config.path")} title={t("docplan.tpl.title")} aiuto={t("docplan.tpl.intro")} />
      <div className="flex max-w-4xl flex-col gap-6 px-4 pb-12 md:px-7">
        <Templates />
      </div>
    </>
  );
}

function Templates() {
  const t = useT();
  const list = useQuery({ queryKey: ["docplan", "templates"], queryFn: plandocApi.templates });
  const settings = useQuery({ queryKey: ["project-settings"], queryFn: projectsApi.settings, staleTime: 60_000 });
  const quando = useWhen();
  const [edit, setEdit] = useState<PlanTemplate | null>(null);
  const [formId, setFormId] = useState(0);
  const open = (x: PlanTemplate) => {
    setFormId((n) => n + 1);
    setEdit(x);
  };
  if (list.error) return <ErrorNote error={list.error} />;
  if (!list.data) return <Loading className="m-0 text-muted" />;
  const canEdit = settings.data?.can_edit ?? false;
  return (
    <section className="flex flex-col gap-4" aria-label={t("docplan.tpl.title")} data-testid="docplan-templates-list">
      <ul className="m-0 flex list-none flex-col p-0">
        {list.data.items.map((x) => (
          <li key={x.key} className="flex flex-wrap items-start gap-x-4 gap-y-1 border-b border-hair py-2">
            <span className="flex min-w-48 flex-1 flex-col">
              <span className="font-semibold">
                {x.name}
                {x.system && (
                  <span className="ml-2 text-[11.5px] font-normal text-muted">{t("docplan.tpl.system")}</span>
                )}
                {x.archived && (
                  <span className="ml-2 text-[11.5px] font-normal text-muted">{t("docplan.tpl.archived")}</span>
                )}
              </span>
              {/* la chiave tecnica non si mostra nell'elenco: si legge il nome e le fasi. */}
              <span className="text-[12.5px] text-muted">
                {x.phases
                  .map(
                    (p) =>
                      p.name +
                      (p.gate ? " ◆" : "") +
                      (p.when ? ` (${t("docplan.tpl.onlyIf", { when: quando(p.when) })})` : ""),
                  )
                  .join(" → ")}
              </span>
              {x.system && (
                <details className="mt-1">
                  <summary className="cursor-pointer text-[12.5px] text-accent underline">
                    {t("docplan.tpl.fasi")}
                  </summary>
                  <ul className="m-0 mt-1 flex list-none flex-col gap-0.5 p-0 text-[12.5px] text-muted">
                    {x.phases.map((p) => (
                      <li key={p.name}>
                        <span className="font-semibold text-fg">{p.name}</span>
                        {FASI.includes(p.name) ? <> · {t(`docplan.tpl.fase.${p.name}` as Key)}</> : null}
                      </li>
                    ))}
                  </ul>
                </details>
              )}
            </span>
            <span className="flex flex-wrap gap-2">
              {canEdit && !x.system && (
                <button type="button" className="btn touch-44" onClick={() => open(structuredClone(x))}>
                  {t("docplan.tpl.edit")}
                </button>
              )}
              {canEdit && (
                <button
                  type="button"
                  className="btn touch-44"
                  aria-label={t("docplan.tpl.duplicateOf", { name: x.name })}
                  onClick={() =>
                    open({
                      ...structuredClone(x),
                      key: "",
                      name: t("docplan.tpl.copyName", { name: x.name }),
                      system: false,
                      archived: false,
                    })
                  }
                >
                  {t("docplan.tpl.duplicate")}
                </button>
              )}
            </span>
          </li>
        ))}
      </ul>
      <p className="m-0 text-[12px] text-muted">
        {t("docplan.tpl.legend")} {t("docplan.tpl.systemHint")}
      </p>
      {canEdit && !edit && (
        <div>
          <button type="button" className="btn touch-44" onClick={() => open(blank())}>
            {t("docplan.tpl.add")}
          </button>
        </div>
      )}
      {edit && (
        <TemplateForm
          key={formId}
          value={edit}
          isNew={!list.data.items.some((x) => x.key === edit.key)}
          taken={list.data.items.map((x) => x.key)}
          onClose={() => setEdit(null)}
        />
      )}
    </section>
  );
}

function TemplateForm({
  value,
  isNew,
  taken,
  onClose,
}: {
  value: PlanTemplate;
  isNew: boolean;
  taken: string[];
  onClose: () => void;
}) {
  const t = useT();
  const qc = useQueryClient();
  const quando = useWhen();
  const [tpl, setTpl] = useState(value);
  // La fase di cui si sta scrivendo la condizione.
  const [cond, setCond] = useState<number | null>(null);
  // La chiave segue il nome finché chi compila non la tocca.
  const [keyTouched, setKeyTouched] = useState(!isNew || value.key !== "");
  const save = useMutation({
    mutationFn: () =>
      plandocApi.saveTemplate({
        ...tpl,
        key: tpl.key || keyFromName(tpl.name, taken),
        phases: tpl.phases.filter((p) => p.name.trim()),
      }),
    onSuccess: () => {
      qc.invalidateQueries({ queryKey: ["docplan", "templates"] });
      onClose();
    },
  });
  const setPhase = (i: number, p: Partial<PlanTemplate["phases"][number]>) =>
    setTpl({ ...tpl, phases: tpl.phases.map((x, j) => (j === i ? { ...x, ...p } : x)) });
  const move = (i: number, d: -1 | 1) => {
    const phases = [...tpl.phases];
    [phases[i], phases[i + d]] = [phases[i + d], phases[i]];
    setCond(null);
    setTpl({ ...tpl, phases });
  };
  return (
    <form
      className="flex flex-col gap-4 border-l-2 border-hair pl-3"
      aria-label={t("docplan.tpl.form")}
      onSubmit={(e) => {
        e.preventDefault();
        save.mutate();
      }}
    >
      <SectionTitle>{isNew ? t("docplan.tpl.add") : t("docplan.tpl.edit")}</SectionTitle>
      <div className="flex flex-wrap gap-3">
        <label className="flex min-w-56 flex-[2] flex-col gap-1">
          <span className="label">{t("docplan.tpl.name")}</span>
          <input
            className="field"
            required
            maxLength={200}
            value={tpl.name}
            onChange={(e) =>
              setTpl({
                ...tpl,
                name: e.target.value,
                key: isNew && !keyTouched ? keyFromName(e.target.value, taken) : tpl.key,
              })
            }
          />
        </label>
        <label className="flex min-w-40 flex-1 flex-col gap-1">
          <span className="label">{t("docplan.tpl.key")}</span>
          <input
            className="field font-mono"
            disabled={!isNew}
            maxLength={63}
            value={tpl.key}
            aria-describedby={isNew ? "tpl-chiave-aiuto" : undefined}
            onChange={(e) => {
              setKeyTouched(true);
              setTpl({ ...tpl, key: e.target.value });
            }}
          />
          {isNew && (
            <span id="tpl-chiave-aiuto" className="text-[12px] text-muted">
              {t("docplan.tpl.keyAuto")}
            </span>
          )}
        </label>
      </div>
      <label className="flex flex-col gap-1">
        <span className="label">{t("docplan.tpl.description")}</span>
        <input
          className="field"
          maxLength={1000}
          value={tpl.description}
          onChange={(e) => setTpl({ ...tpl, description: e.target.value })}
        />
      </label>
      <fieldset className="m-0 flex flex-col gap-2 border-0 p-0">
        <legend className="label mb-1 p-0">{t("docplan.tpl.phases")}</legend>
        <p id="tpl-build-aiuto" className="m-0 text-[12.5px] text-muted">
          {t("docplan.tpl.buildHint")}
        </p>
        {tpl.phases.map((p, i) => (
          <div key={i} className="flex flex-wrap items-center gap-x-4 gap-y-1">
            <input
              className="field min-w-48 flex-1"
              aria-label={t("docplan.tpl.phaseName", { n: i + 1 })}
              value={p.name}
              maxLength={200}
              onChange={(e) => setPhase(i, { name: e.target.value })}
            />
            <label className="flex items-center gap-1.5">
              <input
                type="checkbox"
                className="size-5 accent-[var(--accent)]"
                checked={p.gate}
                onChange={(e) => setPhase(i, { gate: e.target.checked })}
              />
              {t("docplan.tpl.gate")}
            </label>
            <label className="flex items-center gap-1.5">
              <input
                type="checkbox"
                className="size-5 accent-[var(--accent)]"
                aria-describedby="tpl-build-aiuto"
                checked={p.build}
                onChange={(e) => setPhase(i, { build: e.target.checked })}
              />
              {t("docplan.tpl.build")}
            </label>
            <span className="flex gap-1">
              <button
                type="button"
                className="btn btn-quiet touch-44"
                disabled={i === 0}
                aria-label={t("docplan.row.up", { name: p.name })}
                onClick={() => move(i, -1)}
              >
                ↑
              </button>
              <button
                type="button"
                className="btn btn-quiet touch-44"
                disabled={i === tpl.phases.length - 1}
                aria-label={t("docplan.row.down", { name: p.name })}
                onClick={() => move(i, 1)}
              >
                ↓
              </button>
              <button
                type="button"
                className="btn btn-quiet touch-44"
                aria-label={t("docplan.row.remove", { name: p.name })}
                onClick={() => {
                  setCond(null);
                  setTpl({ ...tpl, phases: tpl.phases.filter((_, j) => j !== i) });
                }}
              >
                ×
              </button>
            </span>
            <div className="flex w-full flex-col gap-2 text-[12.5px]" data-testid="tpl-fase-quando">
              <span className="text-muted">
                {t("docplan.tpl.when")}: <span className="text-fg">{quando(p.when ?? "")}</span>{" "}
                <button
                  type="button"
                  className="text-accent underline"
                  aria-expanded={cond === i}
                  aria-label={t("docplan.tpl.whenEditOf", { name: p.name || String(i + 1) })}
                  onClick={() => setCond(cond === i ? null : i)}
                >
                  {cond === i ? t("docplan.tpl.whenClose") : t("docplan.tpl.whenEdit")}
                </button>
              </span>
              {cond === i && (
                <div className="border-l-2 border-hair pl-3">
                  <ConditionBuilder
                    label={t("docplan.tpl.when")}
                    value={p.when ?? ""}
                    type="project"
                    noun={t("docplan.row.progetti")}
                    empty={t("docplan.tpl.always")}
                    onChange={(v) => setPhase(i, { when: v })}
                  />
                  <p className="m-0 mt-2 max-w-xl text-[12.5px] text-muted">{t("docplan.tpl.whenHint")}</p>
                </div>
              )}
            </div>
          </div>
        ))}
        <div>
          <button
            type="button"
            className="btn touch-44"
            onClick={() => setTpl({ ...tpl, phases: [...tpl.phases, { name: "", gate: false, build: false }] })}
          >
            {t("docplan.tpl.addPhase")}
          </button>
        </div>
      </fieldset>
      {!isNew && (
        <label className="flex items-center gap-1.5">
          <input
            type="checkbox"
            className="size-5 accent-[var(--accent)]"
            checked={tpl.archived}
            onChange={(e) => setTpl({ ...tpl, archived: e.target.checked })}
          />
          {t("docplan.tpl.archive")}
        </label>
      )}
      <ErrorNote error={save.error} />
      <div className="flex gap-2">
        <button className="btn btn-primary touch-44" disabled={save.isPending}>
          {t("docplan.config.save")}
        </button>
        <button type="button" className="btn touch-44" onClick={onClose}>
          {t("docplan.tpl.cancel")}
        </button>
      </div>
    </form>
  );
}
