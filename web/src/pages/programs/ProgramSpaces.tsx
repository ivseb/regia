import { useState } from "react";
import type { Config, Settings } from "../../api/programsApi";
import { Field, useLabels } from "./Fields";

export function ProgramSpaces({
  settings,
  draft,
  change,
}: {
  settings: Settings;
  draft: Config;
  change: (patch: Partial<Config>) => void;
}) {
  const l = useLabels();
  const [query, search] = useState("");
  const selected = draft.spaces ?? [];
  const teams = new Set([...draft.applications, ...draft.assignments].map((x) => x.team));
  teams.add(draft.triage);
  const included = new Set(settings.teams.filter((x) => teams.has(x.id)).map((x) => x.space));
  if (!settings.spaces?.length) return null;
  const found = settings.spaces.filter((s) => s.name.toLowerCase().includes(query.trim().toLowerCase()));
  return (
    <section className="grid gap-2 border-t border-hair pt-4">
      <h3 className="m-0 text-base font-semibold">{l("spaceHeading")}</h3>
      <p className="m-0 text-sm text-muted">{l("spaceHelp")}</p>
      {settings.spaces.length > 8 && (
        <Field label={l("findSpace")}>
          <input type="search" className="input" value={query} onChange={(e) => search(e.target.value)} />
        </Field>
      )}
      <div className="grid max-h-60 overflow-y-auto sm:grid-cols-2">
        {found.length === 0 && (
          <p role="status" className="m-0 text-sm text-muted">
            {l("noSpaceFound")}
          </p>
        )}
        {found.map((s) => {
          const auto = included.has(s.id) && !selected.includes(s.id);
          return (
            <label key={s.id} className="flex min-h-11 items-center gap-2 p-1 text-sm">
              <input
                type="checkbox"
                checked={auto || selected.includes(s.id)}
                disabled={auto}
                onChange={(e) =>
                  change({ spaces: e.target.checked ? [...selected, s.id] : selected.filter((id) => id !== s.id) })
                }
              />
              <span>
                {s.name}
                <small className="block text-muted">
                  {l(s.kind === "knowledge" ? "knowledge" : "boardSpace")}
                  {auto && " · " + l("teamAuto")}
                </small>
              </span>
            </label>
          );
        })}
      </div>
    </section>
  );
}
