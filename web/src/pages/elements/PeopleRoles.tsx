// «Persone e ruoli» nella scheda di ogni elemento: chi ha quale
// ruolo, il Responsabile della richiesta e, per chi può, l'editor per aggiungere, cambiare o
// togliere una persona o un gruppo. I ruoli obbligatori che mancano stanno in cima con «Assegna».
// Un avviso altrove (Panoramica del progetto) apre l'editor su un ruolo con openRoleEditor.
// Chi toglie qualcuno da un ruolo, o lo sostituisce, scrive perché: la motivazione resta nella storia
// e nel registro (stakeholders.go). Assegnare un ruolo vuoto o aggiungere un titolare non la chiede.
import { useEffect, useRef, useState } from "react";
import { Link } from "@tanstack/react-router";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { api, type ElementDetail } from "../../api";
import { Avatar } from "../../components/moduleIcon";
import { EntitySelect, OptionSelect } from "../../components/select";
import { ErrorNote, Loading } from "../../components/ui";
import { useT } from "../../i18n/react";
import { useMe } from "../../shell";
import { workApi } from "../../api/workApi";
import { useCanWrite } from "../../components/fields";
import { projectKeys } from "../../api/projectsApi";
import { useRefreshElement } from "./ElementSections";
import { takeRemedy } from "../../components/Remedy";
import {
  OPEN_ROLE_EVENT,
  missingRoles,
  openRoleEditor,
  roleKeys,
  rolesApi,
  type ElementRoles,
  type RoleHolder,
  type RoleSlot,
} from "../../api/rolesApi";

type T = ReturnType<typeof useT>;

/** Chi può assegnare il ruolo, detto a chi non può (per sapere a chi chiedere). */
function whoCan(t: T, type: string, role: string): string {
  if (role === "sponsor") return t("roles.who.sponsor");
  if (type === "business_request") return t("roles.who.request");
  if (type === "project") return t("roles.who.project");
  if (type === "program") return t("roles.who.program");
  return t("roles.who.other");
}

