import { EntitySelect, Select } from "../../components/select";
import { useState } from "react";
import { Link } from "@tanstack/react-router";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { call } from "../../api";
import { dsoApi } from "../../api/devsecopsApi";
import { useT } from "../../i18n/react";
import { panelsApi } from "../../api/panelsApi";
import { useMe } from "../../shell";
import { ErrorNote } from "../../components/ui";

const dateText = (at?: string | null) => (at ? new Date(at).toLocaleString() : "—");

function AppChoice({ value, choose }: { value: string; choose: (id: string) => void }) {
  const t = useT();
  return (
    <div className="flex min-w-0 flex-col gap-1">
      <span>{t("adoption.app")}</span>
      <EntitySelect
        kind="application"
        aria-label={t("adoption.app")}
        className="field"
        value={value}
        onChange={choose}
        noneLabel={t("adoption.later")}
      />
    </div>
  );
}

/** I servizi che mandano dati e non si sa di quale applicazione sono. link: il rimando alla guida, per chi la usa altrove. */
export function UnmappedServices({ link = true }: { link?: boolean }) {
  const t = useT();
  const qc = useQueryClient();
  const me = useMe().data;
  const perms = me?.active_tenant?.permissions ?? [];
  const canMap = perms.some((p) => ["*", "devsecops.admin", "tenant.admin"].includes(p));
  const signals = useQuery({ queryKey: ["pannelli", "segnali"], queryFn: () => panelsApi.segnali() });
  const [service, setService] = useState("");
  const [owner, setOwner] = useState("");
  const assign = useMutation({
    mutationFn: () => call("PATCH", "/devsecops/services/" + encodeURIComponent(service), { intake_owner_id: owner }),
    onSuccess: () => qc.invalidateQueries({ queryKey: ["pannelli", "segnali"] }),
  });
  const [app, setApp] = useState("");
  const map = useMutation({
    mutationFn: () => dsoApi.mapService(service, app),
    onSuccess: async () => {
      setService("");
      setApp("");
      await Promise.all(
        ["pannelli", "vuln-prepare", "pipeline", "devsecops", "connections"].map((k) =>
          qc.invalidateQueries({ queryKey: [k] }),
        ),
      );
    },
  });
  const pending = (signals.data?.items ?? []).filter((i) => !i.application_ref);
  const selected = pending.find((i) => i.service_id === service);
  return (
    <section className="flex flex-col gap-3 border border-hair p-4" data-testid="pipeline-unmapped">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <strong>{t("adoption.queue", { count: pending.length })}</strong>
        {link && (
          <Link to="/settings/links" search={{ connect: true }} className="btn no-underline">
            {t("connections.connect")}
          </Link>
        )}
      </div>
      <ErrorNote error={signals.error} />
      {map.isSuccess && (
        <span className="text-ok" role="status">
          {t("adoption.mapped")}
        </span>
      )}
      {pending.length > 0 && (
        <>
          <span className="text-muted">{t("adoption.queueOwner")}</span>
          <div className="flex flex-wrap items-end gap-3">
            <label className="flex min-w-0 flex-col gap-1">
              {t("adoption.service")}
              <Select
                className="field"
                value={service}
                onChange={(e) => {
                  setService(e.target.value);
                  setOwner(pending.find((i) => i.service_id === e.target.value)?.intake_owner_id ?? "");
                  setApp("");
                  map.reset();
                  assign.reset();
                }}
              >
                <option value="">{t("adoption.pickService")}</option>
                {pending.map((s) => (
                  <option key={s.service_id} value={s.service_id}>
                    {s.service} · {s.intake_owner || t("adoption.noOwner")}
                  </option>
                ))}
              </Select>
            </label>
            {selected && canMap && (
              <>
                <AppChoice value={app} choose={setApp} />
                <button
                  type="button"
                  className="btn btn-primary"
                  disabled={!app || map.isPending}
                  onClick={() => map.mutate()}
                >
                  {t("adoption.map")}
                </button>
              </>
            )}
          </div>
          {selected && (
            <span>
              {t("adoption.dates", { first: dateText(selected.first_seen_at), last: dateText(selected.last_seen_at) })}
            </span>
          )}
          {selected && canMap && (
            <div className="flex flex-wrap items-end gap-3">
              <div className="flex min-w-0 flex-col gap-1">
                <span>{t("adoption.owner")}</span>
                <EntitySelect
                  kind="member"
                  aria-label={t("adoption.owner")}
                  className="field"
                  value={owner}
                  onChange={setOwner}
                  noneLabel={t("adoption.noOwner")}
                />
              </div>
              <button
                type="button"
                className="btn"
                disabled={assign.isPending || map.isPending || owner === (selected.intake_owner_id ?? "")}
                onClick={() => assign.mutate()}
              >
                {t("adoption.assign")}
              </button>
              {assign.isSuccess && owner === (selected.intake_owner_id ?? "") && (
                <span role="status">{t("adoption.assigned")}</span>
              )}
            </div>
          )}
          <ErrorNote error={map.error ?? assign.error} />
        </>
      )}
    </section>
  );
}
