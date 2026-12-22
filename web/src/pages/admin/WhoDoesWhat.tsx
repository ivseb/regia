// Configurazione → Persone → Chi fa cosa (internal/api/who_does_what.go): per ogni modulo acceso le
// azioni del lavoro di tutti i giorni, chi le fa oggi e con quale ruolo. Un'azione che nessuno, a parte
// l'amministratore, può fare è evidenziata, con il ruolo da assegnare lì accanto. Il blocco di un modulo
// (ModuloCompiti) compare anche quando si accende il modulo (ModulesConfig.tsx).
import { useState } from "react";
import { Link } from "@tanstack/react-router";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { adminApi } from "../../api/adminApi";
import {
  COVERAGE_MODULES,
  dutyHint,
  dutyName,
  namesText,
  useCoverage,
  type DutyCoverage,
  type ProjectManager,
} from "../../lib/whoDoesWhat";
import { useT } from "../../i18n/react";
import { lookup } from "../../i18n/core";
import { ErrorNote, SectionTitle } from "../../components/ui";
import { MutError } from "../../components/adminUi";
import { Select } from "../../components/select";

function moduleName(key: string): string {
  return lookup(`whoDoesWhat.module.${key || "common"}`) ?? key;
}

export function WhoDoesWhatTab() {
  const t = useT();
  const q = useCoverage();
  const [query, setQuery] = useState("");
  const [person, setPerson] = useState("");
  const [gaps, setGaps] = useState(false);
  if (q.error)
    return (
      <div className="px-4 py-4 md:px-7">
        <ErrorNote error={q.error} />
      </div>
    );
  if (!q.data) return null;
  const enabled = q.data.items.filter((d) => d.enabled);
  const needle = query.trim().toLowerCase();
  const who = person.trim().toLowerCase();
  const matches = (s: string) => s.toLowerCase().includes(needle);
  const byPerson = (h: { name: string }) => h.name.toLowerCase().includes(who);
  const results = enabled.filter(
    (d) =>
      (!gaps || (d.level === "blocking" && d.holders.length === 0)) &&
      (!who || d.holders.some(byPerson)) &&
      (!needle || [moduleName(d.module), dutyName(d.key), ...d.roles.map((r) => r.name)].some(matches)),
  );
  // La persona cercata va mostrata anche se non rientra tra i primi sei nomi.
  // Il conteggio della copertura rimane quello dell'intero compito.
  function matchingFirst<T extends { name: string }>(people: T[]) {
    return who ? [...people.filter(byPerson), ...people.filter((p) => !byPerson(p))] : people;
  }
  const pm = q.data.project_managers;
  const lead =
    !gaps && pm && (!who || pm.some(byPerson)) && (matches(moduleName("projects")) || matches(t("whoDoesWhat.pm.name")))
      ? matchingFirst(pm)
      : null;
  const off = new Set(q.data.items.filter((d) => !d.enabled).map((d) => d.module));
  return (
    <div className="flex max-w-4xl flex-col gap-6 px-4 py-4 md:px-7" data-testid="chi-fa-cosa">
      <p className="m-0 text-muted">{t("whoDoesWhat.intro")}</p>
      <p className="m-0" role="status" data-testid="chi-fa-cosa-stato">
        {q.data.blocking_gaps > 0 ? (
          <span className="font-semibold text-flag">{t("whoDoesWhat.gaps", { count: q.data.blocking_gaps })}</span>
        ) : (
          t("whoDoesWhat.noGaps")
        )}
      </p>
      <div className="flex flex-wrap items-end gap-x-4 gap-y-2">
        <label className="flex min-w-0 flex-1 basis-56 flex-col gap-1">
          <span className="label">{t("whoDoesWhat.findTask")}</span>
          <input type="search" className="field" value={query} onChange={(e) => setQuery(e.target.value)} />
        </label>
        <label className="flex min-w-0 flex-1 basis-56 flex-col gap-1">
          <span className="label">{t("whoDoesWhat.findPerson")}</span>
          <input
            type="search"
            className="field"
            disabled={gaps}
            value={person}
            onChange={(e) => setPerson(e.target.value)}
          />
        </label>
        <label className="flex min-h-11 items-center gap-2 text-[13px]">
          <input
            type="checkbox"
            checked={gaps}
            onChange={(e) => {
              setGaps(e.target.checked);
              setPerson("");
            }}
          />
          {t("whoDoesWhat.onlyGaps")}
        </label>
      </div>
      {(needle || who || gaps) && (
        <div className="flex flex-wrap items-center gap-x-4 text-[13px]">
          <span role="status">{t("whoDoesWhat.results", { n: results.length + (lead ? 1 : 0) })}</span>
          <button
            type="button"
            className="touch-44 text-accent underline"
            onClick={() => {
              setQuery("");
              setPerson("");
              setGaps(false);
            }}
          >
            {t("whoDoesWhat.clear")}
          </button>
        </div>
      )}
      {COVERAGE_MODULES.filter((m) => results.some((d) => d.module === m) || (m === "projects" && lead)).map((m) => (
        <section key={m || "common"} className="flex flex-col gap-2" aria-label={moduleName(m)}>
          <SectionTitle>{moduleName(m)}</SectionTitle>
          <DutyList
            items={results.filter((d) => d.module === m).map((d) => ({ ...d, holders: matchingFirst(d.holders) }))}
          />
          {m === "projects" && lead && <ProjectLeadRow people={lead} />}
        </section>
      ))}
      {off.size > 0 && (
        <p className="m-0 text-[12.5px] text-muted">
          {t("whoDoesWhat.offModules", { names: [...off].map(moduleName).join(", ") })}{" "}
          <Link to="/settings/modules">{t("whoDoesWhat.modulesLink")}</Link>
        </p>
      )}
    </div>
  );
}

