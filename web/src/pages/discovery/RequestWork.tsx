import { useState } from "react";
import { useQuery } from "@tanstack/react-query";
import { call, type Application } from "../../api";
import { fmtDate } from "../../i18n/format";
import { ErrorNote } from "../../components/ui";
import { useDebounced } from "../../lib/useDebounced";
import { useD, type Desk, type Task } from "./model";

/** Le attività di una bozza, con le date su una linea del tempo comune. */
export function Plan({ tasks }: { tasks: Task[] }) {
  const t = useD();
  if (!tasks.length) return null;
  const dated = tasks.filter((v) => v.start && v.end && v.end >= v.start);
  const start = Math.min(...dated.map((v) => Date.parse(v.start!))),
    end = Math.max(...dated.map((v) => Date.parse(v.end!))) + 86400000;
  return (
    <div className="ds-stack">
      <h3>{t("work")}</h3>
      {tasks.map((v, i) => (
        <div className="ds-task" key={i}>
          <strong>{v.title}</strong>
          <small>
            {[v.app, v.start && fmtDate(v.start), v.end && fmtDate(v.end), v.days ? t("days") + " · " + v.days : ""]
              .filter(Boolean)
              .join(" · ")}
          </small>
          {dated.includes(v) && (
            <div className="ds-track" aria-hidden="true">
              <div
                style={{
                  marginLeft: (100 * (Date.parse(v.start!) - start)) / (end - start) + "%",
                  width: (100 * (Date.parse(v.end!) + 86400000 - Date.parse(v.start!))) / (end - start) + "%",
                }}
              />
            </div>
          )}
        </div>
      ))}
    </div>
  );
}

function AppPicker({ d, value, change }: { d: Desk; value: string; change: (key: string) => void }) {
  const t = useD();
  const [input, type] = useState(""),
    q = useDebounced(input.trim(), 220);
  const result = useQuery({
    queryKey: ["discovery", d.tenant, d.member, "app", q],
    enabled: q.length >= 2,
    gcTime: 0,
    retry: false,
    queryFn: ({ signal }) =>
      call<{ items: Application[] }>(
        "GET",
        "/architecture/applications?limit=8&q=" + encodeURIComponent(q),
        undefined,
        undefined,
        signal,
      ),
  });
  return (
    <div className="ds-stack">
      {value ? (
        <div className="ds-line">
          <strong>{value}</strong>
          <button className="ds-link" type="button" onClick={() => change("")}>
            {t("remove")}
          </button>
        </div>
      ) : (
        <>
          <label>
            {t("appLookup")}
            <input className="field" value={input} onChange={(e) => type(e.target.value)} />
          </label>
          {q === input.trim() &&
            result.data?.items?.map((v) => (
              <button
                key={v.id}
                type="button"
                className="ds-trigger"
                onClick={() => {
                  type("");
                  change(v.key);
                }}
              >
                {v.name} · {v.code || v.key}
              </button>
            ))}
          {result.data?.items?.length === 0 && <small>{t("noMatch")}</small>}
          <ErrorNote error={result.error} />
        </>
      )}
    </div>
  );
}

export function WorkEditor({ tasks, set, d }: { d: Desk; tasks: Task[]; set: (a: Task[]) => void }) {
  const t = useD();
  return (
    <div className="ds-stack">
      <h3>{t("work")}</h3>
      {tasks.map((v, i) => {
        const change = (x: Partial<Task>) => set(tasks.map((k, j) => (i === j ? { ...k, ...x } : k)));
        return (
          <section key={i} className="ds-stack ds-inset">
            <div className="ds-pair">
              <label>
                {t("wp")} {i + 1}
                <input
                  required
                  maxLength={150}
                  className="field"
                  value={v.title}
                  onChange={(e) => change({ title: e.target.value })}
                />
              </label>
              {d.view.architecture && <AppPicker value={v.app ?? ""} d={d} change={(app) => change({ app })} />}
              {(["start", "end"] as const).map((k) => (
                <label key={k}>
                  {t(k === "end" ? "finish" : k)}
                  <input
                    type="date"
                    className="field"
                    required={!!v.start || !!v.end}
                    min={k === "end" ? v.start : undefined}
                    value={v[k] ?? ""}
                    onChange={(e) => change({ [k]: e.target.value })}
                  />
                </label>
              ))}
              <label>
                {t("days")}
                <input
                  className="field"
                  type="number"
                  step="0.5"
                  min="0"
                  max="5000"
                  value={v.days ?? ""}
                  onChange={(e) => change({ days: e.target.value ? Number(e.target.value) : undefined })}
                />
              </label>
              <button type="button" className="ds-link" onClick={() => set(tasks.filter((_, k) => k !== i))}>
                {t("remove")}
              </button>
            </div>
          </section>
        );
      })}
      {tasks.length < 25 && (
        <button type="button" className="btn ds-fit" onClick={() => set([...tasks, { title: "" }])}>
          + {t("addTask")}
        </button>
      )}
    </div>
  );
}
