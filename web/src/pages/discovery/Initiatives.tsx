import { EntitySelect, Select } from "../../components/select";
import { useState } from "react";
import { useQuery } from "@tanstack/react-query";
import { ErrorNote, Loading } from "../../components/ui";
import { useD, send, disclosure, type Entry, type Desk, type Connection, type Proposal } from "./model";
import { RecordCard, RecordBody, type Draft } from "./Records";

type Plan = {
  content: Proposal;
  existing: { key: string; title: string; app: string }[];
  check: string;
  revision: number;
  project: string;
};
function Consolidate({ d, l, close }: { d: Desk; l: Connection; close: () => void }) {
  const t = useD();
  const [mapping, map] = useState<Record<string, string>>({});
  const [confirm, accept] = useState(false);
  const preview = useQuery({
    queryKey: ["discovery", d.tenant, d.member, d.view.space.id, "preview", l.id, l.version, l.project],
    queryFn: () => send<Plan>(d, { action: "preview", id: l.id, version: l.version }),
    retry: false,
    gcTime: 0,
    refetchOnWindowFocus: false,
  });
  const p = preview.data;
  if (!p)
    return (
      <div className="ds-stack">
        {preview.isPending && <Loading />}
        <ErrorNote error={preview.error} />
        <button className="btn ds-fit" onClick={close}>
          {t("close")}
        </button>
      </div>
    );
  const tasks = p.content.tasks ?? [];
  return (
    <div className="ds-inset ds-stack">
      <h3>
        {l.project} · {t("revision")} {l.version}
      </h3>
      <p>{t("reconcile")}</p>
      <RecordBody c={p.content} />
      {tasks.map((v) => {
        const existing = p.existing.filter((w) => !v.app || w.app === v.app);
        const match = existing.some(
          (w) => w.title.trim().toLowerCase() === v.title.trim().toLowerCase() || (!!v.app && w.app === v.app),
        );
        return (
          <label key={v.title}>
            {v.title}
            <Select
              className="field"
              value={mapping[v.title] ?? ""}
              onChange={(ev) => {
                accept(false);
                map({ ...mapping, [v.title]: ev.target.value });
              }}
            >
              <option value="">—</option>
              {!match && <option value="create">{t("createTask")}</option>}
              {existing.map((w) => (
                <option key={w.key} value={w.key}>
                  {w.key} · {w.title}
                </option>
              ))}
              <option value="skip">{t("skip")}</option>
            </Select>
          </label>
        );
      })}
      <label className="ds-check">
        <input type="checkbox" checked={confirm} onChange={(e) => accept(e.target.checked)} />
        {t("verified")}
      </label>
      <div className="ds-flex">
        <button
          className="btn btn-primary"
          disabled={d.busy || !confirm || tasks.some((w) => !Object.hasOwn(mapping, w.title) || !mapping[w.title])}
          onClick={() =>
            d.save(
              {
                action: "transfer",
                id: l.id,
                version: l.version,
                project: l.project,
                mapping,
                text: p.check,
                consent: confirm,
              },
              close,
            )
          }
        >
          {t("transfer")}
        </button>
        <button className="btn" onClick={close}>
          {t("cancel")}
        </button>
      </div>
    </div>
  );
}
function Outcome({ d, l }: { d: Desk; l: Connection }) {
  const t = useD(),
    [open, show] = useState(false),
    [project, set] = useState("");
  const approved = l.decision === "approved" || l.decision === "approved_with_conditions";
  const conditions = l.decisions?.[0]?.open;
  const allowed = !conditions && (approved || (!l.decision && (!!l.project || l.can_project)));
  const decision = l.decision === "approved" ? "approvedGate" : l.decision;
  const code = l.demand;
  const revised = l.decisions && l.decisions.length > 0 && l.decisions[0].version < l.version;
  return (
    <section className="ds-status ds-stack">
      <div className="ds-line">
        <a href={"/requests/" + encodeURIComponent(code)}>
          {code} · v{l.version}
        </a>
        <span className={"ds-pill " + (approved ? "ds-ok" : decision === "deferred" ? "ds-hold" : "")}>
          {revised ? t("fresh") : decision ? t(decision) : l.state}
        </span>
      </div>
      {decision && (
        <small>
          {t("status")} · {l.state}
        </small>
      )}
      {conditions && <strong className="ds-warn">{t("conditions")}</strong>}
      {l.changed && <span className="ds-warn">{t("changed")}</span>}
      {!!l.decisions?.length && (
        <details>
          <summary>{t("history")}</summary>
          {l.decisions.map((r, i) => (
            <div key={i}>
              v{r.version} · {t(r.decision === "approved" ? "approvedGate" : r.decision)}
              {!r.matches && " · " + t("review")}
            </div>
          ))}
        </details>
      )}
      {l.project && (
        <a href={"/projects/" + encodeURIComponent(l.project) + "/plan"}>
          {l.project} · {t("operational")}
        </a>
      )}
      {l.transferred ? (
        <strong className="text-ok">{t("transferred")}</strong>
      ) : (
        d.publish &&
        d.edit &&
        d.view.projects &&
        allowed &&
        !l.changed &&
        (!l.decisions?.length || (l.decisions[0].matches && l.decisions[0].version === l.version)) &&
        (!open ? (
          <button className="btn btn-primary ds-fit" onClick={() => show(true)}>
            {t(l.project ? "transfer" : "project")}
          </button>
        ) : l.project ? (
          <Consolidate d={d} l={l} close={() => show(false)} />
        ) : (
          <div className="ds-stack">
            {l.confidential ? (
              <p>{t("privateProject")}</p>
            ) : (
              <label>
                {t("destination")}
                <input className="field" value={project} onChange={(e) => set(e.target.value)} />
              </label>
            )}
            <div className="ds-flex">
              <button
                className="btn btn-primary"
                disabled={d.busy}
                onClick={() =>
                  d.save(
                    {
                      action: "project",
                      id: l.id,
                      version: l.version,
                      consent: true,
                      project: l.confidential ? "" : project,
                    },
                    () => show(false),
                  )
                }
              >
                {t("project")}
              </button>
              <button className="btn" onClick={() => show(false)}>
                {t("cancel")}
              </button>
            </div>
          </div>
        ))
      )}
    </section>
  );
}
export function Initiatives({ d, edit }: { d: Desk; edit: (draft: Draft) => void }) {
  const t = useD(),
    [chosen, set] = useState<string[]>([]),
    [review, show] = useState(false),
    [confirm, accept] = useState(false),
    [unit, setUnit] = useState(""),
    [sponsor, setSponsor] = useState(""),
    [protect, restrict] = useState(true);
  const list = d.view.records.filter((v) => v.kind === "candidate");
  const link = (v: Entry) => d.view.links.find((q) => q.id === v.id);
  const canPublish = (v: Entry) => {
    const l = link(v);
    return d.view.demand && d.edit && d.publish && v.content.confirmed && (!l || (!l.locked && v.version > l.version));
  };
  const selected = list.filter((v) => chosen.includes(v.id) && canPublish(v));
  if (review && selected.length)
    return (
      <section className="ds-card ds-stack">
        <h2>
          {t("send")} · {selected.length}
        </h2>
        <p>{t("publicHint")}</p>
        {selected.map((v) => (
          <div key={v.id} className="ds-inset ds-read">
            {link(v)?.demand} · v{v.version}
            <br />
            {disclosure(v.content)}
          </div>
        ))}
        {selected.some((v) => !link(v)) && (
          <>
            <small>{t("ownership")}</small>
            <div className="ds-pair">
              <label>
                {t("requestUnit")}
                <EntitySelect
                  kind="unit"
                  noneLabel={t("later")}
                  value={unit}
                  onChange={(v) => {
                    setUnit(v);
                    accept(false);
                  }}
                />
              </label>
              <label>
                {t("sponsor")}
                <EntitySelect
                  kind="member"
                  noneLabel={t("later")}
                  value={sponsor}
                  onChange={(v) => {
                    setSponsor(v);
                    accept(false);
                  }}
                />
              </label>
            </div>
            <label className="ds-check">
              <input
                type="checkbox"
                checked={protect}
                onChange={(e) => {
                  accept(false);
                  restrict(e.target.checked);
                }}
              />
              {t("protect")}
            </label>
          </>
        )}
        <small>{t("protectHint")}</small>
        <label className="ds-check">
          <input type="checkbox" checked={confirm} onChange={(e) => accept(e.target.checked)} />
          {t("publishOk")}
        </label>
        <div className="ds-flex">
          <button
            className="btn btn-primary"
            disabled={d.busy || !confirm}
            onClick={() =>
              d.save(
                {
                  action: "publish",
                  unit,
                  sponsor,
                  selected: selected.map((v) => v.id),
                  private: protect,
                  consent: confirm,
                },
                () => {
                  set([]);
                  setSponsor("");
                  setUnit("");
                  show(false);
                  accept(false);
                },
              )
            }
          >
            {t("publishNow")}
          </button>
          <button
            className="btn"
            onClick={() => {
              show(false);
              accept(false);
            }}
          >
            {t("cancel")}
          </button>
        </div>
      </section>
    );
  return (
    <div className="ds-stack">
      <div className="ds-line">
        <h2>{t("candidates")}</h2>
        {d.edit && (
          <button className="btn" onClick={() => edit({ kind: "candidate" })}>
            + {t("newCandidate")}
          </button>
        )}
      </div>
      <p>{t("candidateHint")}</p>
      {list.length > 0 && (
        <div className="ds-origin">
          <span>◇ {d.view.space.title}</span>
        </div>
      )}
      <div className="ds-branches">
        {list.map((v) => {
          const l = link(v);
          return (
            <section className="ds-branch ds-stack" key={v.id}>
              <h2>{v.content.title}</h2>
              {l && <Outcome d={d} l={l} />}
              <RecordCard d={d} item={v} edit={edit} />
              {canPublish(v) && (
                <label className="ds-check">
                  <input
                    type="checkbox"
                    disabled={chosen.length >= 20 && !chosen.includes(v.id)}
                    checked={chosen.includes(v.id)}
                    onChange={(e) => set(e.target.checked ? [...chosen, v.id] : chosen.filter((k) => k !== v.id))}
                  />
                  {t("select")} · v{v.version}
                </label>
              )}
            </section>
          );
        })}
      </div>
      {selected.length > 0 && (
        <button className="btn btn-primary ds-fit" onClick={() => show(true)}>
          {t("send")} ({selected.length}) →
        </button>
      )}
    </div>
  );
}