/** Le azioni di un solo modulo: per la pagina dei moduli, appena acceso. Niente se sono tutte coperte. */
export function TasksModule({ module }: { module: string }) {
  const t = useT();
  const q = useCoverage();
  const items = (q.data?.items ?? []).filter((d) => d.module === module && d.enabled);
  if (items.length === 0 || items.every((d) => d.holders.length > 0)) return null;
  return (
    <section
      className="flex flex-col gap-2 border border-rule p-3"
      aria-label={t("whoDoesWhat.moduleTitle", { name: moduleName(module) })}
      data-testid={`modulo-compiti-${module}`}
    >
      <span className="font-semibold">{t("whoDoesWhat.moduleTitle", { name: moduleName(module) })}</span>
      <span className="text-[12.5px] text-muted">{t("whoDoesWhat.moduleHint")}</span>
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
        <span className="font-semibold">{t("whoDoesWhat.pm.name")}</span>
        <span className="text-[12.5px] text-muted">
          {people.length > 0 ? t("whoDoesWhat.pm.some", { count: people.length }) : t("whoDoesWhat.pm.none")}
        </span>
      </span>
      {people.length > 0 && (
        <span className="text-[13px]">
          {namesText(
            people.slice(0, 6).map((p) => t("whoDoesWhat.pm.person", { name: p.name, count: p.projects })),
            Math.max(0, people.length - 6),
          )}
        </span>
      )}
      <span className="text-[12.5px] text-muted">
        {t("whoDoesWhat.pm.how")} <Link to="/projects">{t("whoDoesWhat.pm.link")}</Link>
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
            {d.level === "blocking" ? t("whoDoesWhat.nobodyBlocking") : t("whoDoesWhat.nobodyAdvised")}
          </span>
        ) : (
          <span className="text-[12.5px] text-muted">{t("whoDoesWhat.people", { count: d.holders.length })}</span>
        )}
      </span>
      {!gap && (
        <span className="text-[13px]">
          {namesText(
            d.holders.slice(0, 6).map((h) => h.name),
            Math.max(0, d.holders.length - 6),
          )}
        </span>
      )}
      {gap && dutyHint(d.key) && <span className="text-[12.5px] text-muted">{dutyHint(d.key)}</span>}
      <span className="text-[12.5px] text-muted">
        {d.roles.length > 0
          ? t("whoDoesWhat.roles", { roles: d.roles.map((r) => `«${r.name}»`).join(", ") })
          : t("whoDoesWhat.noRoles")}{" "}
        {d.roles.length > 0 && !open && (
          <button
            type="button"
            className="touch-44 text-accent underline"
            onClick={() => setOpen(true)}
            data-testid={`assegna-${d.key}`}
          >
            {gap ? t("whoDoesWhat.assign") : t("whoDoesWhat.assignMore")}
          </button>
        )}
        {d.roles.length === 0 && (
          <Link to="/settings/people" search={{ tab: "roles" }}>
            {t("whoDoesWhat.createRole")}
          </Link>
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
      for (const k of [
        "chi-fa-cosa",
        "chi-puo",
        "admin-roles",
        "admin-members",
        "admin-member",
        "admin-groups",
        "avvio",
        "todo",
      ])
        qc.invalidateQueries({ queryKey: [k] });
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
          <span className="label">{t("whoDoesWhat.form.role")}</span>
          <Select className="field" value={role} onChange={(e) => setRole(e.target.value)}>
            {d.roles.map((r) => (
              <option key={r.id} value={r.id}>
                {r.name}
              </option>
            ))}
          </Select>
        </label>
      )}
      <label className="flex flex-col gap-1">
        <span className="label">
          {d.roles.length === 1 ? t("whoDoesWhat.form.whoRole", { role: d.roles[0].name }) : t("whoDoesWhat.form.who")}
        </span>
        <Select
          className="field"
          value={who}
          onChange={(e) => setWho(e.target.value)}
          required
          data-testid={`assegna-chi-${d.key}`}
        >
          <option value="">{t("whoDoesWhat.form.choose")}</option>
          <optgroup label={t("whoDoesWhat.form.people")}>
            {people.map((m) => (
              <option key={m.id} value={`m:${m.id}`}>
                {m.display_name}
              </option>
            ))}
          </optgroup>
          {(groups.data?.items ?? []).length > 0 && (
            <optgroup label={t("whoDoesWhat.form.groups")}>
              {(groups.data?.items ?? []).map((g) => (
                <option key={g.id} value={`g:${g.id}`}>
                  {g.name}
                </option>
              ))}
            </optgroup>
          )}
        </Select>
      </label>
      <MutError errors={[save.error, members.error, groups.error]} />
      <span className="flex gap-2">
        <button type="submit" className="btn btn-primary touch-44" disabled={!role || !who || save.isPending}>
          {t("whoDoesWhat.form.save")}
        </button>
        <button type="button" className="btn touch-44" onClick={onClose}>
          {t("whoDoesWhat.form.cancel")}
        </button>
      </span>
    </form>
  );
}
