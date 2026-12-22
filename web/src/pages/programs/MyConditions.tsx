import { useQuery, useMutation, useQueryClient } from "@tanstack/react-query";
import { programsApi, type Overview } from "../../api/programsApi";
import { ErrorNote, date } from "../../components/ui";
import { useLabels, TextField, grid, panel } from "./Fields";

export function MyConditions({ items }: { items: Overview["conditions"] }) {
  const l = useLabels();
  const qc = useQueryClient();
  const close = useMutation({
    mutationFn: ({ cycle, id, evidence }: { cycle: string; id: string; evidence: string }) =>
      programsApi.condition(cycle, { id, evidence }),
    onSuccess: () => qc.invalidateQueries({ queryKey: ["programs"] }),
  });
  if (!items.length) return null;
  return (
    <section className={panel}>
      <h2 className="m-0 text-lg font-bold">{l("conditions")}</h2>
      {items.map((x) => (
        <div key={x.id} className="grid gap-2">
          <strong>
            {x.app} · {x.name} · {x.target} · {date(x.due)}
          </strong>
          <span>
            {l("workaround")} · {x.workaround}
          </span>
          {x.canClose && (
            <form
              className={grid}
              onSubmit={(e) => {
                e.preventDefault();
                close.mutate({
                  cycle: x.cycle,
                  id: x.id,
                  evidence: String(new FormData(e.currentTarget).get("evidence")),
                });
              }}
            >
              <TextField name="evidence" />
              <button className="btn self-end" disabled={close.isPending}>
                {l("close")}
              </button>
            </form>
          )}
        </div>
      ))}
      <ErrorNote error={close.error} />
    </section>
  );
}

export function ApplicationConditions({ application }: { application: string }) {
  const { data } = useQuery({ queryKey: ["programs"], queryFn: programsApi.overview });
  return <MyConditions items={data?.conditions.filter((x) => x.application === application) ?? []} />;
}
