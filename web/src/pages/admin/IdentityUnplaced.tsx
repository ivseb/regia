import { useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { orgApi } from "../../api";
import { identityRulesApi, type Unplaced } from "../../api/identityRulesApi";
import { ErrorNote, SectionTitle } from "../../components/ui";
import { Select } from "../../components/select";
import { useT } from "../../i18n/react";

// Persone il cui reparto, per l'IdP, non corrisponde a nessuna unità: si mostra solo se ce ne sono.
export function UnplacedSection() {
  const t = useT();
  const queue = useQuery({ queryKey: ["admin-idp-unplaced"], queryFn: identityRulesApi.unplaced });
  const items = queue.data?.items ?? [];
  if (!items.length) return null;
  return (
    <section className="flex flex-col gap-3">
      <SectionTitle>{t("identity.queue.title")}</SectionTitle>
      <p className="m-0 text-[12.5px] text-muted">{t("identity.queue.intro")}</p>
      <ul className="m-0 flex list-none flex-col p-0" aria-label={t("identity.queue.title")}>
        {items.map((u) => (
          <UnplacedRow key={u.value} item={u} />
        ))}
      </ul>
    </section>
  );
}

function UnplacedRow({ item }: { item: Unplaced }) {
  const t = useT();
  const qc = useQueryClient();
  const units = useQuery({ queryKey: ["org-units", "all"], queryFn: () => orgApi.units({ limit: 500 }) });
  const [unit, setUnit] = useState("");
  const locate = useMutation({
    mutationFn: () => identityRulesApi.locate(item.value, unit),
    onSuccess: () => {
      for (const k of ["admin-idp-unplaced", "admin-members", "admin-member", "assignments", "org-units"])
        qc.invalidateQueries({ queryKey: [k] });
    },
  });
  return (
    <li className="flex flex-col gap-1.5 border-b border-hair py-2.5">
      <div className="flex flex-wrap items-center gap-2">
        <code className="font-mono text-[12.5px] font-medium">{item.value}</code>
        <span className="text-[12.5px] text-muted">
          {t("identity.queue.people", { count: item.count, names: item.people.join(", ") })}
        </span>
      </div>
      <div className="flex flex-wrap items-end gap-2">
        <label className="flex min-w-56 flex-col gap-1">
          <span className="label">{t("identity.queue.unit")}</span>
          <Select value={unit} onChange={(e) => setUnit(e.target.value)}>
            <option value="">{t("identity.queue.choose")}</option>
            {(units.data?.items ?? [])
              .filter((x) => !x.archived)
              .map((x) => (
                <option key={x.id} value={x.id}>
                  {x.path || x.name}
                </option>
              ))}
          </Select>
        </label>
        <button className="btn" disabled={!unit || locate.isPending} onClick={() => locate.mutate()}>
          {t("identity.queue.locate")}
        </button>
      </div>
      <ErrorNote error={locate.error} />
    </li>
  );
}
