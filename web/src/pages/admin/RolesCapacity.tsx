// Le capacità di un ruolo sugli oggetti (Configurazione, Ruoli sugli oggetti): le cinque caselle «Può…» e «Chi lo nomina».
// Il codice guarda queste caselle, non il nome del ruolo (engine.RoleCaps).
import { useId, useState } from "react";
import { useMutation, useQueryClient } from "@tanstack/react-query";
import { adminApi, type RoleCapabilities, type StakeholderRole } from "../../api/adminApi";
import { ErrorNote } from "../../components/ui";
import { useT } from "../../i18n/react";

const CAPS = [
  "plans",
  "plans_part",
  "single",
  "creates_project",
  "manages_documents",
  "edits_demand",
  "verifies_estimate",
] as const;

/** Il «?»: apre e chiude una frase semplice sotto il titolo. */
function Help({ label, children }: { label: string; children: string }) {
  const id = useId();
  const [open, setOpen] = useState(false);
  return (
    <>
      <button
        type="button"
        className="ml-1.5 h-5 w-5 rounded-full border border-hair text-[11.5px] text-muted"
        aria-label={label}
        aria-expanded={open}
        aria-controls={id}
        onClick={() => setOpen(!open)}
      >
        ?
      </button>
      {open && (
        <p id={id} className="m-0 mt-1 max-w-[620px] text-[12.5px] text-muted">
          {children}
        </p>
      )}
    </>
  );
}

export function RoleCapacity({
  role,
  roles,
  bodyKinds,
}: {
  role: StakeholderRole;
  roles: StakeholderRole[];
  bodyKinds: string[];
}) {
  const t = useT();
  const qc = useQueryClient();
  const [caps, setCaps] = useState<RoleCapabilities>(role.capabilities);
  const [done, setDone] = useState(false);
  const save = useMutation({
    mutationFn: () => adminApi.setStakeholderRoleCapabilities(role.id, caps),
    onSuccess: () => {
      setDone(true);
      qc.invalidateQueries({ queryKey: ["admin-stakeholder"] });
    },
  });
  const by = caps.appointed_by ?? [];
  const toggleBy = (v: string) => {
    setDone(false);
    setCaps({ ...caps, appointed_by: by.includes(v) ? by.filter((x) => x !== v) : [...by, v] });
  };
  const others = roles.filter((r) => r.key !== role.key);
  // Gli organi già scelti restano visibili anche se non ce ne sono più di quel tipo.
  const kinds = [...new Set([...bodyKinds, ...by.filter((x) => x.startsWith("body:")).map((x) => x.slice(5))])];
  return (
    <form
      className="flex flex-col gap-4 border-l border-hair py-1 pl-4"
      aria-label={t("roles.titolo")}
      onSubmit={(e) => {
        e.preventDefault();
        save.mutate();
      }}
    >
      <fieldset className="m-0 flex flex-col gap-2 border-0 p-0">
        <legend className="label p-0">
          {t("roles.titolo")}
          <Help label={t("roles.aiuto.open")}>{t("roles.aiuto.testo")}</Help>
        </legend>
        {CAPS.map((c) => (
          <label key={c} className="flex items-start gap-2">
            <input
              type="checkbox"
              className="mt-1"
              checked={!!caps[c]}
              onChange={(e) => {
                setDone(false);
                setCaps({ ...caps, [c]: e.target.checked });
              }}
            />
            <span>
              {t(`roles.cap.${c}`)}
              <span className="block text-[12px] text-muted">{t(`roles.cap.${c}.aiuto`)}</span>
            </span>
          </label>
        ))}
      </fieldset>
      <fieldset className="m-0 flex flex-col gap-2 border-0 p-0">
        <legend className="label p-0">
          {t("roles.nomina.titolo")}
          <Help label={t("roles.aiuto.open")}>{t("roles.nomina.aiuto")}</Help>
        </legend>
        <label className="flex items-center gap-2">
          <input type="checkbox" checked={by.includes("team_lead")} onChange={() => toggleBy("team_lead")} />
          {t("roles.nomina.team")}
        </label>
        {kinds.length > 0 && (
          <div className="flex flex-col gap-1.5">
            <span className="text-[12px] text-muted">{t("roles.nomina.organi")}</span>
            {kinds.map((k) => (
              <label key={k} className="flex items-center gap-2">
                <input type="checkbox" checked={by.includes(`body:${k}`)} onChange={() => toggleBy(`body:${k}`)} />
                {t("roles.nomina.organo", { kind: k })}
              </label>
            ))}
          </div>
        )}
        {others.length > 0 && (
          <div className="flex flex-col gap-1.5">
            <span className="text-[12px] text-muted">{t("roles.nomina.ruoli")}</span>
            <div className="flex flex-wrap gap-x-4 gap-y-1.5">
              {others.map((r) => (
                <label key={r.key} className="flex items-center gap-2">
                  <input type="checkbox" checked={by.includes(r.key)} onChange={() => toggleBy(r.key)} />
                  {r.name}
                </label>
              ))}
            </div>
          </div>
        )}
        <label className="flex max-w-[360px] flex-col gap-1.5">
          <span className="text-[12px] text-muted">
            {t("roles.nomina.fase")} · {t("roles.nomina.fase.aiuto")}
          </span>
          <input
            className="field"
            maxLength={80}
            placeholder={t("roles.nomina.fase.segnaposto")}
            value={caps.appoint_by ?? ""}
            onChange={(e) => {
              setDone(false);
              setCaps({ ...caps, appoint_by: e.target.value });
            }}
          />
        </label>
      </fieldset>
      <div className="flex items-center gap-3">
        <button className="btn btn-primary py-1.5" disabled={save.isPending}>
          {t("roles.salva")}
        </button>
        {done && !save.isPending && (
          <span role="status" className="text-[12.5px] text-muted">
            {t("roles.salvato")}
          </span>
        )}
      </div>
      <ErrorNote error={save.error} />
    </form>
  );
}