/** Il contenuto della sezione «Persone e ruoli» della colonna laterale. */
export function PeopleRoles({ detail }: { detail: ElementDetail }) {
  const t = useT();
  const el = detail.element;
  const refKey = el.key || el.id;
  const q = useQuery({ queryKey: roleKeys.of(refKey), queryFn: () => rolesApi.roles(refKey) });
  const [editing, setEditing] = useState<string | null>(null);
  const [note, setNote] = useState("");
  const box = useRef<HTMLDivElement>(null);

  // Un avviso («Mancano ruoli obbligatori → Assegna») apre la sezione e l'editor sul ruolo.
  useEffect(() => {
    const open = (e: Event) => {
      const role = (e as CustomEvent<string>).detail;
      setEditing(role);
      setNote("");
      const d = box.current?.closest("details");
      if (d) d.open = true;
      requestAnimationFrame(() =>
        box.current
          ?.querySelector(`[data-role="${CSS.escape(role)}"]`)
          ?.scrollIntoView({ block: "center", behavior: "auto" }),
      );
    };
    window.addEventListener(OPEN_ROLE_EVENT, open);
    return () => window.removeEventListener(OPEN_ROLE_EVENT, open);
  }, []);

  // «Assegna Sponsor» premuto su un'altra pagina (la finanza, SubmitError.tsx): si arriva qui con il ruolo da aprire.
  const loaded = !!q.data;
  useEffect(() => {
    const asked = loaded ? takeRemedy("roles")?.target : undefined;
    if (asked) openRoleEditor(asked);
  }, [loaded]);

  const r = q.data;
  const missing = missingRoles(r);
  // Sul telefono la sezione parte chiusa: se manca un ruolo obbligatorio si apre da sola.
  const anyMissing =
    missing.length > 0 || (el.type === "application" && !!detail.application && !detail.application.team_id);
  useEffect(() => {
    const d = box.current?.closest("details");
    if (anyMissing && d) d.open = true;
  }, [anyMissing]);
  // Si mostrano i ruoli con qualcuno, gli obbligatori e quello che si sta assegnando.
  const shown = (r?.roles ?? []).filter((s) => s.holders.length > 0 || s.required || s.key === editing);
  const addable = r?.can_edit
    ? [
        ...(r.roles ?? [])
          .filter((s) => s.can_edit && !shown.includes(s))
          .map((s) => ({ value: s.key, label: s.name })),
        ...r.others.map((o) => ({ value: o.key, label: o.name, group: t("roles.otherRoles") })),
      ]
    : [];
  // Un ruolo obbligatorio scoperto è già nell'avviso in cima, con «Assegna»: la riga torna quando lo si modifica.
  const rows = shown.filter((s) => s.key === editing || !missing.some((m) => m.key === s.key));
  const extra =
    editing && r && !r.roles.some((s) => s.key === editing) ? r.others.find((o) => o.key === editing) : undefined;
  const slots: RoleSlot[] = extra
    ? [
        ...rows,
        {
          key: extra.key,
          name: extra.name,
          required: false,
          single: false,
          can_edit: true,
          holders: [],
          person_only: false,
        },
      ]
    : rows;

  return (
    <div ref={box} className="flex flex-col gap-3" data-testid="persone-e-ruoli">
      {el.type === "business_request" && <AssigneeRow detail={detail} />}
      {el.type === "application" && detail.application && <OwnerTeamRow detail={detail} />}
      {q.isPending && <Loading rows={2} />}
      <ErrorNote error={q.error} />
      {missing.length > 0 && (
        <div role="status" className="flex flex-col gap-1.5 border-l-2 border-flag pl-2.5 text-[12.5px]">
          <span className="font-semibold text-flag">{t("roles.missingTitle", { count: missing.length })}</span>
          <ul className="m-0 flex list-none flex-col gap-1 p-0">
            {missing.map((m) => (
              <li key={m.key} className="flex flex-wrap items-center justify-between gap-2">
                <span>{m.name}</span>
                {m.can_edit ? (
                  <button
                    type="button"
                    className="btn btn-primary touch-44 px-2 py-0.5 text-[12.5px]"
                    onClick={() => {
                      setEditing(m.key);
                      setNote("");
                    }}
                  >
                    {t("roles.assign")}
                  </button>
                ) : (
                  <span className="text-[12px] text-muted">{whoCan(t, el.type, m.key)}</span>
                )}
              </li>
            ))}
          </ul>
        </div>
      )}
      {r && slots.length === 0 && missing.length === 0 && !editing && (
        <p className="m-0 text-[12.5px] text-muted">{t("work.elementpage.noRoles")}</p>
      )}
      {r && slots.length > 0 && (
        <dl className="m-0 grid grid-cols-[minmax(84px,38%)_minmax(0,1fr)] text-[13px]">
          {slots.map((s) => (
            <RoleRow
              key={s.key}
              refKey={refKey}
              type={el.type}
              slot={s}
              confidential={r.confidential}
              editing={editing === s.key}
              onEdit={(on) => {
                setEditing(on ? s.key : null);
                setNote("");
              }}
              onSaved={(msg) => {
                setEditing(null);
                setNote(msg);
              }}
            />
          ))}
        </dl>
      )}
      {r && editing && !slots.some((s) => s.key === editing) && (
        <p className="m-0 text-[12.5px] text-muted">{whoCan(t, el.type, editing)}</p>
      )}
      {note && (
        <p role="status" className="m-0 text-[12.5px] font-semibold text-ok">
          {note}
        </p>
      )}
      {addable.length > 0 && !editing && (
        <OptionSelect
          options={addable}
          value=""
          placeholder={t("roles.addRole")}
          aria-label={t("roles.addRoleLabel")}
          className="field py-1 text-[12.5px]"
          onChange={(v: string) => {
            if (v) {
              setEditing(v);
              setNote("");
            }
          }}
        />
      )}
    </div>
  );
}

