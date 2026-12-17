import { Select } from "../../select";
import { useEffect, useState } from "react";
import { useQuery } from "@tanstack/react-query";
import { call, type Member } from "../../api";
import { ErrorNote } from "../../ui";
import { useD, type Desk, type Change, type Access, type Index } from "./model";

function Picker({ select, busy, exclude }: { select: (person: string) => void; busy: boolean; exclude: string[] }) {
  const t = useD();
  const [value, set] = useState(""),
    [query, search] = useState("");
  useEffect(() => {
    const timer = setTimeout(() => search(value.trim()), 230);
    return () => clearTimeout(timer);
  }, [value]);
  const result = useQuery({
    queryKey: ["discovery-people", query],
    enabled: query.length >= 2,
    gcTime: 0,
    retry: false,
    queryFn: () => call<{ items: Member[] }>("GET", "/members?limit=30&q=" + encodeURIComponent(query)),
  });
  const options = result.data?.items
    ?.filter((p) => p.member_type === "standard" && !p.service && !exclude.includes(p.id))
    .slice(0, 10);
  return (
    <div className="ds-stack">
      <label>
        {t("member")}
        <input className="field" value={value} onChange={(e) => set(e.target.value)} />
      </label>
      {query === value.trim() &&
        options?.map((p) => (
          <button
            type="button"
            className="btn ds-fit"
            key={p.id}
            disabled={busy}
            onClick={() => {
              select(p.id);
              set("");
            }}
          >
            + {p.display_name}
          </button>
        ))}
      {options?.length === 0 && <small>{t("noMatch")}</small>}
      <ErrorNote error={result.error} />
    </div>
  );
}
const choices: Access[] = ["read", "edit", "publish"];
export function People({ d }: { d: Desk }) {
  const t = useD(),
    [access, set] = useState<Access>("read");
  return (
    <section className="ds-stack">
      <h2>{t("people")}</h2>
      <p>{t("peopleHint")}</p>
      {d.view.people.map((p) => (
        <div key={p.id} className="ds-line">
          <strong>{p.name}</strong>
          {d.manage && p.access !== "owner" ? (
            <div className="ds-flex">
              <Select
                aria-label={t("access") + " · " + p.name}
                className="field"
                disabled={d.busy || d.view.space.archived}
                value={p.access}
                onChange={(ev) => d.save({ action: "invite", member: p.id, access: ev.target.value })}
              >
                {choices.map((a) => (
                  <option key={a} value={a}>
                    {t(a)}
                  </option>
                ))}
              </Select>
              <button className="ds-link" disabled={d.busy} onClick={() => d.save({ action: "revoke", member: p.id })}>
                {t("revoke")}
              </button>
            </div>
          ) : (
            <span>{t(p.access)}</span>
          )}
        </div>
      ))}
      {d.manage && d.edit && (
        <div className="ds-card ds-stack">
          <h3>{t("invite")}</h3>
          <label>
            {t("access")}
            <Select className="field" value={access} onChange={(e) => set(e.target.value as Access)}>
              {choices.map((a) => (
                <option key={a} value={a}>
                  {t(a)}
                </option>
              ))}
            </Select>
          </label>
          <Picker
            busy={d.busy}
            exclude={d.view.people.map((p) => p.id)}
            select={(member) => d.save({ action: "invite", member, access })}
          />
        </div>
      )}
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
    [model, setModel] = useState(!!data.configured),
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
          <label className="ds-check">
            <input type="checkbox" checked={model} onChange={(e) => setModel(e.target.checked)} />
            {t("configAI")}
          </label>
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
                consent: model,
                repositories: repos
                  .split("\n")
                  .map((x) => x.trim())
                  .filter(Boolean),
              })
            }
          >
            {t("save")}
          </button>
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
