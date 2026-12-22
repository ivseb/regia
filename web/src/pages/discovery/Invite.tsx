import { useState } from "react";
import { EntitySelect, Select } from "../../components/select";
import { Picker } from "./Picker";
import { useD, type Access, type Change, type Desk } from "./model";

type Kind = "member" | "group" | "holder_unit";
const kinds: Kind[] = ["member", "group", "holder_unit"];
const choices: Access[] = ["read", "edit", "publish"];

// Nuovo incarico sulla Discovery: titolare (persona, gruppo o unità), livello e fine facoltativa.
// Il motivo è quello scritto sopra la lista, e senza non si salva.
export function Invite({ d, reason, change }: { d: Desk; reason: string; change: (ch: Change) => void }) {
  const t = useD(),
    [kind, setKind] = useState<Kind>("member"),
    [access, setAccess] = useState<Access>("read"),
    [until, setUntil] = useState(""),
    [holder, setHolder] = useState("");
  const give = (id: string) => {
    change({ action: "invite", [kind]: id, access, until: until || undefined });
    setHolder("");
  };
  const blocked = d.busy || !reason;
  return (
    <div className="ds-card ds-stack">
      <h3>{t("invite")}</h3>
      <label>
        {t("access")}
        <Select className="field" value={access} onChange={(e) => setAccess(e.target.value as Access)}>
          {choices.map((a) => (
            <option key={a} value={a}>
              {t(a)}
            </option>
          ))}
        </Select>
      </label>
      <label>
        {t("until")}
        <input className="field" type="date" value={until} onChange={(e) => setUntil(e.target.value)} />
      </label>
      <fieldset className="ds-stack">
        <legend>{t("holderKind")}</legend>
        <div className="ds-flex">
          {kinds.map((k) => (
            <label key={k}>
              <input
                type="radio"
                name="discovery-holder-kind"
                checked={kind === k}
                onChange={() => {
                  setKind(k);
                  setHolder("");
                }}
              />{" "}
              {t(k === "member" ? "holderMember" : k === "group" ? "holderGroup" : "holderUnit")}
            </label>
          ))}
        </div>
        {kind === "member" ? (
          <Picker busy={blocked} exclude={d.view.people.map((p) => p.holder_id)} select={give} />
        ) : (
          <div className="ds-flex">
            <EntitySelect
              key={kind}
              kind={kind === "group" ? "group" : "unit"}
              value={holder}
              onChange={setHolder}
              aria-label={t(kind === "group" ? "holderGroup" : "holderUnit")}
            />
            <button className="btn" disabled={blocked || !holder} onClick={() => give(holder)}>
              {t("invite")}
            </button>
          </div>
        )}
      </fieldset>
    </div>
  );
}
