import { useState } from "react";
import { useMutation, useQueryClient } from "@tanstack/react-query";
import { testingApi, type RunView } from "../../api/testingApi";
import type { Overview } from "../../api/programsApi";
import { ErrorNote } from "../../components/ui";
import { useLabels, panel, Field, Choice } from "./Fields";

export function AssignedTests({ tasks }: { tasks: Overview["tasks"] }) {
  const l = useLabels();
  const qc = useQueryClient();
  const [run, set] = useState<RunView>();
  const act = useMutation({
    mutationFn: (operation: () => Promise<RunView>) => operation(),
    onSuccess: (r) => {
      set(r.in_progress ? r : undefined);
      void qc.invalidateQueries({ queryKey: ["programs"] });
    },
  });
  if (!tasks.length) return null;
  return (
    <section className={panel}>
      <h2 className="m-0 text-lg font-bold">{l("tasks")}</h2>
      {tasks.map((task) => (
        <div key={task.id}>
          <button
            className="btn min-h-11 w-full justify-start whitespace-normal text-left"
            disabled={act.isPending}
            onClick={() => act.mutate(() => testingApi.startRun(task.id))}
          >
            {task.cycle} · {task.version} · {task.name}
          </button>
          {task.id === run?.item_id && run.can.execute && (
            <fieldset className="grid min-w-0 gap-4 border-0 py-3" disabled={act.isPending}>
              {run.preconditions && <p>{run.preconditions}</p>}
              {run.steps.map((s) => (
                <div className={panel} key={s.position}>
                  <strong>
                    {s.position} · {s.action}
                  </strong>
                  {s.data && <span>{s.data}</span>}
                  <span>
                    {l("expected")} · {s.expected}
                  </span>
                  <Field label={l("observed")}>
                    <textarea
                      rows={2}
                      className="input"
                      value={s.actual}
                      onChange={(e) =>
                        set({ ...run, steps: run.steps.map((x) => (x === s ? { ...s, actual: e.target.value } : x)) })
                      }
                    />
                  </Field>
                  <div className="flex flex-wrap gap-2">
                    {(["passed", "failed", "blocked"] as const).map((status) => (
                      <button
                        className={"btn min-h-11 " + (status === s.status ? "btn-primary" : "")}
                        aria-pressed={status === s.status}
                        key={status}
                        onClick={() =>
                          act.mutate(() => testingApi.recordStep(run.id, s.position, { status, actual: s.actual }))
                        }
                      >
                        {l(status)}
                      </button>
                    ))}
                  </div>
                  {s.bug ? (
                    <strong>
                      {s.bug.key} · {s.bug.title}
                    </strong>
                  ) : (
                    s.status === "failed" &&
                    run.can.bug &&
                    !!run.bug_spaces.length && (
                      <form
                        className="grid gap-2"
                        onSubmit={(e) => {
                          e.preventDefault();
                          const severity = String(new FormData(e.currentTarget).get("severity"));
                          act.mutate(() => testingApi.bugFromStep(run.id, s.position, { severity }));
                        }}
                      >
                        <Choice
                          label="severity"
                          name="severity"
                          items={["critical", "high", "medium", "low"].map((id) => ({ id, name: l(id) }))}
                        />
                        <button className="btn">{l("report")}</button>
                      </form>
                    )
                  )}
                </div>
              ))}
              {run.steps.length ? (
                <button className="btn btn-primary" onClick={() => act.mutate(() => testingApi.finishRun(run.id))}>
                  {l("finish")}
                </button>
              ) : (
                <div className="flex gap-2">
                  {["passed", "failed", "blocked"].map((status) => (
                    <button
                      key={status}
                      className="btn"
                      onClick={() => act.mutate(() => testingApi.finishRun(run.id, { status }))}
                    >
                      {l(status)}
                    </button>
                  ))}
                </div>
              )}
            </fieldset>
          )}
        </div>
      ))}
      <ErrorNote error={act.error} />
    </section>
  );
}
