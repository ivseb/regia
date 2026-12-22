import { refreshScope } from "./ScopePicker";
import { useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { programsApi, type Mandate } from "../../api/programsApi";
import { ErrorNote, Loading } from "../../components/ui";
import { Choice, TextField, grid, panel, useLabels } from "./Fields";

export function Preparation({ program }: { program: string }) {
  const l = useLabels();
  const { data, error, isPending } = useQuery({
    ...refreshScope,
    queryKey: ["programs", "preparation"],
    queryFn: programsApi.preparation,
  });
  const [scope, setScope] = useState("");
  if (isPending) return <Loading />;
  if (error) return <ErrorNote error={error} />;
  const list = (data ?? []).filter((m) => !program || program === "all" || m.program.id === program);
  const choices = list.map((m) => ({
    id: [m.program.id, m.application.id, m.project.id].join("/"),
    name: [m.program.name, m.application.name, m.project.name].join(" · "),
  }));
  const index = Math.max(
    0,
    choices.findIndex((x) => x.id === scope),
  );
  if (!list.length && data?.length) return null;
  return (
    <section className={panel}>
      <h2 className="m-0 text-lg font-bold">{l("prepare")}</h2>
      {list.length ? (
        <>
          <Choice label="deliveryScope" items={choices} value={choices[index].id} set={setScope} />
          <PrepareForm key={choices[index].id} item={list[index]} />
        </>
      ) : (
        <p>{l("planningEmpty")}</p>
      )}
    </section>
  );
}

function PrepareForm({ item: m }: { item: Mandate }) {
  const l = useLabels();
  const qc = useQueryClient();
  const [reuse, setReuse] = useState("");
  const [steps, setSteps] = useState([0]);
  const [open, setOpen] = useState(!m.cycles.length);
  const save = useMutation({
    mutationFn: async (form: HTMLFormElement) => {
      const d = new FormData(form);
      const instructions = steps.map((i) => ({ action: d.get("action" + i), expected: d.get("expected" + i) }));
      await programsApi.prepare({
        program: m.program.id,
        application: m.application.id,
        project: m.project.id,
        title: d.get("testTitle"),
        environment: d.get("environment"),
        version: d.get("version"),
        tester: d.get("tester"),
        reuse,
        steps: reuse ? [] : instructions,
      });
    },
    onSuccess: async () => {
      setOpen(false);
      setReuse("");
      setSteps([0]);
      await qc.invalidateQueries({ queryKey: ["programs"] });
    },
  });
  const submit = useMutation({
    mutationFn: programsApi.submit,
    onSuccess: () => qc.invalidateQueries({ queryKey: ["programs"] }),
  });
  return (
    <>
      <p className="m-0 text-sm">
        {l("signer")} · {m.signer.name}
      </p>
      {m.cycles.map((c) => (
        <div key={c.id} className="flex flex-wrap items-center justify-between gap-2 border-t border-rule pt-3">
          <strong>
            {c.name} · {c.version}
          </strong>
          {c.ready ? (
            <button className="btn btn-primary" disabled={submit.isPending} onClick={() => submit.mutate(c.id)}>
              {l("submitTest")}
            </button>
          ) : (
            <span>{c.status === "none" ? l("waitingTest") : l("status." + c.status)}</span>
          )}
        </div>
      ))}
      <ErrorNote error={submit.error} />
      {!open ? (
        <button className="btn justify-self-start" onClick={() => setOpen(true)}>
          {l("fresh")}
        </button>
      ) : (
        <form
          className="grid gap-3"
          onSubmit={(e) => {
            e.preventDefault();
            save.mutate(e.currentTarget);
          }}
        >
          {!!m.cycles.length && (
            <Choice
              label="reuse"
              optional
              empty="fresh"
              value={reuse}
              set={setReuse}
              items={m.cycles.map((c) => ({ id: c.id, name: c.name + " · " + c.version }))}
            />
          )}
          <TextField name="testTitle" />
          <div className={grid}>
            <TextField name="version" />
            <TextField name="environment" />
            <Choice label="tester" name="tester" items={m.testers} />
          </div>
          {!reuse &&
            steps.map((i, n) => (
              <div className={grid} key={i}>
                <label>
                  {n + 1} · {l("instruction")}
                  <textarea className="input w-full" name={"action" + i} required />
                </label>
                <label>
                  {n + 1} · {l("result")}
                  <textarea className="input w-full" name={"expected" + i} required />
                </label>
                {steps.length > 1 && (
                  <button type="button" className="btn self-end" onClick={() => setSteps(steps.filter((x) => x !== i))}>
                    {l("remove")}
                  </button>
                )}
              </div>
            ))}
          {!reuse && steps.length < 200 && (
            <button
              type="button"
              className="btn justify-self-start"
              onClick={() => setSteps([...steps, Math.max(...steps) + 1])}
            >
              {l("addStep")}
            </button>
          )}
          <ErrorNote error={save.error} />
          <div className="flex flex-wrap gap-2">
            <button className="btn btn-primary" disabled={save.isPending}>
              {l("assignTest")}
            </button>
            <button type="button" className="btn" onClick={() => setOpen(false)}>
              {l("cancel")}
            </button>
          </div>
        </form>
      )}
    </>
  );
}
