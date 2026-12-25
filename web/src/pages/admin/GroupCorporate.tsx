// Il gruppo aziendale da cui arrivano le persone. Quelli già arrivati dalla rubrica si scelgono da un elenco; un nome
// scritto a mano resta «in attesa» finché la rubrica non ne manda uno uguale.
import { useState } from "react";
import { Link } from "@tanstack/react-router";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { idpApi, type AdminGroup } from "../../api/adminApi";
import { MutError } from "../../components/adminUi";
import { Select } from "../../components/select";
import { useT } from "../../i18n/react";
import { invalidateAll } from "./panel";

export function GroupCorporate({ group }: { group: AdminGroup }) {
  const t = useT();
  const idp = useQuery({ queryKey: ["admin-idp"], queryFn: idpApi.overview });
  const waiting = group.corporate.filter((c) => c.waiting);
  const arrived = group.corporate.filter((c) => !c.waiting);
  const connected = !idp.data || idp.data.oidc.enabled || idp.data.scim_active;
  return (
    <>
      {arrived.length > 0 && (
        <p className="m-0">
          {t("organization.source.linked", { count: arrived.length, names: arrived.map((c) => c.name).join(", ") })}
        </p>
      )}
      {waiting.map((c) => (
        <p key={c.mapping_id} className="m-0 border-l-2 border-flag pl-3" role="note">
          {t("organization.source.waiting", { name: c.name })}
        </p>
      ))}
      {group.corporate.length === 0 && idp.data && <LinkForm key={String(connected)} group={group} />}
      {!connected && (
        <span className="text-[12.5px] text-muted">
          {t("organization.source.notConnected")}{" "}
          <Link to="/settings/access" className="text-accent underline">
            {t("organization.source.connect")}
          </Link>
        </span>
      )}
      <MutError errors={[idp.error]} />
    </>
  );
}

function LinkForm({ group }: { group: AdminGroup }) {
  const t = useT();
  const qc = useQueryClient();
  const idp = useQuery({ queryKey: ["admin-idp"], queryFn: idpApi.overview });
  const known = idp.data?.groups ?? [];
  const arrived = known.filter((g) => g.source !== "manual" || g.members > 0);
  const [typing, setTyping] = useState(arrived.length === 0);
  const [value, setValue] = useState("");
  const link = useMutation({
    mutationFn: async () => {
      const wanted = value.trim();
      const same = (v: string) => v.toLowerCase() === wanted.toLowerCase();
      const found = known.find((g) => g.id === wanted || same(g.external_id) || same(g.display_name));
      return idpApi.map(found?.id ?? (await idpApi.createGroup(wanted, "")).id, group.id);
    },
    onSuccess: () => invalidateAll(qc),
  });
  return (
    <form
      className="flex flex-col gap-2"
      onSubmit={(e) => {
        e.preventDefault();
        if (value.trim()) link.mutate();
      }}
    >
      <label className="flex flex-col gap-1">
        <span className="label">{t(typing ? "organization.source.name" : "organization.source.pick")}</span>
        {typing ? (
          <input className="field" maxLength={300} value={value} onChange={(e) => setValue(e.target.value)} />
        ) : (
          <Select className="field" value={value} onChange={(e) => setValue(e.target.value)}>
            <option value="">{t("organization.source.choose")}</option>
            {arrived.map((g) => (
              <option key={g.id} value={g.id}>
                {g.display_name || g.external_id}
              </option>
            ))}
          </Select>
        )}
      </label>
      {typing && <span className="text-[12.5px] text-muted">{t("organization.source.nameHelp")}</span>}
      {group.members.length > 0 && <span className="text-[12.5px] text-flag">{t("organization.source.warning")}</span>}
      <div className="flex flex-wrap items-center gap-3">
        <button className="btn btn-primary py-1.5" disabled={!value.trim() || link.isPending}>
          {t("organization.source.link")}
        </button>
        {arrived.length > 0 && (
          <button
            type="button"
            className="text-[12.5px] text-accent underline max-md:min-h-11"
            onClick={() => {
              setTyping(!typing);
              setValue("");
            }}
          >
            {t(typing ? "organization.source.fromList" : "organization.source.notInList")}
          </button>
        )}
      </div>
      <MutError errors={[link.error]} />
    </form>
  );
}
