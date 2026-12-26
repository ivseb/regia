import { Select } from "../../components/select";
import { useState } from "react";
import { Invite } from "./Invite";
import { day, useD, type Desk, type Change, type Access } from "./model";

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
      {d.manage && d.view.people.some((p) => p.access !== "owner") && (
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
      {d.manage && d.edit && <Invite d={d} change={d.save} />}
      <small>
        {t("id")} {d.view.space.id}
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