function RoleRow(p: {
  refKey: string;
  type: string;
  slot: RoleSlot;
  confidential: boolean;
  editing: boolean;
  onEdit: (on: boolean) => void;
  onSaved: (msg: string) => void;
}) {
  const t = useT();
  const { slot: s } = p;
  const qc = useQueryClient();
  const refresh = useRefreshElement(p.refKey);
  const done = (data: ElementRoles) => {
    qc.setQueryData(roleKeys.of(p.refKey), data);
    qc.invalidateQueries({ queryKey: projectKeys.overview(p.refKey) });
    qc.invalidateQueries({ queryKey: projectKeys.list });
    refresh();
  };
  // «Togli» chiede prima la motivazione.
  const [removing, setRemoving] = useState<RoleHolder | null>(null);
  const [why, setWhy] = useState("");
  const remove = useMutation({
    mutationFn: (h: RoleHolder) => rolesApi.remove(p.refKey, s.key, h, why.trim()),
    onSuccess: (data, h) => {
      setRemoving(null);
      setWhy("");
      done(data);
      p.onSaved(t("roles.removed", { name: h.name, role: s.name }));
    },
  });
  const action = s.holders.length === 0 ? t("roles.assign") : s.single ? t("roles.change") : t("roles.add");
  return (
    <div className="contents" data-role={s.key}>
      <dt className="border-b border-hair py-1.5 text-muted">
        {s.name}
        {s.required && <span className="block text-[11.5px] text-muted">{t("roles.required")}</span>}
      </dt>
      <dd className="m-0 flex min-w-0 flex-col gap-1 border-b border-hair py-1.5">
        {s.holders.length === 0 && (
          <span className={s.required ? "font-semibold text-flag" : "text-muted"}>{t("roles.nobody")}</span>
        )}
        {s.holders.map((h) => (
          <span key={(h.member_id ?? "") + (h.group_id ?? "")} className="flex min-w-0 items-start gap-1.5 break-words">
            {!h.group_id && <Avatar name={h.name} />}
            <span className="min-w-0 flex-1 pt-0.5">
              {h.name}
              {h.group_id ? <span className="text-muted"> {t("roles.groupSuffix")}</span> : null}
            </span>
            {s.can_edit && !p.editing && !removing && (
              <button
                type="button"
                className="btn btn-quiet shrink-0 px-1.5 py-0 text-[12px]"
                aria-label={t("roles.removeLabel", { name: h.name, role: s.name })}
                disabled={remove.isPending}
                onClick={() => {
                  setRemoving(h);
                  setWhy("");
                  remove.reset();
                }}
              >
                {t("roles.remove")}
              </button>
            )}
          </span>
        ))}
        {removing && (
          <form
            className="mt-1 flex flex-col gap-2 border-l-2 border-flag pl-2.5"
            aria-label={t("roles.peopleChange.removeTitle", { name: removing.name, role: s.name })}
            onSubmit={(e) => {
              e.preventDefault();
              if (why.trim()) remove.mutate(removing);
            }}
          >
            <label className="flex flex-col gap-1">
              <span className="text-[12.5px] font-semibold">
                {t("roles.peopleChange.removeTitle", { name: removing.name, role: s.name })}
              </span>
              <textarea
                className="field min-h-16 py-1 text-[12.5px]"
                required
                autoFocus
                maxLength={2000}
                value={why}
                onChange={(e) => setWhy(e.target.value)}
              />
            </label>
            <span className="text-[12px] text-muted">{t("roles.peopleChange.reasonHelp")}</span>
            <span className="flex gap-2">
              <button className="btn btn-primary px-2.5 py-1 text-[12.5px]" disabled={!why.trim() || remove.isPending}>
                {t("roles.remove")}
              </button>
              <button
                type="button"
                className="btn px-2.5 py-1 text-[12.5px]"
                onClick={() => {
                  setRemoving(null);
                  remove.reset();
                }}
              >
                {t("roles.cancel")}
              </button>
            </span>
          </form>
        )}
        <ErrorNote error={remove.error} />
        {s.can_edit && !p.editing && !removing && (
          <button
            type="button"
            className="btn self-start px-2 py-0.5 text-[12.5px]"
            aria-label={t("roles.actionLabel", { action, role: s.name })}
            onClick={() => p.onEdit(true)}
          >
            {action}
          </button>
        )}
        {p.editing && !s.can_edit && <span className="text-[12px] text-muted">{whoCan(t, p.type, s.key)}</span>}
        {p.editing && s.can_edit && <RoleEditor {...p} onDone={done} />}
      </dd>
    </div>
  );
}

