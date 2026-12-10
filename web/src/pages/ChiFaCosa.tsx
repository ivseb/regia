// Configurazione → Persone → Chi fa cosa (internal/api/chi_fa_cosa.go): per ogni modulo acceso le
// azioni del lavoro di tutti i giorni, chi le fa oggi e con quale ruolo. Un'azione che nessuno, a parte
// l'amministratore, può fare è evidenziata, con il ruolo da assegnare lì accanto. Il blocco di un modulo
// (ModuloCompiti) compare anche quando si accende il modulo (ModulesConfig.tsx).
import { useState } from "react";
import { Link } from "@tanstack/react-router";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { adminApi } from "../adminApi";
import { COVERAGE_MODULES, dutyHint, dutyName, namesText, useCoverage, type DutyCoverage, type ProjectManager } from "../chiFaCosa";
import { useT } from "../i18n/react";
import { lookup } from "../i18n/core";
import { ErrorNote, SectionTitle } from "../ui";
import { MutError } from "./adminUi";
import { Select } from "../select";

function moduleName(key: string): string {
  return lookup(`chifacosa.module.${key || "common"}`) ?? key;
}

export function ChiFaCosaTab() {
  const t = useT();
  const q = useCoverage();
  if (q.error) return <div className="px-4 py-4 md:px-7"><ErrorNote error={q.error} /></div>;
  if (!q.data) return null;
  const enabled = q.data.items.filter((d) => d.enabled);
  const off = new Set(q.data.items.filter((d) => !d.enabled).map((d) => d.module));
  return (
    <div className="flex max-w-4xl flex-col gap-6 px-4 py-4 md:px-7" data-testid="chi-fa-cosa">
      <p className="m-0 text-muted">{t("chifacosa.intro")}</p>
      <p className="m-0" role="status" data-testid="chi-fa-cosa-stato">
        {q.data.blocking_gaps > 0 ? (
          <span className="font-semibold text-flag">{t("chifacosa.gaps", { count: q.data.blocking_gaps })}</span>
        ) : (
          t("chifacosa.noGaps")
        )}
      </p>
      {COVERAGE_MODULES.filter((m) => enabled.some((d) => d.module === m)).map((m) => (
        <section key={m || "common"} className="flex flex-col gap-2" aria-label={moduleName(m)}>
          <SectionTitle>{moduleName(m)}</SectionTitle>
          <DutyList items={enabled.filter((d) => d.module === m)} />
          {m === "projects" && q.data?.project_managers && <ProjectLeadRow people={q.data.project_managers} />}
        </section>
      ))}
      {off.size > 0 && (
        <p className="m-0 text-[12.5px] text-muted">
          {t("chifacosa.offModules", { names: [...off].map(moduleName).join(", ") })}{" "}
          <Link to="/configurazione/moduli">{t("chifacosa.modulesLink")}</Link>
        </p>
      )}
    </div>
  );
}

/** Le azioni di un solo modulo: per la pagina dei moduli, appena acceso. Niente se sono tutte coperte. */
export function ModuloCompiti({ module }: { module: string }) {
  const t = useT();
  const q = useCoverage();
  const items = (q.data?.items ?? []).filter((d) => d.module === module && d.enabled);
  if (items.length === 0 || items.every((d) => d.holders.length > 0)) return null;
  return (
    <section className="flex flex-col gap-2 border border-rule p-3" aria-label={t("chifacosa.moduleTitle", { name: moduleName(module) })} data-testid={`modulo-compiti-${module}`}>
      <span className="font-semibold">{t("chifacosa.moduleTitle", { name: moduleName(module) })}</span>
      <span className="text-[12.5px] text-muted">{t("chifacosa.moduleHint")}</span>
      <DutyList items={items} />
    </section>
  );
}

/** «Guidare un progetto»: il project manager si sceglie sul progetto, non è un ruolo dell'organizzazione. */
function ProjectLeadRow({ people }: { people: ProjectManager[] }) {
  const t = useT();
  return (
    <div className="flex flex-col gap-1 border-t border-hair py-2.5" data-testid="compito-guidare-progetto">
      <span className="flex flex-wrap items-baseline justify-between gap-x-3">
        <span className="font-semibold">{t("chifacosa.pm.name")}</span>
        <span className="text-[12.5px] text-muted">{people.length > 0 ? t("chifacosa.pm.some", { count: people.length }) : t("chifacosa.pm.none")}</span>
      </span>
      {people.length > 0 && (
        <span className="text-[13px]">{namesText(people.slice(0, 6).map((p) => t("chifacosa.pm.person", { name: p.name, count: p.projects })), Math.max(0, people.length - 6))}</span>
      )}
      <span className="text-[12.5px] text-muted">
        {t("chifacosa.pm.how")} <Link to="/progetti">{t("chifacosa.pm.link")}</Link>
      </span>
    </div>
  );
}

function DutyList({ items }: { items: DutyCoverage[] }) {
  return (
    <ul className="m-0 flex list-none flex-col divide-y divide-hair p-0">
      {items.map((d) => (
        <DutyRow key={d.key} d={d} />
      ))}
    </ul>
  );
}

