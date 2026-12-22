// Riservatezza della singola richiesta (docs/confidentiality.md): la sezione «Chi la vede» della scheda.
// L'etichetta e il segno negli elenchi stanno in ../confidentiality.tsx.
import { useEffect, useState } from "react";
import { Link } from "@tanstack/react-router";
import { useMutation } from "@tanstack/react-query";
import type { ElementDetail } from "../../api";
import { EntitySelect } from "../../components/select";
import { ErrorNote } from "../../components/ui";
import { useT } from "../../i18n/react";
import { confidentialityApi, type ConfHolder } from "../../api/confidentialityApi";
import { useRefreshElement } from "./ElementSections";

const ids = (l: ConfHolder[]) => l.map((h) => h.id);
const hintsOf = (l: ConfHolder[]) => Object.fromEntries(l.map((h) => [h.id, h.name]));

/** Contenuto della sezione «Riservatezza» della colonna laterale. */
export function ConfidentialSide({ detail }: { detail: ElementDetail }) {
  const t = useT();
  const c = detail.confidential;
  const refresh = useRefreshElement(detail.element.key || detail.element.id);
  const [on, setOn] = useState(!!c?.on);
  const [members, setMembers] = useState<string[]>(c ? ids(c.members) : []);
  const [groups, setGroups] = useState<string[]>(c ? ids(c.groups) : []);
  const [note, setNote] = useState<string | null>(null);
  // Chi ha scelto i nomi li ha già in mano: gli altri arrivano dal server con il dettaglio.
  const [hints, setHints] = useState<Record<string, string>>({
    ...hintsOf(c?.members ?? []),
    ...hintsOf(c?.groups ?? []),
  });
  useEffect(() => {
    if (!c) return;
    setOn(c.on);
    setMembers(ids(c.members));
    setGroups(ids(c.groups));
    setHints((h) => ({ ...h, ...hintsOf(c.members), ...hintsOf(c.groups) }));
  }, [c]);
  const save = useMutation({
    mutationFn: (body: { on: boolean }) => confidentialityApi.set(detail.element.id, { on: body.on, members, groups }),
    onSuccess: (_r, body) => {
      setNote(
        !body.on ? t("confidentiality.removed") : c?.on ? t("confidentiality.savedList") : t("confidentiality.saved"),
      );
      refresh();
    },
  });
  if (!c) return null;
  // Togliere l'accesso ristretto espone la richiesta a tutti: si chiede conferma.
  const remove = () => {
    setNote(null);
    if (window.confirm(t("confidentiality.removeConfirm"))) save.mutate({ on: false });
  };
  const locked = c.on && !c.can_remove;

  if (c.on && c.inherited) {
    return (
      <div className="flex flex-col gap-2 text-[13px]">
        <p className="m-0">{t("confidentiality.inherited", { key: c.root_key ?? "" })}</p>
        {c.root_key && (
          <Link className="self-start" to="/e/$key" params={{ key: c.root_key }}>
            {t("confidentiality.inheritedOpen", { key: c.root_key })}
          </Link>
        )}
        <p className="m-0 text-[12.5px] text-muted">{t("confidentiality.always")}</p>
      </div>
    );
  }

  if (!c.can_edit) {
    return (
      <div className="flex flex-col gap-2 text-[13px]">
        {c.on ? (
          <>
            <p className="m-0 font-semibold">{t("confidentiality.who")}</p>
            {c.members.length + c.groups.length > 0 ? (
              <ul className="m-0 list-none p-0">
                {[...c.members, ...c.groups].map((h) => (
                  <li key={h.id}>{h.name}</li>
                ))}
              </ul>
            ) : (
              <p className="m-0 text-muted">{t("confidentiality.none")}</p>
            )}
            <p className="m-0 text-[12.5px] text-muted">{t("confidentiality.always")}</p>
          </>
        ) : null}
        <p className="m-0 text-[12.5px] text-muted">{t("confidentiality.readOnly")}</p>
        <ErrorNote error={save.error} />
        {c.can_remove && (
          <button type="button" className="btn touch-44 self-start" disabled={save.isPending} onClick={remove}>
            {t("confidentiality.remove")}
          </button>
        )}
      </div>
    );
  }

  return (
    <form
      className="flex flex-col gap-3 text-[13px]"
      onSubmit={(e) => {
        e.preventDefault();
        if (!on && c.on) return remove();
        setNote(null);
        save.mutate({ on });
      }}
    >
      <p className="m-0 text-[12.5px] text-muted">{t("confidentiality.intro")}</p>
      <label className="flex items-start gap-2">
        <input
          type="checkbox"
          className="mt-0.5"
          checked={on}
          disabled={locked}
          onChange={(e) => setOn(e.target.checked)}
        />
        <span className="font-semibold">{t("confidentiality.toggle")}</span>
      </label>
      {locked && <p className="m-0 text-[12.5px] text-muted">{t("confidentiality.removeWho")}</p>}
      {on && (
        <>
          <div className="flex flex-col gap-1">
            <span className="label m-0">{t("confidentiality.members")}</span>
            <EntitySelect
              kind="member"
              multiple
              value={members}
              hints={hints}
              placeholder={t("confidentiality.membersPlaceholder")}
              aria-label={t("confidentiality.members")}
              onChange={(v) => setMembers(v)}
            />
          </div>
          <div className="flex flex-col gap-1">
            <span className="label m-0">{t("confidentiality.groups")}</span>
            <EntitySelect
              kind="group"
              multiple
              value={groups}
              hints={hints}
              placeholder={t("confidentiality.groupsPlaceholder")}
              aria-label={t("confidentiality.groups")}
              onChange={(v) => setGroups(v)}
            />
          </div>
          <p className="m-0 text-[12.5px] text-muted">{t("confidentiality.always")}</p>
          <p className="m-0 text-[12.5px] text-muted">{t("confidentiality.keepMe")}</p>
        </>
      )}
      <ErrorNote error={save.error} />
      {note && (
        <p role="status" className="m-0 text-[12.5px]">
          {note}
        </p>
      )}
      <span className="flex flex-wrap gap-2">
        <button className="btn btn-primary touch-44" disabled={save.isPending || (!on && !c.on)}>
          {save.isPending
            ? t("confidentiality.saving")
            : !on && c.on
              ? t("confidentiality.remove")
              : t("confidentiality.save")}
        </button>
      </span>
    </form>
  );
}
