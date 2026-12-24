// Eliminare per sempre un'organizzazione sospesa: si spiega che cosa va via e che cosa resta, e la conferma è
// riscrivere l'identificativo. Le organizzazioni eliminate restano elencate con la data e chi l'ha deciso.
import { useId, useState } from "react";
import { useMutation } from "@tanstack/react-query";
import { organizationsApi, type DeletedOrg, type OrgRow } from "../../api/organizationsApi";
import { ErrorNote, SectionTitle, date } from "../../components/ui";
import { useT } from "../../i18n/react";

export function DeleteOrganization({
  org,
  onCancel,
  onDone,
}: {
  org: OrgRow;
  onCancel: () => void;
  onDone: () => void;
}) {
  const t = useT();
  const titleId = useId();
  const confirmId = useId();
  const [typed, setTyped] = useState("");
  const remove = useMutation({ mutationFn: () => organizationsApi.remove(org.id, typed.trim()), onSuccess: onDone });
  return (
    <form
      className="flex flex-col gap-3 border border-rule p-4"
      aria-labelledby={titleId}
      data-testid={`org-elimina-${org.slug}`}
      onSubmit={(e) => {
        e.preventDefault();
        remove.mutate();
      }}
    >
      <h3 id={titleId} className="m-0 text-[14px] font-bold [overflow-wrap:anywhere]">
        {t("organizations.delete.title", { name: org.name })}
      </h3>
      <p className="m-0">{t("organizations.delete.what", { count: org.members })}</p>
      <p className="m-0 text-muted">{t("organizations.delete.stays")}</p>
      <div className="flex flex-col gap-1.5">
        <label htmlFor={confirmId} className="label [overflow-wrap:anywhere]">
          {t("organizations.delete.confirm", { slug: org.slug })}
        </label>
        <input
          id={confirmId}
          className="field font-mono"
          autoFocus
          autoComplete="off"
          autoCapitalize="none"
          spellCheck={false}
          value={typed}
          onChange={(e) => setTyped(e.target.value)}
        />
      </div>
      <ErrorNote error={remove.error} />
      <div className="flex flex-wrap gap-2">
        <button
          type="submit"
          className="btn btn-danger"
          disabled={remove.isPending || remove.isSuccess || typed.trim() !== org.slug}
        >
          {remove.isPending ? t("organizations.delete.doing") : t("organizations.delete.do")}
        </button>
        <button type="button" className="btn" disabled={remove.isPending} onClick={onCancel}>
          {t("organizations.delete.cancel")}
        </button>
      </div>
    </form>
  );
}

export function DeletedOrganizations({ items }: { items: DeletedOrg[] }) {
  const t = useT();
  if (items.length === 0) return null;
  return (
    <section className="flex flex-col gap-3" aria-label={t("organizations.deleted.title")}>
      <SectionTitle>{t("organizations.deleted.title")}</SectionTitle>
      <ul className="m-0 flex list-none flex-col p-0" data-testid="organizzazioni-eliminate">
        {items.map((o) => (
          <li
            key={`${o.slug}-${o.deleted_at}`}
            className="flex flex-wrap items-baseline gap-x-4 gap-y-1 border-b border-hair py-2"
          >
            <span className="min-w-0 flex-1 basis-56 [overflow-wrap:anywhere]">
              {o.name} <span className="font-mono text-[12px] text-muted">{o.slug}</span>
            </span>
            <span className="text-[12.5px] text-muted">
              {o.deleted_by
                ? t("organizations.deleted.by", { date: date(o.deleted_at), name: o.deleted_by })
                : t("organizations.deleted.on", { date: date(o.deleted_at) })}
            </span>
          </li>
        ))}
      </ul>
    </section>
  );
}
