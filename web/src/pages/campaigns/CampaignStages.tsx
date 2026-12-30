import { useState, type FormEvent } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useT } from "../../i18n/react";
import { OptionSelect } from "../../components/select";
import { ErrorNote, SectionTitle, date, useSingleSubmission } from "../../components/ui";
import { campagnaApi, type CampagnaPagina, type StageInput, type Scadenza } from "../../api/campagnaApi";
import { CampaignRules } from "./CampaignRules";
import { intervallo, deadlineStatus } from "./campaign-ui";

// Fasi e scadenze: la linea del tempo delle fasi (si rinominano e si spostano) e le scadenze per gruppo.

export function CampaignStages({ c }: { c: CampagnaPagina }) {
  const editable = c.can_manage && c.status !== "closed";
  return (
    <>
      <Fasi c={c} editable={editable} />
      <CampaignRules c={c} />
      <Scadenze c={c} editable={editable} />
    </>
  );
}

function Fasi({ c, editable }: { c: CampagnaPagina; editable: boolean }) {
  const t = useT();
  const qc = useQueryClient();
  const [edit, setEdit] = useState<StageInput[] | null>(null);
  const save = useSingleSubmission({
    mutationFn: (phases: StageInput[]) => campagnaApi.update(c.id, { phases }),
    onSuccess: async () => {
      await qc.invalidateQueries({ queryKey: ["campagne"] });
      setEdit(null);
    },
  });
  const set = (i: number, patch: Partial<StageInput>) =>
    setEdit((e) => e && e.map((f, j) => (j === i ? { ...f, ...patch } : f)));
  return (
    <section className="flex flex-col gap-3" aria-label={t("campaign.fasi.titolo")}>
      <SectionTitle
        aside={
          editable && !edit ? (
            <button
              className="btn px-2 py-0.5"
              onClick={() =>
                setEdit(
                  c.phases.map((p) => ({ key: p.key, label: p.label, starts_on: p.starts_on, ends_on: p.ends_on })),
                )
              }
              data-testid="modifica-fasi"
            >
              {t("campaign.fasi.modifica")}
            </button>
          ) : undefined
        }
      >
        {t("campaign.fasi.titolo")}
      </SectionTitle>
      {!edit && (
        <ol className="m-0 grid list-none gap-3 p-0 sm:grid-cols-2 xl:grid-cols-4" data-testid="linea-fasi">
          {c.phases.map((p, i) => (
            <li
              key={p.key}
              aria-current={p.current ? "step" : undefined}
              className={`flex min-w-0 flex-col gap-1 border p-3 ${p.current ? "border-2 border-accent" : "border-hair"}`}
            >
              <span className="label text-muted">{t("campaign.fasi.passo", { n: i + 1 })}</span>
              <span className="font-semibold break-words">{p.label}</span>
              <span className="text-[12.5px] text-muted">{intervallo(t, p)}</span>
              {p.current && <span className="text-[12px] font-semibold text-accent">{t("campaign.currentStage")}</span>}
            </li>
          ))}
        </ol>
      )}
      {edit && (
        <form
          className="flex flex-col gap-3"
          onSubmit={(e: FormEvent) => {
            e.preventDefault();
            save.mutate(edit);
          }}
          data-testid="form-fasi"
        >
          {edit.map((f, i) => (
            <fieldset key={f.key} className="m-0 grid gap-2 border border-hair p-3 sm:grid-cols-3">
              <legend className="px-1 text-[12.5px] text-muted">{t("campaign.fasi.passo", { n: i + 1 })}</legend>
              <label className="flex min-w-0 flex-col gap-1">
                <span className="label text-muted">{t("campaign.fasi.nome")}</span>
                <input
                  className="field"
                  required
                  maxLength={120}
                  value={f.label}
                  onChange={(e) => set(i, { label: e.target.value })}
                />
              </label>
              <label className="flex min-w-0 flex-col gap-1">
                <span className="label text-muted">{t("campaign.fasi.inizio")}</span>
                <input
                  className="field"
                  type="date"
                  value={f.starts_on ?? ""}
                  onChange={(e) => set(i, { starts_on: e.target.value || null })}
                />
              </label>
              <label className="flex min-w-0 flex-col gap-1">
                <span className="label text-muted">{t("campaign.fasi.fine")}</span>
                <input
                  className="field"
                  type="date"
                  value={f.ends_on ?? ""}
                  onChange={(e) => set(i, { ends_on: e.target.value || null })}
                />
              </label>
            </fieldset>
          ))}
          <ErrorNote error={save.error} />
          <div className="flex flex-wrap gap-2">
            <button className="btn btn-primary" disabled={save.isPending}>
              {t("campaign.fasi.salva")}
            </button>
            <button type="button" className="btn" onClick={() => setEdit(null)}>
              {t("common.cancel")}
            </button>
          </div>
        </form>
      )}
    </section>
  );
}

