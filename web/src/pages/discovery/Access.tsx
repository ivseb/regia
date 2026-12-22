import { Select } from "../../components/select";
import { useState } from "react";
import { Invite } from "./Invite";
import { Picker } from "./Picker";
import { day, useD, type Desk, type Change, type Access, type Index } from "./model";

const choices: Access[] = ["read", "edit", "publish"];
export function People({ d }: { d: Desk }) {
  const t = useD(),
    [reason, setReason] = useState("");
  const frozen = d.busy || d.view.space.archived;
  const change = (ch: Change) => d.save({ ...ch, reason: reason.trim() }, () => setReason(""));
  return (
    <section className="ds-stack">
      <h2>{t("people")}</h2>
      <p>{t("peopleHint")}</p>
      {d.manage && (
        <label>
          {t("reason")}
          <input className="field" maxLength={500} value={reason} onChange={(e) => setReason(e.target.value)} />
          <small>{t("reasonHint")}</small>
        </label>
      )}
      {d.view.people.map((p) => (
        <div key={p.kind + p.id} className="ds-line">
          <strong>{p.name}</strong>
          {d.manage && p.access !== "owner" ? (
            <div className="ds-flex">
              {p.until && (
                <small>
                  {t("until")} {day(p.until)}
                </small>
              )}
              <Select
                aria-label={t("access") + " · " + p.name}
                className="field"
                disabled={frozen || !reason.trim()}
                value={p.access}
                onChange={(ev) =>
                  change({
                    action: "invite",
                    [p.kind === "unit" ? "holder_unit" : p.kind]: p.holder_id,
                    access: ev.target.value,
                  })
                }
              >
                {choices.map((a) => (
                  <option key={a} value={a}>
                    {t(a)}
                  </option>
                ))}
              </Select>
              <button
                className="ds-link"
                disabled={frozen || !reason.trim()}
                onClick={() => change({ action: "revoke", id: p.id })}
              >
                {t("revoke")}
              </button>
            </div>
          ) : (
            <span>{t(p.access)}</span>
          )}
        </div>
      ))}
      {d.manage && d.edit && <Invite d={d} reason={reason.trim()} change={change} />}
      <small>
        {t("id")} · {d.view.space.id}
      </small>
      {d.manage && (
        <button
          className="btn ds-fit"
          disabled={d.busy}
          onClick={() => d.save({ action: d.view.space.archived ? "restore" : "archive" })}
        >
          {t(d.view.space.archived ? "restore" : "archive")}
        </button>
      )}
    </section>
  );
}
export function Settings({ data, save, busy }: { data: Index; save: (ch: Change) => void; busy: boolean }) {
  const t = useD(),
    [repos, setRepos] = useState((data.repositories ?? []).join("\n"));
  const [id, setId] = useState(""),
    [reason, setReason] = useState("");
  const list = data.creators ?? [];
  return (
    <div className="ds-stack">
      <details className="ds-card">
        <summary>{t("manage")}</summary>
        <div className="ds-stack ds-gap">
          <h3>{t("allow")}</h3>
          <p>{t("configHint")}</p>
          {list.map((p) => (
            <div className="ds-line" key={p.id}>
              {p.name}
              <button className="ds-link" disabled={busy} onClick={() => save({ action: "remove", member: p.id })}>
                {t("revoke")}
              </button>
            </div>
          ))}
          <Picker busy={busy} select={(member) => save({ action: "grant", member })} exclude={list.map((p) => p.id)} />
          <p>{t("catalogGuide")}</p>
          <details open={!!data.repositories?.length}>
            <summary>{t("exceptions")}</summary>{" "}
            <label>
              {t("repos")}
              <textarea className="field" value={repos} onChange={(e) => setRepos(e.target.value)} />
            </label>
            <small>{t("repoHelp")}</small>
            <button
              className="btn ds-fit"
              disabled={busy}
              onClick={() =>
                save({
                  action: "settings",
                  repositories: repos
                    .split("\n")
                    .map((x) => x.trim())
                    .filter(Boolean),
                })
              }
            >
              {t("save")}
            </button>
          </details>
        </div>
      </details>
      <details className="ds-card">
        <summary>{t("emergency")}</summary>
        <div className="ds-stack ds-gap">
          <label>
            {t("id")}
            <input className="field" value={id} onChange={(e) => setId(e.target.value.trim())} />
          </label>
          <label>
            {t("why")}
            <input className="field" maxLength={500} value={reason} onChange={(e) => setReason(e.target.value)} />
          </label>
          <button
            className="btn ds-fit"
            disabled={busy || reason.trim().length < 10 || !/^[a-f0-9-]{36}$/i.test(id)}
            onClick={() => save({ id, action: "override", text: reason })}
          >
            {t("override")}
          </button>
        </div>
      </details>
    </div>
  );
}
