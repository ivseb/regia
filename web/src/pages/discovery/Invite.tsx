import { useState } from "react";
import { EntitySelect, Select } from "../../components/select";
import { useD, type Access, type Change, type Desk } from "./model";

type Kind = "member" | "group" | "holder_unit";
const kinds = [
  ["member", "holderMember"],
  ["group", "holderGroup"],
  ["holder_unit", "holderUnit"],
] as const;
const choices = ["read", "edit", "publish"] as const satisfies Access[];

/** Un invito alla Discovery: chi, che cosa potrà fare e perché. Il motivo resta nel registro, come per ogni incarico. */
export function Invite({ d, change }: { d: Desk; change: (ch: Change, after: () => void) => void }) {
  const t = useD();
  const [kind, setKind] = useState<Kind>("member");
  const [holder, setHolder] = useState("");
  const [access, setAccess] = useState<Access>("edit");
  const [until, setUntil] = useState("");
  const [reason, setReason] = useState("");
  const label = kinds.find(([k]) => k === kind)![1];
  return (
    <form
      className="ds-card ds-stack"
      onSubmit={(ev) => {
        ev.preventDefault();
        change({ action: "invite", [kind]: holder, access, until: until || undefined, reason: reason.trim() }, () => {
          setHolder("");
          setReason("");
        });
      }}
    >
      <h3>{t("invite")}</h3>
      <div className="ds-pair">
        <label>
          {t("holderKind")}
          <Select
            className="field"
            value={kind}
            onChange={(ev) => {
              setKind(ev.target.value as Kind);
              setHolder("");
            }}
          >
            {kinds.map(([k, name]) => (
              <option key={k} value={k}>
                {t(name)}
              </option>
            ))}
          </Select>
        </label>
        <label>
          {t("holder")}
          <EntitySelect
            key={kind}
            kind={kind === "holder_unit" ? "unit" : kind}
            value={holder}
            onChange={setHolder}
            aria-label={t(label)}
          />
        </label>
        <label>
          {t("can")}
          <Select className="field" value={access} onChange={(ev) => setAccess(ev.target.value as Access)}>
            {choices.map((a) => (
              <option key={a} value={a}>
                {t(`can.${a}`)}
              </option>
            ))}
          </Select>
        </label>
        <label>
          {t("untilOptional")}
          <input className="field" type="date" value={until} onChange={(ev) => setUntil(ev.target.value)} />
        </label>
      </div>
      <label>
        {t("inviteWhy")}
        <input
          className="field"
          maxLength={500}
          placeholder={t("inviteWhyPlaceholder")}
          value={reason}
          onChange={(ev) => setReason(ev.target.value)}
        />
      </label>
      <button className="btn btn-primary ds-fit" disabled={d.busy || !holder || !reason.trim()}>
        {t("invite")}
      </button>
    </form>
  );
}