function Scadenze({ c, editable }: { c: CampagnaPagina; editable: boolean }) {
  const t = useT();
  const qc = useQueryClient();
  const remove = useMutation({
    mutationFn: (id: string) => campagnaApi.deleteDeadline(c.id, id),
    onSuccess: () => qc.invalidateQueries({ queryKey: ["campagne"] }),
  });
  const ordine = [...c.deadlines].sort((a, b) => a.due_on.localeCompare(b.due_on));
  if (!editable && ordine.length === 0) return null;
  return (
    <section className="flex flex-col gap-3" aria-label={t("campaign.scad.titolo")}>
      <SectionTitle>{t("campaign.scad.titolo")}</SectionTitle>
      <p className="m-0 max-w-3xl text-[13px] text-muted">{t("campaign.scad.aiuto")}</p>
      {ordine.length > 0 && (
        <ul className="m-0 flex list-none flex-col gap-2 p-0" data-testid="elenco-scadenze">
          {ordine.map((s) => (
            <DeadlineRow key={s.id} s={s} onRemove={editable ? () => remove.mutate(s.id) : undefined} />
          ))}
        </ul>
      )}
      <ErrorNote error={remove.error} />
      {editable && <NewDeadline c={c} />}
    </section>
  );
}

function DeadlineRow({ s, onRemove }: { s: Scadenza; onRemove?: () => void }) {
  const t = useT();
  const late = s.status === "late";
  return (
    <li
      data-testid={late ? "scadenza-superata" : "scadenza"}
      className={`flex flex-col gap-1 border p-3 sm:flex-row sm:items-center sm:gap-4 ${late ? "border-2 border-danger" : "border-hair"}`}
    >
      <div className="flex min-w-0 flex-1 flex-col gap-0.5">
        <span className="font-semibold break-words">
          {s.phase_label} ·{" "}
          {s.group_value ? [s.group_label, s.subgroup_label].filter(Boolean).join(" / ") : t("campaign.scad.tutti")}
        </span>
        <span className={`text-[12.5px] ${late ? "font-semibold text-danger" : "text-muted"}`}>
          {deadlineStatus(t, s)}
        </span>
        {s.note && <span className="text-[12.5px] break-words text-muted">{s.note}</span>}
      </div>
      <span className="tabular text-[13.5px] font-medium">{date(s.due_on)}</span>
      {onRemove && (
        <button
          className="btn px-2 py-0.5"
          onClick={onRemove}
          aria-label={t("campaign.scad.drop", { name: s.phase_label })}
        >
          {t("campaign.scad.remove")}
        </button>
      )}
    </li>
  );
}

function NewDeadline({ c }: { c: CampagnaPagina }) {
  const t = useT();
  const qc = useQueryClient();
  const groups = useQuery({ queryKey: ["campagne", c.id, "gruppi"], queryFn: () => campagnaApi.groups(c.id) });
  const [phase, setPhase] = useState(c.phases[0]?.key ?? "");
  const [group, setGroup] = useState("");
  const [sub, setSub] = useState("");
  const [due, setDue] = useState("");
  const [note, setNote] = useState("");
  const add = useSingleSubmission({
    mutationFn: () =>
      campagnaApi.setDeadline(c.id, {
        phase_key: phase,
        group_value: group || null,
        subgroup_value: sub || null,
        due_on: due,
        note,
      }),
    onSuccess: async () => {
      setDue("");
      setNote("");
      await qc.invalidateQueries({ queryKey: ["campagne"] });
    },
  });
  return (
    <form
      className="flex flex-col gap-3 border border-hair p-3"
      aria-label={t("campaign.scad.nuova")}
      onSubmit={(e) => {
        e.preventDefault();
        add.mutate();
      }}
      data-testid="form-scadenza"
    >
      <h3 className="m-0 text-[14px] font-semibold">{t("campaign.scad.nuova")}</h3>
      <div className="grid gap-3 sm:grid-cols-2 lg:grid-cols-4">
        <label className="flex min-w-0 flex-col gap-1">
          <span className="label text-muted">{t("campaign.scad.fase")}</span>
          <OptionSelect
            className="field"
            required
            value={phase}
            onChange={setPhase}
            options={c.phases.map((p) => ({ value: p.key, label: p.label }))}
          />
        </label>
        <label className="flex min-w-0 flex-col gap-1">
          <span className="label text-muted">{t("campaign.scad.gruppo")}</span>
          <OptionSelect
            className="field"
            value={group}
            onChange={setGroup}
            noneLabel={t("campaign.scad.tutti")}
            options={groups.data?.groups.map((g) => ({ value: g.value, label: g.label })) ?? []}
          />
        </label>
        {c.subgroup_field && (
          <label className="flex min-w-0 flex-col gap-1">
            <span className="label text-muted">{t("campaign.scad.subgroup")}</span>
            <OptionSelect
              className="field"
              value={sub}
              onChange={setSub}
              noneLabel={t("campaign.scad.tutti")}
              options={groups.data?.subgroups.map((g) => ({ value: g.value, label: g.label })) ?? []}
            />
          </label>
        )}
        <label className="flex min-w-0 flex-col gap-1">
          <span className="label text-muted">{t("campaign.scad.data")}</span>
          <input className="field" type="date" required value={due} onChange={(e) => setDue(e.target.value)} />
        </label>
        <label className="flex min-w-0 flex-col gap-1 sm:col-span-2">
          <span className="label text-muted">{t("campaign.scad.nota")}</span>
          <input className="field" maxLength={500} value={note} onChange={(e) => setNote(e.target.value)} />
        </label>
      </div>
      <ErrorNote error={add.error} />
      <div>
        <button className="btn btn-primary" disabled={add.isPending || !due || !phase}>
          {t("campaign.scad.fixed")}
        </button>
      </div>
    </form>
  );
}
