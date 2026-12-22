// «Accesso d'emergenza»: chi ha un ruolo marcato si eleva da sé su un'unità o su un oggetto, con un motivo, per
// poche ore. Regole in internal/modules/emergency.
import { useState } from "react";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import { PageHeader } from "../../shell";
import { ErrorNote, Loading, SectionTitle, useSingleSubmission } from "../../components/ui";
import { Select } from "../../components/select";
import { useT } from "../../i18n/react";
import { fmtDateTime } from "../../i18n/format";
import { api } from "../../api";
import { emergencyApi, type EmergencyMe } from "../../api/emergencyApi";

export function EmergencyPage() {
  const t = useT();
  const mine = useQuery({ queryKey: ["emergency", "mine"], queryFn: emergencyApi.mine });
  return (
    <>
      <PageHeader
        path={t("access.emergency.path")}
        title={t("access.emergency.title")}
        aiuto={t("access.emergency.intro")}
      />
      <div className="flex max-w-[760px] flex-col gap-5 px-4 py-4 md:px-7">
        {mine.isPending && <Loading />}
        <ErrorNote error={mine.error} />
        {mine.data && !mine.data.enabled && <p className="m-0">{t("access.emergency.off")}</p>}
        {mine.data?.enabled && mine.data.roles.length === 0 && <p className="m-0">{t("access.emergency.noRole")}</p>}
        {mine.data?.enabled && mine.data.roles.length > 0 && <RequestForm me={mine.data} />}
        {mine.data && mine.data.active.length > 0 && <ActiveList me={mine.data} />}
      </div>
    </>
  );
}

function RequestForm({ me }: { me: EmergencyMe }) {
  const t = useT();
  const qc = useQueryClient();
  const units = useQuery({ queryKey: ["org-units"], queryFn: api.orgUnits });
  const [roleId, setRoleId] = useState(me.roles[0]?.id ?? "");
  const [target, setTarget] = useState<"unit" | "element">("unit");
  const [unitId, setUnitId] = useState("");
  const [element, setElement] = useState("");
  const [reason, setReason] = useState("");
  const [hours, setHours] = useState(me.hours);
  const role = me.roles.find((r) => r.id === roleId);
  const canUnit = role?.scopes.includes("unit") ?? false;
  const canElement = role?.scopes.includes("object") ?? false;
  const kind = target === "unit" && !canUnit && canElement ? "element" : target;
  const send = useSingleSubmission({
    mutationFn: () =>
      emergencyApi.request({
        role_id: roleId,
        hours,
        reason: reason.trim(),
        ...(kind === "unit" ? { unit_id: unitId } : { element: element.trim() }),
      }),
    onSuccess: () => {
      setReason("");
      setElement("");
      setUnitId("");
      void qc.invalidateQueries({ queryKey: ["emergency"] });
    },
  });
  const ready = roleId && reason.trim() && (kind === "unit" ? unitId : element.trim());
  return (
    <form
      className="flex flex-col gap-3"
      onSubmit={(e) => {
        e.preventDefault();
        send.mutate();
      }}
    >
      <SectionTitle>{t("access.emergency.request")}</SectionTitle>
      {me.roles.length > 1 && (
        <label className="flex flex-col gap-1">
          <span className="label">{t("access.emergency.role")}</span>
          <Select className="field" value={roleId} onChange={(e) => setRoleId(e.target.value)}>
            {me.roles.map((r) => (
              <option key={r.id} value={r.id}>
                {r.name}
              </option>
            ))}
          </Select>
        </label>
      )}
      {canUnit && canElement && (
        <fieldset className="m-0 flex gap-4 border-0 p-0">
          <legend className="label mb-1">{t("access.emergency.whereLabel")}</legend>
          {(["unit", "element"] as const).map((k) => (
            <label key={k} className="flex items-center gap-2">
              <input type="radio" name="target" checked={kind === k} onChange={() => setTarget(k)} />
              {t(`access.emergency.where.${k}`)}
            </label>
          ))}
        </fieldset>
      )}
      {kind === "unit" ? (
        <label className="flex flex-col gap-1">
          <span className="label">{t("access.emergency.unit")}</span>
          <Select className="field" value={unitId} onChange={(e) => setUnitId(e.target.value)} required>
            <option value="">{t("access.emergency.chooseUnit")}</option>
            {(units.data?.items ?? []).map((u) => (
              <option key={u.id} value={u.id}>
                {u.name}
              </option>
            ))}
          </Select>
        </label>
      ) : (
        <label className="flex flex-col gap-1">
          <span className="label">{t("access.emergency.element")}</span>
          <input
            className="field"
            value={element}
            onChange={(e) => setElement(e.target.value)}
            required
            placeholder={t("access.emergency.elementPlaceholder")}
          />
        </label>
      )}
      <label className="flex flex-col gap-1">
        <span className="label">{t("access.emergency.reason")}</span>
        <textarea
          className="field min-h-[72px]"
          value={reason}
          maxLength={1000}
          required
          onChange={(e) => setReason(e.target.value)}
        />
      </label>
      <label className="flex flex-col gap-1">
        <span className="label">{t("access.emergency.hours")}</span>
        <Select className="field w-32" value={String(hours)} onChange={(e) => setHours(Number(e.target.value))}>
          {Array.from({ length: me.hours }, (_, i) => i + 1).map((h) => (
            <option key={h} value={h}>
              {t("access.emergency.hoursOption", { count: h })}
            </option>
          ))}
        </Select>
      </label>
      <p className="m-0 text-[12.5px] text-muted">{t("access.emergency.notice")}</p>
      <ErrorNote error={send.error} />
      <div>
        <button className="btn btn-primary" disabled={send.isPending || !ready}>
          {t("access.emergency.send")}
        </button>
      </div>
    </form>
  );
}

function ActiveList({ me }: { me: EmergencyMe }) {
  const t = useT();
  return (
    <section className="flex flex-col gap-2">
      <SectionTitle>{t("access.emergency.active")}</SectionTitle>
      <ul className="m-0 flex list-none flex-col p-0">
        {me.active.map((a) => (
          <li key={a.id} className="flex flex-col gap-0.5 border-b border-hair py-2">
            <span className="font-medium">{a.target}</span>
            <span className="text-[12.5px] text-muted">
              {t("access.emergency.until", { date: fmtDateTime(a.ends_at), role: a.role_name })}
            </span>
          </li>
        ))}
      </ul>
    </section>
  );
}
