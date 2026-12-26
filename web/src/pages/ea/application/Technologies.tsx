// «Con che tecnologie gira»: le tecnologie dichiarate, con la fine del supporto, e la loro scelta dal catalogo.
import { useState } from "react";
import { Link } from "@tanstack/react-router";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { eaApi, type Profile } from "../../../api/eaApi";
import { ErrorNote, SectionTitle, date } from "../../../components/ui";
import { Trans } from "../../../i18n/Trans";
import { useT } from "../../../i18n/react";

export function Technologies({ profile, canWrite }: { profile: Profile; canWrite: boolean }) {
  const t = useT();
  const [editing, setEditing] = useState(false);
  const items = profile.technologies;
  if (items.length === 0 && !canWrite) return null;
  return (
    <section className="flex min-w-0 flex-col gap-2" aria-label={t("ea.landscape.tech")} data-testid="application-tech">
      <SectionTitle
        aside={
          canWrite &&
          !editing && (
            <button type="button" className="text-[12px] text-accent underline" onClick={() => setEditing(true)}>
              {items.length > 0 ? t("ea.application.edit") : t("ea.application.tech.pick")}
            </button>
          )
        }
      >
        {t("ea.landscape.tech")}
      </SectionTitle>
      {editing ? (
        <Picker profile={profile} onClose={() => setEditing(false)} />
      ) : items.length === 0 ? (
        <p className="m-0 text-muted">{t("ea.landscape.noTech")}</p>
      ) : (
        <ul className="m-0 grid list-none grid-cols-[repeat(auto-fill,minmax(min(100%,190px),1fr))] gap-x-6 p-0">
          {items.map((x) => (
            <li key={x.id} className="flex flex-col border-b border-hair py-1.5">
              <span className="font-semibold break-words">
                {x.name} {x.version}
              </span>
              <Support left={x.days_left} ends={x.end_of_support ?? x.end_of_life} />
            </li>
          ))}
        </ul>
      )}
    </section>
  );
}

function Support({ left, ends }: { left: number | null; ends: string | null }) {
  const t = useT();
  if (left === null || !ends) return null;
  const tone = left < 0 ? "font-semibold text-danger" : left <= 180 ? "font-semibold text-flag" : "text-muted";
  return (
    <span className={`text-[12.5px] ${tone}`}>
      {t(left < 0 ? "ea.landscape.supportEnded" : "ea.landscape.supportUntil", { day: date(ends) })}
    </span>
  );
}

function Picker({ profile, onClose }: { profile: Profile; onClose: () => void }) {
  const t = useT();
  const qc = useQueryClient();
  const catalog = useQuery({ queryKey: ["ea", "technologies"], queryFn: eaApi.technologies });
  const [chosen, setChosen] = useState<string[]>(profile.technologies.map((x) => x.id));
  const save = useMutation({
    mutationFn: () => eaApi.setTechnologies(profile.node.id, chosen),
    onSuccess: () => {
      qc.invalidateQueries({ queryKey: ["ea"] });
      onClose();
    },
  });
  const empty = catalog.data?.items.length === 0;
  return (
    <div className="flex flex-col gap-2">
      <div className="flex max-h-60 flex-col overflow-y-auto">
        {catalog.data?.items.map((x) => (
          <label key={x.id} className="flex items-center gap-2 py-0.5">
            <input
              type="checkbox"
              checked={chosen.includes(x.id)}
              onChange={(e) => setChosen(e.target.checked ? [...chosen, x.id] : chosen.filter((id) => id !== x.id))}
            />
            {x.name} {x.version}
          </label>
        ))}
        {empty && (
          <span className="text-muted">
            <Trans
              k="ea.order.sezione.noCatalogue"
              slots={{
                link: (
                  <Link to="/architecture/settings" className="text-accent underline">
                    {t("ea.order.impostazioni")}
                  </Link>
                ),
              }}
            />
          </span>
        )}
      </div>
      <span className="flex gap-2">
        {!empty && (
          <button className="btn btn-primary" disabled={save.isPending} onClick={() => save.mutate()}>
            {t("ea.sections.save")}
          </button>
        )}
        <button className="btn" onClick={onClose}>
          {t("ea.sections.cancel")}
        </button>
      </span>
      <ErrorNote error={catalog.error ?? save.error} />
    </div>
  );
}