function RoleEditor(p: {
  refKey: string;
  slot: RoleSlot;
  confidential: boolean;
  onEdit: (on: boolean) => void;
  onSaved: (msg: string) => void;
  onDone: (d: ElementRoles) => void;
}) {
  const t = useT();
  const { slot: s } = p;
  const [kind, setKind] = useState<"member" | "group">("member");
  const [value, setValue] = useState("");
  const [why, setWhy] = useState("");
  // Chi perde il ruolo sostituendolo (ruoli a titolare unico): serve la motivazione.
  const losers = s.single ? s.holders.filter((h) => (kind === "member" ? h.member_id : h.group_id) !== value) : [];
  const needsWhy = losers.length > 0;
  const save = useMutation({
    mutationFn: () =>
      rolesApi.set(p.refKey, s.key, {
        ...(kind === "member" ? { member_id: value } : { group_id: value }),
        ...(needsWhy ? { reason: why.trim() } : {}),
      }),
    onSuccess: (data) => {
      p.onDone(data);
      p.onSaved(t("roles.saved", { role: s.name }));
    },
  });
  const replaced = s.single && s.holders.length > 0 ? s.holders.map((h) => h.name).join(", ") : "";
  return (
    <form
      className="mt-1 flex flex-col gap-2 border-l-2 border-accent pl-2.5"
      aria-label={t("roles.whoFor", { role: s.name })}
      onSubmit={(e) => {
        e.preventDefault();
        if (value && (!needsWhy || why.trim())) save.mutate();
      }}
    >
      <span className="text-[12.5px] font-semibold">{t("roles.whoFor", { role: s.name })}</span>
      {!s.person_only && (
        <div role="radiogroup" aria-label={t("roles.kind")} className="flex gap-3 text-[12.5px]">
          {(["member", "group"] as const).map((k) => (
            <label key={k} className="flex items-center gap-1.5">
              <input
                type="radio"
                name={`ruolo-${s.key}`}
                checked={kind === k}
                onChange={() => {
                  setKind(k);
                  setValue("");
                }}
              />
              {k === "member" ? t("roles.person") : t("roles.group")}
            </label>
          ))}
        </div>
      )}
      <EntitySelect
        kind={kind}
        value={value}
        autoFocus
        aria-label={t(kind === "group" ? "roles.pickGroup" : "roles.pickPerson", { role: s.name })}
        className="field py-1"
        onChange={(v: string) => setValue(v)}
      />
      {replaced && <span className="text-[12px] text-muted">{t("roles.replaceHint", { name: replaced })}</span>}
      {needsWhy && (
        <label className="flex flex-col gap-1">
          <span className="text-[12.5px] font-semibold">{t("roles.peopleChange.changeTitle", { role: s.name })}</span>
          <textarea
            className="field min-h-16 py-1 text-[12.5px]"
            required
            maxLength={2000}
            value={why}
            onChange={(e) => setWhy(e.target.value)}
          />
          <span className="text-[12px] text-muted">{t("roles.peopleChange.reasonHelp")}</span>
        </label>
      )}
      {p.confidential && <span className="text-[12px] text-muted">{t("roles.confidential")}</span>}
      <ErrorNote error={save.error} />
      <span className="flex gap-2">
        <button
          className="btn btn-primary px-2.5 py-1 text-[12.5px]"
          disabled={!value || (needsWhy && !why.trim()) || save.isPending}
        >
          {t("roles.save")}
        </button>
        <button type="button" className="btn px-2.5 py-1 text-[12.5px]" onClick={() => p.onEdit(false)}>
          {t("roles.cancel")}
        </button>
      </span>
    </form>
  );
}

/** Il Responsabile della richiesta: chi la segue giorno per giorno, oltre ai ruoli. */
function AssigneeRow({ detail }: { detail: ElementDetail }) {
  const t = useT();
  const el = detail.element;
  const refKey = el.key || el.id;
  const canWrite = useCanWrite(detail);
  const me = useMe();
  const meId = me.data?.active_tenant?.member_id ?? "";
  const qc = useQueryClient();
  const refresh = useRefreshElement(refKey);
  const [open, setOpen] = useState(false);
  const members = useQuery({ queryKey: ["members"], queryFn: api.members, staleTime: 300_000 });
  const assign = useMutation({
    mutationFn: (m: string) => workApi.assign(refKey, m),
    onSuccess: () => {
      setOpen(false);
      qc.invalidateQueries({ queryKey: ["elements"] });
      refresh();
    },
  });
  const name = el.assignee_id ? (members.data?.items.find((m) => m.id === el.assignee_id)?.display_name ?? "…") : "";
  return (
    <dl className="m-0 grid grid-cols-[minmax(84px,38%)_minmax(0,1fr)] text-[13px]" data-testid="responsabile">
      <dt className="border-b border-hair py-1.5 text-muted">
        {t("roles.assignee")}
        <span className="block text-[11.5px]">{t("roles.assigneeHelp")}</span>
      </dt>
      <dd className="m-0 flex min-w-0 flex-col gap-1 border-b border-hair py-1.5">
        {name ? (
          <span className="flex items-start gap-1.5">
            <Avatar name={name} />
            <span className="pt-0.5">{name}</span>
          </span>
        ) : (
          <span className="text-muted">{t("roles.nobody")}</span>
        )}
        {canWrite && !open && (
          <span className="flex flex-wrap gap-1.5">
            {meId && el.assignee_id !== meId && (
              <button
                type="button"
                className="btn px-2 py-0.5 text-[12.5px]"
                title={t("roles.followTitle")}
                disabled={assign.isPending}
                onClick={() => assign.mutate(meId)}
              >
                {t("roles.follow")}
              </button>
            )}
            <button type="button" className="btn btn-quiet px-2 py-0.5 text-[12.5px]" onClick={() => setOpen(true)}>
              {t("roles.change")}
            </button>
          </span>
        )}
        {open && (
          <span className="flex flex-col gap-1.5">
            <EntitySelect
              kind="member"
              value={el.assignee_id ?? ""}
              noneLabel={t("roles.nobody")}
              aria-label={t("roles.assignee")}
              className="field py-1"
              onChange={(v: string) => assign.mutate(v)}
            />
            <button type="button" className="btn self-start px-2 py-0.5 text-[12.5px]" onClick={() => setOpen(false)}>
              {t("roles.cancel")}
            </button>
          </span>
        )}
        <ErrorNote error={assign.error} />
      </dd>
    </dl>
  );
}

