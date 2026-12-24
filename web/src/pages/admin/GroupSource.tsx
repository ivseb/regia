// Chi c'è in un gruppo: persone scelte a mano oppure quelle di un gruppo aziendale. Il gruppo aziendale si può scrivere
// anche prima di collegare l'accesso aziendale: vale da quando il collegamento c'è.
import { useId, useState, type ReactNode } from "react";
import { Link } from "@tanstack/react-router";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { idpApi, type AdminGroup } from "../../api/adminApi";
import { MutError } from "../../components/adminUi";
import { useT } from "../../i18n/react";

/** children: come si aggiungono le persone a mano, quando la scelta è quella. */
export function GroupSource({ group, children }: { group: AdminGroup; children: ReactNode }) {
  const t = useT();
  const qc = useQueryClient();
  const list = useId();
  const [corporate, setCorporate] = useState(group.idp_managed);
  const [name, setName] = useState("");
  const idp = useQuery({ queryKey: ["admin-idp"], queryFn: idpApi.overview });
  const known = idp.data?.groups ?? [];
  const linked = known.flatMap((g) =>
    g.mappings.filter((m) => m.group_id === group.id).map((m) => ({ id: m.id, name: g.display_name || g.external_id })),
  );
  const refresh = () => {
    for (const k of ["admin-idp", "admin-groups", "admin-members", "admin-member"])
      void qc.invalidateQueries({ queryKey: [k] });
  };
  const link = useMutation({
    mutationFn: async () => {
      const wanted = name.trim();
      const found = known.find((g) => g.external_id === wanted || g.display_name === wanted);
      const id = found?.id ?? (await idpApi.createGroup(wanted, "")).id;
      return idpApi.map(id, group.id);
    },
    onSuccess: () => {
      setName("");
      refresh();
    },
  });
  const unlink = useMutation({
    mutationFn: async () => {
      for (const m of linked) await idpApi.unmap(m.id);
    },
    onSuccess: refresh,
  });
  const notConnected = !!idp.data && !idp.data.oidc.enabled && !idp.data.scim_active;
  const choose = (next: boolean) => {
    setCorporate(next);
    if (!next && linked.length) unlink.mutate();
  };
  return (
    <div className="flex flex-col gap-2">
      <fieldset className="m-0 flex flex-col gap-1.5 border-0 p-0">
        <legend className="sr-only">{t("organization.source.legend")}</legend>
        {[false, true].map((v) => (
          <label key={String(v)} className="flex min-h-9 items-center gap-2 max-md:min-h-11">
            <input
              type="radio"
              name={list + "source"}
              checked={corporate === v}
              disabled={unlink.isPending || link.isPending}
              onChange={() => choose(v)}
            />
            {t(v ? "organization.source.corporate" : "organization.source.manual")}
          </label>
        ))}
      </fieldset>
      {corporate && (
        <div className="flex flex-col gap-2 border-l-2 border-accent pl-3">
          {linked.length > 0 ? (
            <p className="m-0">
              {t("organization.source.linked", { count: linked.length, names: linked.map((l) => l.name).join(", ") })}
            </p>
          ) : (
            <form
              className="flex flex-col gap-2"
              onSubmit={(e) => {
                e.preventDefault();
                if (name.trim()) link.mutate();
              }}
            >
              <label className="flex flex-col gap-1">
                <span className="label">{t("organization.source.name")}</span>
                <span className="flex flex-wrap gap-2">
                  <input
                    className="field min-w-0 flex-1"
                    list={list}
                    value={name}
                    onChange={(e) => setName(e.target.value)}
                  />
                  <button className="btn py-1.5" disabled={!name.trim() || link.isPending}>
                    {t("organization.source.link")}
                  </button>
                </span>
              </label>
              <datalist id={list}>
                {known.map((g) => (
                  <option key={g.id} value={g.external_id}>
                    {g.display_name}
                  </option>
                ))}
              </datalist>
              {group.members.length > 0 && (
                <span className="text-[12.5px] text-flag">{t("organization.source.warning")}</span>
              )}
            </form>
          )}
          {notConnected && (
            <span className="text-[12.5px] text-muted">
              {t("organization.source.notConnected")}{" "}
              <Link to="/settings/access" className="text-accent underline">
                {t("organization.source.connect")}
              </Link>
            </span>
          )}
        </div>
      )}
      {!corporate && !group.idp_managed && children}
      <MutError errors={[idp.error, link.error, unlink.error]} />
    </div>
  );
}
