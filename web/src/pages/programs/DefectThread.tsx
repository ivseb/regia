import { api } from "../../api";
import { workApi } from "../../api/workApi";
import { useMe } from "../../shell";
import { useStateName } from "../../lib/stateLabels";
import { Transitions } from "../elements/Transitions";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Link } from "@tanstack/react-router";
import { useState } from "react";
import { programsApi, type Defect } from "../../api/programsApi";
import { ErrorNote, date } from "../../components/ui";
import { useLabels, TextField, Choice, grid, Field } from "./Fields";

export function DefectThread({ d }: { d: Defect }) {
  const l = useLabels();
  const qc = useQueryClient();
  const [action, choose] = useState("comment");
  const save = useMutation({
    mutationFn: async (form: HTMLFormElement) => {
      const data = new FormData(form);
      if (action === "attach") await programsApi.attach(d.id, data);
      else await programsApi.update(d.id, { ...Object.fromEntries(data), revision: d.revision, action });
      form.reset();
      choose("comment");
    },
    onSuccess: () => qc.invalidateQueries({ queryKey: ["programs", "defects"] }),
  });
  return (
    <div className="grid gap-3">
      <div className="flex flex-wrap items-center justify-between gap-2 text-sm">
        <strong>
          {d.team} · {l(d.severity)}
        </strong>
        {d.technical && (
          <Link className="text-accent underline" to="/e/$key" params={{ key: d.ref }}>
            {l("backlog")}
          </Link>
        )}
      </div>
      {d.technical && <TechnicalWork d={d} />}
      <div className={grid}>
        {(["observed", "expected", "impact", "urgency", "version", "environment"] as const).map(
          (x) =>
            d[x] && (
              <div className="grid gap-1" key={x}>
                <small className="text-muted">{l(x)}</small>
                <span className="whitespace-pre-wrap break-words">{d[x]}</span>
              </div>
            ),
        )}
      </div>
      {d.updates.map((u) => (
        <div className="grid gap-1 border-l-2 border-rule pl-3" key={u.id}>
          <small>
            {u.name} · {date(u.at)} · {l("action." + u.action)}
          </small>
          {u.message && <span className="whitespace-pre-wrap break-words">{u.message}</span>}
          {u.file && (
            <a className="text-accent underline" href={"/api/v1/work/defects/evidence/" + u.id}>
              {u.file}
            </a>
          )}
        </div>
      ))}
      <form
        className="grid gap-3"
        onSubmit={(e) => {
          e.preventDefault();
          save.mutate(e.currentTarget);
        }}
      >
        <Choice
          label="next"
          value={action}
          set={choose}
          items={[...d.actions, "attach"].map((id) => ({ id, name: l("action." + id) }))}
        />
        <small>{l(action === "internal" ? "internalHint" : "audience")}</small>
        {action === "available" && (
          <div className={grid}>
            <TextField name="version" />
            <TextField name="environment" />
          </div>
        )}
        {action === "attach" ? (
          <Field label={l("proof")}>
            <input type="file" name="file" required />
          </Field>
        ) : (
          <TextField key={action} long name="message" optional={action === "verified"} />
        )}
        <ErrorNote error={save.error} />
        <button disabled={save.isPending} className="btn btn-primary min-h-11 justify-self-start">
          {l("action." + action)}
        </button>
      </form>
    </div>
  );
}

function TechnicalWork({ d }: { d: Defect }) {
  const l = useLabels();
  const me = useMe().data?.active_tenant?.member_id;
  const stateName = useStateName();
  const qc = useQueryClient();
  const queryKey = ["element", d.ref];
  const { data, error } = useQuery({ queryKey, queryFn: () => api.element(d.ref), retry: false });
  const refresh = () => qc.invalidateQueries({ queryKey });
  const assign = useMutation({ mutationFn: (id: string) => workApi.assign(d.ref, id), onSuccess: refresh });
  if (!data || error) return null;
  const el = data.element;
  return (
    <section className="grid gap-2 rounded-lg border border-rule p-3">
      <strong>
        {l("technicalWork")} · {stateName(el.state, data.phases?.find((x) => x.name === el.state)?.labels)}
      </strong>
      {!el.assignee_id && me && (
        <button className="btn justify-self-start" disabled={assign.isPending} onClick={() => assign.mutate(me)}>
          {l("takeBug")}
        </button>
      )}
      <ErrorNote error={assign.error} />
      {d.stage !== "verified" && <small>{l("waitVerification")}</small>}
      <Transitions detail={data} onDone={refresh} />
    </section>
  );
}