function DutyRow({ d }: { d: DutyCoverage }) {
  const t = useT();
  const gap = d.holders.length === 0;
  const [open, setOpen] = useState(false);
  return (
    <li className="flex flex-col gap-1 py-2.5" data-testid={`compito-${d.key}`} data-gap={gap ? "true" : "false"}>
      <span className="flex flex-wrap items-baseline justify-between gap-x-3">
        <span className="font-semibold">{dutyName(d.key)}</span>
        {gap ? (
          <span className={d.level === "blocking" ? "font-semibold text-flag" : "text-muted"}>
            {d.level === "blocking" ? t("chifacosa.nobodyBlocking") : t("chifacosa.nobodyAdvised")}
          </span>
        ) : (
          <span className="text-[12.5px] text-muted">{t("chifacosa.people", { count: d.holders.length })}</span>
        )}
      </span>
      {!gap && <span className="text-[13px]">{namesText(d.holders.slice(0, 6).map((h) => h.name), Math.max(0, d.holders.length - 6))}</span>}
      {gap && dutyHint(d.key) && <span className="text-[12.5px] text-muted">{dutyHint(d.key)}</span>}
      <span className="text-[12.5px] text-muted">
        {d.roles.length > 0 ? t("chifacosa.roles", { roles: d.roles.map((r) => `«${r.name}»`).join(", ") }) : t("chifacosa.noRoles")}{" "}
        {d.roles.length > 0 && !open && (
          <button type="button" className="touch-44 text-accent underline" onClick={() => setOpen(true)} data-testid={`assegna-${d.key}`}>
            {gap ? t("chifacosa.assign") : t("chifacosa.assignMore")}
          </button>
        )}
        {d.roles.length === 0 && (
          <Link to="/configurazione/persone" search={{ tab: "ruoli" }}>{t("chifacosa.createRole")}</Link>
        )}
      </span>
      {open && <AssignForm d={d} onClose={() => setOpen(false)} />}
    </li>
  );
}

/** Assegna uno dei ruoli dell'azione a una persona o a un gruppo (POST /admin/roles/{id}/assignments). */
function AssignForm({ d, onClose }: { d: DutyCoverage; onClose: () => void }) {
  const t = useT();
  const qc = useQueryClient();
  const [role, setRole] = useState(d.roles[0]?.id ?? "");
  const [who, setWho] = useState("");
  const members = useQuery({ queryKey: ["admin-members", ""], queryFn: () => adminApi.members("") });
  const groups = useQuery({ queryKey: ["admin-groups"], queryFn: adminApi.groups });
  const save = useMutation({
    mutationFn: () => {
      const [kind, id] = who.split(":");
      return adminApi.assign(role, kind === "g" ? { group_id: id } : { member_id: id });
    },
    onSuccess: () => {
      for (const k of ["chi-fa-cosa", "chi-puo", "admin-roles", "admin-members", "admin-member", "admin-groups", "avvio", "todo"]) qc.invalidateQueries({ queryKey: [k] });
      onClose();
    },
  });
  const people = (members.data?.items ?? []).filter((m) => m.status === "active" && m.member_type !== "supplier");
  return (
    <form
      className="flex flex-col gap-2 border-l-2 border-rule pl-3"
      onSubmit={(e) => {
        e.preventDefault();
        if (role && who) save.mutate();
      }}
    >
      {d.roles.length > 1 && (
        <label className="flex flex-col gap-1">
          <span className="label">{t("chifacosa.form.role")}</span>
          <Select className="field" value={role} onChange={(e) => setRole(e.target.value)}>
            {d.roles.map((r) => (
              <option key={r.id} value={r.id}>{r.name}</option>
            ))}
          </Select>
        </label>
      )}
      <label className="flex flex-col gap-1">
        <span className="label">{d.roles.length === 1 ? t("chifacosa.form.whoRole", { role: d.roles[0].name }) : t("chifacosa.form.who")}</span>
        <Select className="field" value={who} onChange={(e) => setWho(e.target.value)} required data-testid={`assegna-chi-${d.key}`}>
          <option value="">{t("chifacosa.form.choose")}</option>
          <optgroup label={t("chifacosa.form.people")}>
            {people.map((m) => (
              <option key={m.id} value={`m:${m.id}`}>{m.display_name}</option>
            ))}
          </optgroup>
          {(groups.data?.items ?? []).length > 0 && (
            <optgroup label={t("chifacosa.form.groups")}>
              {(groups.data?.items ?? []).map((g) => (
                <option key={g.id} value={`g:${g.id}`}>{g.name}</option>
              ))}
            </optgroup>
          )}
        </Select>
      </label>
      <MutError errors={[save.error, members.error, groups.error]} />
      <span className="flex gap-2">
        <button type="submit" className="btn btn-primary touch-44" disabled={!role || !who || save.isPending}>
          {t("chifacosa.form.save")}
        </button>
        <button type="button" className="btn touch-44" onClick={onClose}>
          {t("chifacosa.form.cancel")}
        </button>
      </span>
    </form>
  );
}
