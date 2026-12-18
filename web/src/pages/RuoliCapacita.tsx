// Le capacità di un ruolo sugli oggetti (Configurazione, Ruoli sugli oggetti): le cinque caselle «Può…» e «Chi lo nomina».
// Il codice guarda queste caselle, non il nome del ruolo (engine.RoleCaps).
import { useId, useState } from "react";
import { useMutation, useQueryClient } from "@tanstack/react-query";
import { adminApi, type RoleCapabilities, type StakeholderRole } from "../adminApi";
import { ErrorNote } from "../ui";
import { useT } from "../i18n/react";

const CAPS = ["plans", "plans_part", "single", "creates_project", "manages_documents", "edits_demand"] as const;

/** Il «?»: apre e chiude una frase semplice sotto il titolo. */
function Aiuto({ label, children }: { label: string; children: string }) {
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

export function RuoloCapacita({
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
      aria-label={t("ruoli.titolo")}
      onSubmit={(e) => {
        e.preventDefault();
        save.mutate();
      }}
    >
      <fieldset className="m-0 flex flex-col gap-2 border-0 p-0">
        <legend className="label p-0">
          {t("ruoli.titolo")}
          <Aiuto label={t("ruoli.aiuto.apri")}>{t("ruoli.aiuto.testo")}</Aiuto>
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
              {t(`ruoli.cap.${c}`)}
              <span className="block text-[12px] text-muted">{t(`ruoli.cap.${c}.aiuto`)}</span>
            </span>
          </label>
        ))}
      </fieldset>
      <fieldset className="m-0 flex flex-col gap-2 border-0 p-0">
        <legend className="label p-0">
          {t("ruoli.nomina.titolo")}
          <Aiuto label={t("ruoli.aiuto.apri")}>{t("ruoli.nomina.aiuto")}</Aiuto>
        </legend>
        <label className="flex items-center gap-2">
          <input type="checkbox" checked={by.includes("team_lead")} onChange={() => toggleBy("team_lead")} />
          {t("ruoli.nomina.team")}
        </label>
        {kinds.length > 0 && (
          <div className="flex flex-col gap-1.5">
            <span className="text-[12px] text-muted">{t("ruoli.nomina.organi")}</span>
            {kinds.map((k) => (
              <label key={k} className="flex items-center gap-2">
                <input type="checkbox" checked={by.includes(`body:${k}`)} onChange={() => toggleBy(`body:${k}`)} />
                {t("ruoli.nomina.organo", { kind: k })}
              </label>
            ))}
          </div>
        )}
        {others.length > 0 && (
          <div className="flex flex-col gap-1.5">
            <span className="text-[12px] text-muted">{t("ruoli.nomina.ruoli")}</span>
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
            {t("ruoli.nomina.fase")} · {t("ruoli.nomina.fase.aiuto")}
          </span>
          <input
            className="field"
            maxLength={80}
            placeholder={t("ruoli.nomina.fase.segnaposto")}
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
          {t("ruoli.salva")}
        </button>
        {done && !save.isPending && (
          <span role="status" className="text-[12.5px] text-muted">
            {t("ruoli.salvato")}
          </span>
        )}
      </div>
      <ErrorNote error={save.error} />
    </form>
  );
}
