import { refreshScope } from "./ScopePicker";
import { useState } from "react";
import { useQuery, useQueryClient, useMutation } from "@tanstack/react-query";
import { programsApi, type Program } from "../../api/programsApi";
import { ErrorNote, Loading } from "../../components/ui";
import { Choice, TextField, grid, panel, useLabels } from "./Fields";
import { DefectThread } from "./DefectThread";

export function Defects({ programs, program }: { programs: Program[]; program: string }) {
  const l = useLabels();
  const q = useQuery({ ...refreshScope, queryKey: ["programs", "defects"], queryFn: programsApi.defects });
  const [open, setOpen] = useState("");
  const [closed, setClosed] = useState(false);
  const targets = programs.filter((a) => a.apps.length && (!program || program === "all" || a.id === program));
  const list = q.data?.filter(
    (d) => (!program || program === "all" || program === d.program) && (closed || d.stage !== "verified"),
  );
  if (q.error) return <ErrorNote error={q.error} />;
  if (!targets.length && !q.data?.length) return null;
  return (
    <section className={panel}>
      <div className="flex flex-wrap items-center justify-between gap-2">
        <h2 className="m-0 text-lg font-bold">{l("defects")}</h2>
        {!!targets.length && (
          <button className="btn btn-primary min-h-11" onClick={() => setOpen(open === "new" ? "" : "new")}>
            {l(open === "new" ? "cancel" : "report")}
          </button>
        )}
      </div>
      {open === "new" && !!targets.length && (
        <Report
          key={program}
          programs={targets}
          onSent={(id) => {
            setClosed(false);
            setOpen(id);
          }}
        />
      )}
      {q.isPending && <Loading />}
      {!!q.data?.length && (
        <label>
          <input type="checkbox" checked={closed} onChange={(e) => setClosed(e.target.checked)} /> {l("includeClosed")}
        </label>
      )}
      {list?.length === 0 && open !== "new" && <p className="m-0 text-muted">{l("noDefects")}</p>}
      {list?.map((d) => (
        <div key={d.id} className="grid gap-3 border-t border-hair pt-3">
          <button
            className="flex min-h-11 flex-wrap items-center justify-between gap-2 text-left"
            aria-expanded={open === d.id}
            onClick={() => setOpen(open === d.id ? "" : d.id)}
          >
            <span className="grid gap-1">
              <small className="text-muted">
                {d.ref} · {d.application}
              </small>
              <strong className="text-accent underline">{d.headline}</strong>
            </span>
            <span className="text-sm font-semibold">{l("stage." + d.stage)}</span>
          </button>
          {open === d.id && <DefectThread d={d} key={d.revision} />}
        </div>
      ))}
    </section>
  );
}

function Report({ programs, onSent }: { programs: Program[]; onSent: (id: string) => void }) {
  const l = useLabels();
  const qc = useQueryClient();
  const [request] = useState(() => crypto.randomUUID());
  const [program, select] = useState(programs.length === 1 ? programs[0].id : "");
  const current = programs.find((x) => x.id === program);
  const opts = (keys: string[]) => keys.map((id) => ({ id, name: l(id) }));
  const send = useMutation({
    mutationFn: (data: FormData) => programsApi.report({ ...Object.fromEntries(data), request, program }),
    onSuccess: async (r) => {
      await qc.invalidateQueries({ queryKey: ["programs", "defects"] });
      onSent(r.id);
    },
  });
  return (
    <form
      className={panel}
      onSubmit={(e) => {
        e.preventDefault();
        send.mutate(new FormData(e.currentTarget));
      }}
    >
      <p className="m-0 text-sm text-muted">{l("audience")}</p>
      <div className={grid}>
        {programs.length > 1 && <Choice label="program" items={programs} value={program} set={select} />}
        <Choice label="application" name="application" key={program} items={current?.apps ?? []} />
        <Choice label="origin" name="origin" items={opts(["production", "exploratory", "delivery"])} />
      </div>
      <TextField name="headline" />
      <div className={grid}>
        <TextField name="observed" long />
        <TextField name="expected" long />
        <TextField name="impact" />
        <TextField name="urgency" />
        <Choice label="severity" name="severity" items={opts(["critical", "high", "medium", "low"])} />
      </div>
      <ErrorNote error={send.error} />
      <button className="btn btn-primary min-h-11 justify-self-start" disabled={send.isPending}>
        {l("sendReport")}
      </button>
    </form>
  );
}
