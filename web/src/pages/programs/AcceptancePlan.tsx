import { useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { programsApi, type Plan, type Target } from "../../api/programsApi";
import { ErrorNote } from "../../components/ui";
import { useLabels, Choice, grid, panel, Field } from "./Fields";
import { Conditions } from "./Conditions";

export function AcceptancePlan({ cycle }: { cycle: string }) {
  const l = useLabels();
  const q = useQuery({ queryKey: ["testing", "plan", cycle], queryFn: () => programsApi.plan(cycle) });
  const p = q.data;
  if (q.error) return <ErrorNote error={q.error} />;
  if (!p?.programs.length) return null;
  return (
    <section className={panel}>
      <h2 className="m-0 text-lg font-bold">{l("plan")}</h2>
      {p.targets.map((x) => (
        <div key={x.program} className="flex flex-wrap justify-between gap-2">
          <strong>
            {p.programs.find((a) => a.id === x.program)?.name} · {l(x.mandatory ? "mandatory" : "advisory")}
          </strong>
          <span>
            {p.members.find((m) => m.id === x.signer)?.name} · {l("status." + x.status)}
          </span>
        </div>
      ))}
      {p.uncovered && <p className="m-0 text-danger">{l("uncovered")}</p>}
      <PlanEditor key={p.revision} p={p} />
      {p.days > 0 && <Conditions p={p} cycle={cycle} />}
    </section>
  );
}

function PlanEditor({ p }: { p: Plan }) {
  const l = useLabels();
  const qc = useQueryClient();
  const [draft, set] = useState(p);
  const [refs, change] = useState(p.requirements.join(", "));
  const update = (i: number, x: Partial<Target>) =>
    set({ ...draft, targets: draft.targets.map((a, j) => (i === j ? { ...a, ...x } : a)) });
  const save = useMutation({
    mutationFn: () =>
      programsApi.savePlan(p.anchor, {
        revision: p.revision,
        targets: draft.targets.map(({ program, signer, cycle, mandatory }) => ({ program, signer, cycle, mandatory })),
        requirements: refs.split(/[,\s]+/).filter(Boolean),
        days: draft.days,
        warning_days: draft.warning_days,
        final_body: draft.final_body,
        final_member: draft.final_member,
      }),
    onSuccess: () => qc.invalidateQueries({ queryKey: ["testing"] }),
  });
  return (
    <details>
      <summary className="cursor-pointer py-2 text-accent underline">{l("editPlan")}</summary>
      <form
        className="grid gap-3"
        onSubmit={(e) => {
          e.preventDefault();
          save.mutate();
        }}
      >
        <p className="m-0 text-sm">{l("planHelp")}</p>
        {draft.targets.map((x, i) => (
          <div className={panel} key={i}>
            <div className={grid}>
              <Choice
                label="program"
                items={p.programs.filter((a) => a.id === x.program || !draft.targets.some((y) => y.program === a.id))}
                value={x.program}
                set={(program) => update(i, { program, signer: p.programs.find((a) => a.id === program)?.owner ?? "" })}
              />
              <Choice label="signer" items={p.members} value={x.signer} set={(signer) => update(i, { signer })} />
              <Choice
                label="cycle"
                optional
                empty="status.missing"
                items={p.cycles.filter(
                  (c) => !draft.targets.some((y) => y.cycle === c.id && y.mandatory !== x.mandatory),
                )}
                value={x.cycle}
                set={(cycle) => update(i, { cycle })}
              />
              <label className="self-end">
                <input
                  type="checkbox"
                  checked={x.mandatory}
                  onChange={(e) =>
                    update(i, {
                      mandatory: e.target.checked,
                      cycle: draft.targets.some((y, j) => j !== i && y.cycle === x.cycle) ? "" : x.cycle,
                    })
                  }
                />{" "}
                {l("mandatory")}
              </label>
            </div>
            <button
              className="btn justify-self-start"
              type="button"
              onClick={() => set({ ...draft, targets: draft.targets.filter((_, j) => i !== j) })}
            >
              {l("remove")}
            </button>
          </div>
        ))}
        {draft.targets.length < p.programs.length && (
          <button
            type="button"
            className="btn justify-self-start"
            onClick={() =>
              set({
                ...draft,
                targets: [
                  ...draft.targets,
                  { program: "", signer: "", cycle: draft.targets.length ? "" : p.anchor, mandatory: true },
                ],
              })
            }
          >
            {l("addTarget")}
          </button>
        )}
        <div className={grid}>
          <Choice
            optional
            label="finalMember"
            items={p.members}
            value={draft.final_member}
            set={(final_member) => set({ ...draft, final_member, final_body: "" })}
          />
          <Choice
            optional
            label="finalBody"
            items={p.bodies}
            value={draft.final_body}
            set={(final_body) => set({ ...draft, final_body, final_member: "" })}
          />
          <Field label={l("requirements")}>
            <input className="input" value={refs} onChange={(e) => change(e.target.value)} />
          </Field>
          {draft.days > 0 && (
            <Field label={l("warningDays")}>
              <input
                type="number"
                min={0}
                max={365}
                value={draft.warning_days}
                onChange={(e) => set({ ...draft, warning_days: Number(e.target.value) })}
                className="input"
              />
              <small>{l("noticeHelp")}</small>
            </Field>
          )}
          <Field label={l("days")}>
            <input
              type="number"
              min={0}
              max={365}
              className="input"
              value={draft.days}
              onChange={(e) => set({ ...draft, days: Number(e.target.value) })}
            />
          </Field>
        </div>
        <ErrorNote error={save.error} />
        <button className="btn btn-primary justify-self-start" disabled={!draft.targets.length || save.isPending}>
          {l("savePlan")}
        </button>
      </form>
    </details>
  );
}
