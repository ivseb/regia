// Configurazione → Moduli: quali parti del prodotto usa l'organizzazione. Un modulo spento
// sparisce da menu, ⌘K e pagine e le sue funzioni non rispondono più; i dati restano e tornano
// visibili riaccendendolo (sezione 6 punto 5).
import { useState } from "react";
import { Link } from "@tanstack/react-router";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { ApiError } from "../../api";
import { modulesApi, type ModuleKey } from "../../api/modulesApi";
import { PageHeader } from "../../shell";
import { ErrorNote, Loading, SectionTitle } from "../../components/ui";
import { useT } from "../../i18n/react";
import { TasksModule } from "../admin/WhoDoesWhat";

export function ModulesConfig() {
  const t = useT();
  const qc = useQueryClient();
  const list = useQuery({ queryKey: ["tenant-modules"], queryFn: modulesApi.list });
  const [draft, setDraft] = useState<Partial<Record<ModuleKey, boolean>>>({});
  // I moduli appena accesi: sotto si chiede chi ci lavorerà, se per qualche azione non c'è nessuno.
  const [justOn, setJustOn] = useState<ModuleKey[]>([]);
  const save = useMutation({
    mutationFn: () => modulesApi.save(draft),
    onSuccess: (data) => {
      setJustOn((Object.keys(draft) as ModuleKey[]).filter((k) => draft[k]));
      qc.setQueryData(["tenant-modules"], data);
      // Menu, palette e pagine leggono i moduli accesi da /me; «Chi fa cosa» cambia con i moduli.
      qc.invalidateQueries({ queryKey: ["me"] });
      qc.invalidateQueries({ queryKey: ["cve-profile"] });
      qc.invalidateQueries({ queryKey: ["chi-fa-cosa"] });
      setDraft({});
    },
  });

  if (list.error instanceof ApiError && list.error.status === 403) {
    return (
      <>
        <PageHeader path={t("settings.path.modules")} title={t("settings.modules.moduli")} />
        <p className="px-4 text-muted md:px-7">{t("settings.common.needAdminPermission")}</p>
      </>
    );
  }
  const items = list.data?.items ?? [];
  const on = (key: ModuleKey, stored: boolean) => draft[key] ?? stored;
  // Il timesheet segna ore sul lavoro dei team: a delivery spento non c'è, qualunque sia la sua scelta.
  const workOff = items.some((m) => m.key === "work" && !on(m.key, m.enabled));
  const changes = items.filter((m) => on(m.key, m.enabled) !== m.enabled);
  const turningOff = changes.filter((m) => !on(m.key, m.enabled));
  const turningOn = changes.filter((m) => on(m.key, m.enabled));

  return (
    <>
      <PageHeader path={t("settings.path.modules")} title={t("settings.modules.moduli")} />
      <div className="flex max-w-[760px] flex-col gap-5 px-4 pb-8 md:px-7">
        <p className="m-0 text-muted">{t("settings.modules.chooseWhichPartsOf")}</p>
        {list.isPending && <Loading />}
        <ErrorNote error={list.error} />
        <section aria-label={t("settings.modules.orgModules")} className="flex flex-col">
          <SectionTitle>{t("settings.modules.moduli")}</SectionTitle>
          {items.map((m) => {
            const blocked = m.key === "timesheet" && workOff;
            const checked = on(m.key, m.enabled) && !blocked;
            const id = `modulo-${m.key}`;
            return (
              <div key={m.key} className="flex items-start gap-3 border-b border-hair py-3">
                <input
                  id={id}
                  type="checkbox"
                  checked={checked}
                  disabled={blocked}
                  onChange={(e) => setDraft((d) => ({ ...d, [m.key]: e.target.checked }))}
                  className="mt-0.5"
                />
                <div className="flex min-w-0 flex-1 flex-col gap-1">
                  <label htmlFor={id} className="cursor-pointer font-semibold">
                    {m.name}
                  </label>
                  <span className="text-muted">{m.description}</span>
                  {m.key === "devsecops" && m.enabled && !checked && (
                    <strong role="alert" className="text-flag">
                      {t("adoption.warning")}
                    </strong>
                  )}
                  {m.key === "discovery" && m.enabled && (
                    <Link to="/settings/discovery" className="text-accent underline">
                      {t("configHub.discovery.open")}
                    </Link>
                  )}
                  <span className="text-[12px] text-muted">{t("settings.modules.ifOff", { effect: m.effect })}</span>
                </div>
                <span className={`shrink-0 font-mono text-[11.5px] ${checked ? "text-ok" : "text-muted"}`}>
                  {checked ? t("settings.modules.on") : t("settings.modules.off")}
                </span>
              </div>
            );
          })}
        </section>
        {changes.length > 0 && (
          <div role="status" className="flex flex-col gap-1 border border-rule p-3">
            <span className="label">{t("settings.common.whatChanges")}</span>
            {turningOff.length > 0 && (
              <span>{t("settings.modules.turningOff", { names: turningOff.map((m) => m.name).join(", ") })}</span>
            )}
            {turningOn.length > 0 && (
              <span>{t("settings.modules.turningOn", { names: turningOn.map((m) => m.name).join(", ") })}</span>
            )}
          </div>
        )}
        <ErrorNote error={save.error} />
        <div className="flex gap-2">
          <button
            className="btn btn-primary"
            disabled={changes.length === 0 || save.isPending}
            onClick={() => save.mutate()}
          >
            {save.isPending ? t("settings.common.saving") : t("settings.modules.saveChanges")}
          </button>
          {changes.length > 0 && (
            <button className="btn" onClick={() => setDraft({})}>
              {t("settings.common.annulla")}
            </button>
          )}
        </div>
        {justOn.map((k) => (
          <TasksModule key={k} module={k} />
        ))}
        <p className="m-0 text-[12px] text-muted">{t("settings.modules.reviewerAuditorRole")}</p>
      </div>
    </>
  );
}
