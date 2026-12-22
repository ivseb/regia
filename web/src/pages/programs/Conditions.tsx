import { useMutation, useQueryClient } from "@tanstack/react-query";
import { programsApi, type Plan } from "../../api/programsApi";
import { ErrorNote, date } from "../../components/ui";
import { useLabels, Choice, grid, TextField } from "./Fields";

export function Conditions({ p, cycle }: { p: Plan; cycle: string }) {
  const l = useLabels();
  const qc = useQueryClient();
  const save = useMutation({
    mutationFn: async (form: HTMLFormElement) => {
      await programsApi.condition(cycle, Object.fromEntries(new FormData(form)));
      form.reset();
    },
    onSuccess: () => qc.invalidateQueries({ queryKey: ["testing"] }),
  });
  const submit = (e: React.FormEvent<HTMLFormElement>) => {
    e.preventDefault();
    save.mutate(e.currentTarget);
  };
  if (!p.conditions.length && !p.defects.length) return null;
  return (
    <section className="grid gap-3 border-t border-rule pt-3">
      <h3 className="m-0 font-semibold">{l("conditions")}</h3>
      {p.conditions.map((x) => (
        <div className="grid gap-2" key={x.id}>
          <strong>
            {x.name} · {x.target} · {date(x.due)}
          </strong>
          <span>
            {x.rationale} · {p.members.find((m) => m.id === x.owner)?.name}
          </span>
          {x.closed ? (
            <span>{l("closed")}</span>
          ) : (
            <form className={grid} onSubmit={submit}>
              <input type="hidden" name="id" value={x.id} />
              <TextField name="evidence" />
              <button className="btn self-end" disabled={save.isPending}>
                {l("close")}
              </button>
            </form>
          )}
        </div>
      ))}
      {!!p.defects.length && (
        <details>
          <summary className="cursor-pointer py-2 text-accent underline">{l("propose")}</summary>
          <form className="grid gap-3" onSubmit={submit}>
            <Choice label="defect" name="defect" items={p.defects} />
            <div className={grid}>
              <Choice label="owner" name="owner" items={p.members} />
              <Choice label="verifier" name="verifier" items={p.members} />
              <TextField name="rationale" />
              <TextField name="workaround" />
              <TextField name="due" type="date" />
              <TextField name="version" />
            </div>
            <button className="btn btn-primary justify-self-start" disabled={save.isPending}>
              {l("propose")}
            </button>
          </form>
        </details>
      )}
      <ErrorNote error={save.error} />
    </section>
  );
}