/**
 * Il team owner dell'applicazione e il suo responsabile: è lui che rivede gli accessi. Chi
 * ha architecture.write cambia il team; il responsabile del team si cambia in Architettura → Team.
 */
function OwnerTeamRow({ detail }: { detail: ElementDetail }) {
  const t = useT();
  const app = detail.application!;
  const refKey = detail.element.key || detail.element.id;
  const me = useMe();
  const perms = me.data?.active_tenant?.permissions ?? [];
  const canEdit = perms.includes("*") || perms.includes("architecture.write");
  const teams = useQuery({ queryKey: ["teams"], queryFn: api.teams, staleTime: 60_000 });
  const qc = useQueryClient();
  const refresh = useRefreshElement(refKey);
  const [open, setOpen] = useState(false);
  const save = useMutation({
    mutationFn: (team: string) => rolesApi.appTeam(app.id, team),
    onSuccess: () => {
      setOpen(false);
      qc.invalidateQueries({ queryKey: ["teams"] });
      qc.invalidateQueries({ queryKey: ["access"] });
      refresh();
    },
  });
  const team = teams.data?.items.find((x) => x.id === app.team_id);
  return (
    <dl className="m-0 grid grid-cols-[minmax(84px,38%)_minmax(0,1fr)] text-[13px]" data-testid="team-owner">
      <dt className="border-b border-hair py-1.5 text-muted">
        {t("roles.app.team")}
        <span className="block text-[11.5px]">{t("roles.app.teamHelp")}</span>
      </dt>
      <dd className="m-0 flex min-w-0 flex-col gap-1 border-b border-hair py-1.5">
        {app.team ? <span>{app.team}</span> : <span className="font-semibold text-flag">{t("roles.app.noTeam")}</span>}
        {app.team_id && team && (
          <span className={team.lead ? "text-[12px] text-muted" : "text-[12px] font-semibold text-flag"}>
            {team.lead ? t("roles.app.lead", { name: team.lead }) : t("roles.app.noLead")}
          </span>
        )}
        {app.team_id && team && !team.lead && (
          <Link to="/time/team" className="text-[12.5px] text-accent underline">
            {t("roles.app.openTeams")}
          </Link>
        )}
        {canEdit && !open && (
          <button type="button" className="btn self-start px-2 py-0.5 text-[12.5px]" onClick={() => setOpen(true)}>
            {app.team_id ? t("roles.change") : t("roles.assign")}
          </button>
        )}
        {open && (
          <span className="flex flex-col gap-1.5">
            <EntitySelect
              kind="team"
              value={app.team_id ?? ""}
              aria-label={t("roles.app.team")}
              className="field py-1"
              onChange={(v: string) => v && save.mutate(v)}
            />
            <button type="button" className="btn self-start px-2 py-0.5 text-[12.5px]" onClick={() => setOpen(false)}>
              {t("roles.cancel")}
            </button>
          </span>
        )}
        <ErrorNote error={save.error} />
      </dd>
    </dl>
  );
}

/** «Assegna» accanto a un avviso di ruolo mancante: apre l'editor della scheda (solo a chi può). */
export function AssignRoleButton({ refKey, role, name }: { refKey: string; role: string; name: string }) {
  const t = useT();
  const q = useQuery({ queryKey: roleKeys.of(refKey), queryFn: () => rolesApi.roles(refKey) });
  if (!q.data?.roles.some((s) => s.key === role && s.can_edit)) return null;
  return (
    <button
      type="button"
      className="btn touch-44 shrink-0 px-2 py-0.5 text-[12.5px] font-normal text-fg"
      aria-label={t("roles.assignRole", { role: name })}
      onClick={() => openRoleEditor(role)}
    >
      {t("roles.assign")}
    </button>
  );
}
