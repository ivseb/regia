// Chi entra al primo accesso e in quale campo l'accesso aziendale manda gruppi e reparto.
import { useEffect, useState } from "react";
import { useMutation } from "@tanstack/react-query";
import { idpApi, type IdPSettings } from "../../api/adminApi";
import { Select } from "../../components/select";
import { ErrorNote, SectionTitle } from "../../components/ui";
import { useT } from "../../i18n/react";
import { IdentityTrial } from "./IdentityTrial";

const SEPARATORS = [
  ["", "list"],
  [",", "comma"],
  [";", "semicolon"],
  ["|", "pipe"],
  [" ", "space"],
] as const;

export function IdentitySettings({
  settings,
  canTry,
  onSaved,
}: {
  settings: IdPSettings;
  /** L'accesso aziendale è collegato ed è lui a mandare i gruppi: si può provare. */
  canTry: boolean;
  onSaved: () => void;
}) {
  const t = useT();
  const [on, setOn] = useState(settings.provisioning);
  const [domains, setDomains] = useState(settings.allowed_domains.join("\n"));
  const [claim, setClaim] = useState(settings.groups_claim);
  const [separator, setSeparator] = useState(settings.groups_separator);
  const [department, setDepartment] = useState(settings.department_claim);
  useEffect(() => {
    setDepartment(settings.department_claim);
    setOn(settings.provisioning);
    setDomains(settings.allowed_domains.join("\n"));
    setClaim(settings.groups_claim);
    setSeparator(settings.groups_separator);
  }, [settings]);
  const save = useMutation({
    mutationFn: () =>
      idpApi.setSettings({
        provisioning: on,
        groups_claim: claim.trim(),
        groups_separator: separator,
        department_claim: department.trim(),
        allowed_domains: domains
          .split(/[\s,;]+/)
          .map((d) => d.trim())
          .filter(Boolean),
      }),
    onSuccess: onSaved,
  });
  return (
    <section className="flex flex-col gap-3">
      <SectionTitle>{t("identity.firstLogin")}</SectionTitle>
      <label className="flex items-start gap-2">
        <input type="checkbox" className="mt-0.5" checked={on} onChange={(e) => setOn(e.target.checked)} />
        <span>
          <span className="font-medium">{t("identity.provisioning")}</span>
          <span className="block text-[12.5px] text-muted">{t("identity.provisioningHelp")}</span>
        </span>
      </label>
      <label className="flex flex-col gap-1">
        <span className="label">{t("identity.domains")}</span>
        <textarea
          className="field min-h-[72px] font-mono text-[12.5px]"
          value={domains}
          onChange={(e) => setDomains(e.target.value)}
          placeholder={t("identity.domainsPlaceholder")}
        />
        <span className="text-[12px] text-muted">{t("identity.domainsHelp")}</span>
      </label>
      <label className="flex flex-col gap-1">
        <span className="label">{t("identity.claim")}</span>
        <input
          className="field max-w-xs font-mono text-[12.5px]"
          value={claim}
          onChange={(e) => setClaim(e.target.value)}
        />
        <span className="text-[12px] text-muted">{t("identity.claimHelp")}</span>
      </label>
      <label className="flex flex-col gap-1">
        <span className="label">{t("identity.trial.separator")}</span>
        <Select className="field max-w-xs" value={separator} onChange={(e) => setSeparator(e.target.value)}>
          {SEPARATORS.map(([value, key]) => (
            <option key={key} value={value}>
              {t(`identity.trial.separator.${key}`)}
            </option>
          ))}
        </Select>
        <span className="text-[12px] text-muted">{t("identity.trial.separatorHelp")}</span>
      </label>
      {canTry && (
        <IdentityTrial
          claim={claim.trim()}
          separator={separator}
          onUse={(path, sep) => {
            setClaim(path);
            setSeparator(sep);
            save.reset();
          }}
        />
      )}
      <label className="flex flex-col gap-1">
        <span className="label">{t("identity.department.claim")}</span>
        <input
          className="field max-w-xs font-mono text-[12.5px]"
          value={department}
          onChange={(e) => setDepartment(e.target.value)}
        />
        <span className="text-[12px] text-muted">{t("identity.department.claimHelp")}</span>
      </label>
      <ErrorNote error={save.error} />
      {save.isSuccess && (
        <p className="m-0 text-ok" role="status">
          {t("identity.saved")}
        </p>
      )}
      <div>
        <button className="btn btn-primary" disabled={save.isPending} onClick={() => save.mutate()}>
          {t("settings.common.salva")}
        </button>
      </div>
    </section>
  );
}
