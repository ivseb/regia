import { lazy, Suspense, useState } from "react";
import { useMutation, useQuery } from "@tanstack/react-query";
import { orgApi, type OrgMember, type OrgRole, type OrgUnitNode } from "../../api";
import { ConfirmStep } from "../../components/ConfirmStep";
import { EntitySelect, OptionSelect } from "../../components/select";
import { ErrorNote, Loading } from "../../components/ui";
import { Dialog } from "../../components/work-ui";
import { useT } from "../../i18n/react";
import { Field } from "../budget/budget-ui";
import { removePersonEffects } from "./unitEffects";

const AccountEditor = lazy(() => import("../admin/Admin").then((m) => ({ default: m.AccountEditor })));

const ROLES: OrgRole[] = ["manager", "finance_ref", "member"];

/** Chi fa parte dell'unità e con quale ruolo. */
export function UnitPeople({
  unit,
  admin,
  canEdit,
  onChanged,
}: {
  unit: OrgUnitNode;
  admin: boolean;
  canEdit: boolean;
  onChanged: () => void;
}) {
  const t = useT();
  const list = useQuery({ queryKey: ["org", "members", unit.id], queryFn: () => orgApi.members(unit.id) });
  const [person, setPerson] = useState("");
  const set = useMutation({
    mutationFn: (v: { member: string; role: OrgRole }) => orgApi.setMember(unit.id, v.member, v.role),
    onSuccess: onChanged,
  });
  const remove = useMutation({
    mutationFn: (member: string) => orgApi.removeMember(unit.id, member),
    onSuccess: onChanged,
  });
  const items = list.data?.items ?? [];
  const roles = ROLES.map((r) => ({ value: r, label: t(`budget.org.role.${r}`) }));
  const row = (m: OrgMember) => (
    <li key={m.member_id} className="grid gap-1 border-b border-hair py-2">
      <span className="flex flex-wrap items-baseline justify-between gap-x-3">
        {admin ? (
          <button
            type="button"
            className="touch-44 text-left font-semibold text-accent"
            onClick={() => setPerson(m.member_id)}
          >
            {m.name}
          </button>
        ) : (
          <strong>{m.name}</strong>
        )}
        <span className="min-w-0 break-all text-[12px] text-muted">{m.email}</span>
      </span>
      {canEdit ? (
        <span className="flex flex-wrap items-center gap-3">
          <OptionSelect
            className="field w-48"
            aria-label={t("budget.org.roleOf", { name: m.name })}
            value={m.role}
            onChange={(r) => set.mutate({ member: m.member_id, role: r as OrgRole })}
            options={roles}
          />
          <RemovePerson unit={unit} person={m} onRemove={() => remove.mutate(m.member_id)} />
        </span>
      ) : (
        <span className="text-[12.5px]">{t(`budget.org.role.${m.role}`)}</span>
      )}
    </li>
  );
  // Chi non può aggiungere nessuno non ha niente da fare in un elenco vuoto.
  if (!canEdit && list.data && items.length === 0) return null;
  return (
    <section className="grid gap-3" aria-label={t("budget.org.peopleOf", { name: unit.name })}>
      <h3 className="m-0 text-base font-semibold">{t("budget.org.people")}</h3>
      <ErrorNote error={list.error ?? set.error ?? remove.error} />
      {list.isPending && <Loading />}
      {list.data && items.length === 0 && <p className="m-0 text-[13px] text-muted">{t("budget.org.noPeople")}</p>}
      {items.length > 0 && <ul className="m-0 grid list-none p-0">{items.map(row)}</ul>}
      {canEdit && (
        <AddPerson
          known={items}
          roles={roles}
          pending={set.isPending}
          onAdd={(member, role) => set.mutateAsync({ member, role })}
        />
      )}
      {person && (
        <Dialog wide title={t("settings.admin.personDetail")} onClose={() => setPerson("")}>
          <Suspense fallback={<Loading />}>
            <AccountEditor person={person} onClose={() => setPerson("")} />
          </Suspense>
        </Dialog>
      )}
    </section>
  );
}

/** «Togli»: un clic per chi è un membro, una conferma per chi guida l'unità, che resterebbe senza responsabile. */
function RemovePerson({ unit, person, onRemove }: { unit: OrgUnitNode; person: OrgMember; onRemove: () => void }) {
  const t = useT();
  const effects = removePersonEffects(unit, person);
  if (effects.length > 0)
    return (
      <ConfirmStep
        link
        danger
        className="text-[12.5px]"
        label={
          <>
            <span aria-hidden="true">{t("budget.org.remove")}</span>
            <span className="sr-only">{t("budget.org.removeOf", { name: person.name })}</span>
          </>
        }
        question={t("organization.unitEffects.remove.question", { name: person.name, unit: unit.name })}
        confirmLabel={t("budget.org.remove")}
        effects={effects}
        onConfirm={onRemove}
        testId="unita-togli"
      />
    );
  return (
    <button
      type="button"
      className="touch-44 text-[12.5px] text-muted underline hover:text-fg"
      aria-label={t("budget.org.removeOf", { name: person.name })}
      onClick={onRemove}
    >
      {t("budget.org.remove")}
    </button>
  );
}

function AddPerson({
  known,
  roles,
  pending,
  onAdd,
}: {
  known: OrgMember[];
  roles: { value: OrgRole; label: string }[];
  pending: boolean;
  onAdd: (member: string, role: OrgRole) => Promise<unknown>;
}) {
  const t = useT();
  const [who, setWho] = useState("");
  const [role, setRole] = useState<OrgRole>("member");
  return (
    <form
      className="grid gap-3 sm:grid-cols-2 sm:items-end"
      onSubmit={(e) => {
        e.preventDefault();
        // L'errore lo mostra la sezione, che tiene la richiesta.
        if (who)
          onAdd(who, role).then(
            () => setWho(""),
            () => undefined,
          );
      }}
    >
      <Field label={t("budget.org.field.person")}>
        <EntitySelect
          kind="member"
          value={who}
          onChange={setWho}
          filter={(o) => !known.some((m) => m.member_id === o.value)}
        />
      </Field>
      <Field label={t("budget.org.field.role")}>
        <OptionSelect value={role} onChange={(r) => setRole(r as OrgRole)} options={roles} />
      </Field>
      <button className="btn min-h-11 justify-self-start" disabled={!who || pending}>
        {t("budget.org.addPerson")}
      </button>
    </form>
  );
}
