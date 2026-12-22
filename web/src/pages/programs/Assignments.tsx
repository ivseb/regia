import type { Config, Settings, Assignment } from "../../api/programsApi";
import { Choice, Field, grid, panel, useLabels } from "./Fields";
const blank = { member: "", group: "", team: "", until: "", duty: "read" };
export function Assignments({
  draft,
  settings,
  change,
}: {
  draft: Config;
  settings: Settings;
  change: (x: Partial<Config>) => void;
}) {
  const l = useLabels();
  const { assignments, applications } = draft;
  const teams = settings.teams.filter((t) => t.ready);
  const update = (i: number, x: Partial<Assignment>) =>
    change({ assignments: assignments.map((a, j) => (i === j ? { ...a, ...x } : a)) });
  const choices = (ids: string[]) => ids.map((id) => ({ id, name: l(id) }));
  return (
    <>
      <h2 className="m-0 text-lg font-bold">{l("assign")}</h2>
      <small>{l("dutiesHelp")}</small>
      {assignments.map((x, i) => {
        const who = x.member ? "member" : x.group ? "group" : x.team ? "team" : "";
        return (
          <div key={i} className={panel}>
            <div className={grid}>
              <Choice
                label="who"
                value={who}
                items={choices(["member", "group", "team"])}
                set={(kind) => update(i, { member: "", group: "", team: "", [kind]: "-" })}
              />
              {who && (
                <Choice
                  label={who}
                  value={x[who] === "-" ? "" : x[who]}
                  items={who === "member" ? settings.members : who === "group" ? settings.groups : settings.teams}
                  set={(value) => update(i, { [who]: value || "-" })}
                />
              )}
              <Choice
                label="duty"
                value={x.duty}
                items={choices(["read", "business", "test", "delivery", "coordinate"])}
                set={(duty) => update(i, { duty })}
              />
              <Field label={l("until")}>
                <input
                  className="input"
                  type="date"
                  value={x.until}
                  onChange={(e) => update(i, { until: e.target.value })}
                />
              </Field>
            </div>
            <button
              type="button"
              className="btn justify-self-start"
              onClick={() => change({ assignments: assignments.filter((_, j) => i !== j) })}
            >
              {l("remove")}
            </button>
          </div>
        );
      })}
      <button
        className="btn justify-self-start"
        type="button"
        onClick={() => change({ assignments: [...assignments, blank] })}
      >
        {l("add")}
      </button>
      <h2 className="m-0 text-lg font-bold">{l("routing")}</h2>
      <small>{l(teams.length ? "routingHelp" : "noTeam")}</small>
      {!!teams.length && (
        <Choice label="triage" optional items={teams} value={draft.triage} set={(triage) => change({ triage })} />
      )}
      {!!applications.length && <small>{l("planningHelp")}</small>}
      {applications.map((x, i) => {
        const edit = (id: string, team: string) =>
          change({
            applications: applications.map((a, j) =>
              i === j ? { id, team, planner: id === x.id ? x.planner : "" } : a,
            ),
          });
        return (
          <div key={i} className={grid}>
            <Choice
              label="application"
              value={x.id}
              items={settings.applications.filter((a) => a.id === x.id || !applications.some((b) => a.id === b.id))}
              set={(id) => {
                const owner = settings.applications.find((a) => a.id === id)?.team;
                edit(id, teams.find((t) => t.id === owner)?.id ?? "");
              }}
            />
            <Choice
              optional={!!draft.triage}
              empty={draft.triage ? "toTriage" : "choose"}
              label="team"
              value={x.team}
              set={(team) => edit(x.id, team)}
              items={teams}
            />
            <Choice
              label="planner"
              optional
              value={x.planner ?? ""}
              items={settings.members.filter((m) => m.id !== draft.owner)}
              set={(planner) => change({ applications: applications.map((a, j) => (i === j ? { ...a, planner } : a)) })}
            />
            <button
              className="btn justify-self-start"
              type="button"
              onClick={() => change({ applications: applications.filter((_, j) => i !== j) })}
            >
              {l("remove")}
            </button>
          </div>
        );
      })}
      {!!teams.length && applications.length < settings.applications.length && (
        <button
          className="btn justify-self-start"
          type="button"
          onClick={() => change({ applications: [...applications, { id: "", team: "" }] })}
        >
          {l("addApp")}
        </button>
      )}
    </>
  );
}
