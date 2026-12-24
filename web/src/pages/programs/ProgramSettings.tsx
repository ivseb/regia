import { useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { PageHeader } from "../../shell";
import { ProgramSpaces } from "./ProgramSpaces";
import { Link, useSearch } from "@tanstack/react-router";
import { programsApi, type Config, type Settings, type Audience } from "../../api/programsApi";
import { ErrorNote, Loading } from "../../components/ui";
import { useT } from "../../i18n/react";
import { Choice, Field, useLabels, grid, panel } from "./Fields";
import { Assignments } from "./Assignments";
import { Publication } from "./Publication";

const empty: Config = {
  triage: "",
  id: "",
  revision: 0,
  name: "",
  mode: "summary",
  owner: "",
  unit: "",
  descendants: false,
  archived: false,
  until: "",
  assignments: [],
  applications: [],
};
export function ProgramSettings() {
  const params = useSearch({ strict: false }) as { unit?: string; id?: string };
  return <SettingsForm key={JSON.stringify([params.id, params.unit])} params={params} />;
}
function SettingsForm({ params }: { params: { unit?: string; id?: string } }) {
  const q = useQuery({ queryKey: ["programs", "settings"], queryFn: programsApi.settings });
  const l = useLabels();
  const t = useT();
  const [id, setId] = useState(params.id ?? "");
  const [unit, setUnit] = useState(params.unit);
  const select = (next: string) => {
    setUnit(undefined);
    setId(next);
  };
  if (q.isPending) return <Loading />;
  if (!q.data) return <ErrorNote error={q.error} />;
  const c = q.data.programs.find((x) => x.id === id) ?? empty;
  return (
    <>
      <PageHeader path={t("programs.path")} title={t("programs.manage")} aiuto={t("programs.settingsHelp")} />
      <div className="grid max-w-4xl gap-5 px-4 pb-10 md:px-7">
        <Link className="text-sm text-accent underline" to="/portal/programs">
          {l("title")}
        </Link>
        {!!q.data.programs.length && (
          <Choice
            optional
            empty="newProgram"
            label="program"
            value={id}
            set={select}
            items={q.data.programs.map((x) => ({ ...x, name: x.archived ? x.name + " · " + l("archived") : x.name }))}
          />
        )}
        <Editor
          key={id + c.revision}
          c={unit && !c.unit && q.data.units.some((u) => u.id === unit) ? { ...c, unit } : c}
          settings={q.data}
          select={select}
        />
        {id && !c.archived && <Publication key={id} program={c} settings={q.data} />}
      </div>
    </>
  );
}

function Editor({ c, settings, select }: { c: Config; settings: Settings; select: (id: string) => void }) {
  const l = useLabels();
  const qc = useQueryClient();
  const [draft, set] = useState(c);
  const save = useMutation({
    mutationFn: (preview: boolean) => programsApi.save(draft, preview),
    onSuccess: async (r, preview) => {
      if (preview) return;
      await qc.invalidateQueries();
      select(r.id);
    },
  });
  const change = (x: Partial<Config>) => {
    save.reset();
    set({ ...draft, ...x });
  };
  const previewed = !!save.data && save.variables;
  return (
    <form
      className={panel}
      onSubmit={(e) => {
        e.preventDefault();
        save.mutate(!previewed);
      }}
    >
      <fieldset className="grid min-w-0 gap-4 border-0 p-0" disabled={save.isPending}>
        <div className={grid}>
          <Field label={l("name")}>
            <input
              required
              maxLength={120}
              className="input"
              value={draft.name}
              onChange={(e) => change({ name: e.target.value })}
            />
          </Field>
          <Choice
            label="owner"
            items={settings.members}
            value={draft.owner}
            set={(owner) =>
              change({
                owner,
                applications: draft.applications.map((x) => (x.planner === owner ? { ...x, planner: "" } : x)),
              })
            }
          />
          <Choice
            label="mode"
            items={["restricted", "summary", "open"].map((id) => ({ id, name: l(id) }))}
            value={draft.mode}
            set={(mode) => change({ mode })}
          />
          <Field label={l("until")}>
            <input
              className="input"
              type="date"
              value={draft.until}
              onChange={(e) => change({ until: e.target.value })}
            />
          </Field>
          <Choice label="unit" optional items={settings.units} value={draft.unit} set={(unit) => change({ unit })} />
          {draft.unit && (
            <label className="self-end">
              <input
                type="checkbox"
                checked={draft.descendants}
                onChange={(e) => change({ descendants: e.target.checked })}
              />{" "}
              {l("children")}
            </label>
          )}
        </div>
        <Assignments settings={settings} draft={draft} change={change} />
        <ProgramSpaces settings={settings} draft={draft} change={change} />
        {draft.id && (
          <label>
            <input type="checkbox" checked={draft.archived} onChange={(e) => change({ archived: e.target.checked })} />{" "}
            {l("archive")}
          </label>
        )}
      </fieldset>
      <ErrorNote error={save.error} />
      {previewed && save.data && (
        <div className={grid} role="status">
          <People items={save.data.before} heading={l("before")} />
          <People items={save.data.after} heading={l("after")} />
          {draft.applications
            .filter(
              (x) =>
                x.planner &&
                !save.data?.after.some(
                  (p) =>
                    p.id === x.planner &&
                    p.planning.includes(settings.applications.find((a) => a.id === x.id)?.name ?? ""),
                ),
            )
            .map((x) => (
              <p key={x.id}>
                {settings.applications.find((a) => a.id === x.id)?.name} ·{" "}
                {settings.members.find((m) => m.id === x.planner)?.name} · {l("inactivePlanner")}
              </p>
            ))}
        </div>
      )}
      <button disabled={save.isPending} className="btn btn-primary min-h-11 justify-self-start">
        {l(previewed ? "publish" : "preview")}
      </button>
    </form>
  );
}
function People({ items, heading }: { items: Audience; heading: string }) {
  const l = useLabels();
  return (
    <div>
      <strong>
        {heading} · {items.length}
      </strong>
      <ul className="max-h-60 overflow-y-auto pl-4">
        {items.map((p) => (
          <li key={p.id}>
            {p.name} · {p.duties.map(l).join(", ")}
            {p.planning.length > 0 && (
              <div>
                {l("prepares")} {p.planning.join(", ")}
              </div>
            )}
          </li>
        ))}
      </ul>
    </div>
  );
}
