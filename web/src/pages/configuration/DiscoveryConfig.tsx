// Configurazione → Discovery: chi può crearne una, il codice leggibile fuori dalle applicazioni collegate e
// l'accesso straordinario di chi amministra. Nella pagina Discovery resta solo il lavoro.
import { useState } from "react";
import { useNavigate } from "@tanstack/react-router";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import { ApiError } from "../../api";
import { discoverySettingsApi, type CreatorKind, type DiscoverySettings } from "../../api/discoverySettingsApi";
import { knownEntity } from "../../components/entities";
import { EntitySelect, Select } from "../../components/select";
import { ErrorNote, Loading, SectionTitle, useSingleSubmission } from "../../components/ui";
import { useT } from "../../i18n/react";
import { PageHeader, useMe } from "../../shell";

const KINDS: CreatorKind[] = ["group", "unit", "member"];
type Edit = { value: DiscoverySettings; change: (v: Partial<DiscoverySettings>) => void };

function Chosen({ value, change }: Edit) {
  const t = useT();
  const [kind, setKind] = useState<CreatorKind>("group");
  const [holder, setHolder] = useState("");
  const add = () => {
    const known = value.creators.some((c) => c.kind === kind && c.id === holder);
    if (!known)
      change({ creators: [...value.creators, { kind, id: holder, name: knownEntity(kind, holder)?.label ?? "" }] });
    setHolder("");
  };
  return (
    <div className="flex flex-col gap-3 border-l-2 border-hair pl-4">
      {!value.creators.length && <p className="m-0 text-muted">{t("configHub.discovery.chosen.empty")}</p>}
      {!!value.creators.length && (
        <ul className="m-0 flex list-none flex-col p-0">
          {value.creators.map((c) => (
            <li key={c.kind + c.id} className="flex items-center justify-between gap-3 border-b border-hair py-2">
              <span>
                <strong>{c.name}</strong>{" "}
                <span className="text-muted">· {t(`configHub.discovery.kind.${c.kind}`)}</span>
              </span>
              <button
                type="button"
                className="text-accent underline"
                aria-label={t("configHub.discovery.removeNamed", { name: c.name })}
                onClick={() => change({ creators: value.creators.filter((x) => x !== c) })}
              >
                {t("configHub.discovery.remove")}
              </button>
            </li>
          ))}
        </ul>
      )}
      <div className="flex flex-wrap items-end gap-2">
        <Select
          className="field"
          aria-label={t("configHub.discovery.kind")}
          value={kind}
          onChange={(ev) => {
            setKind(ev.target.value as CreatorKind);
            setHolder("");
          }}
        >
          {KINDS.map((k) => (
            <option key={k} value={k}>
              {t(`configHub.discovery.kind.${k}`)}
            </option>
          ))}
        </Select>
        <div className="min-w-[16rem] flex-1">
          <EntitySelect
            key={kind}
            kind={kind}
            value={holder}
            aria-label={t("configHub.discovery.pick")}
            onChange={setHolder}
          />
        </div>
        <button type="button" className="btn" disabled={!holder} onClick={add}>
          {t("configHub.discovery.add")}
        </button>
      </div>
    </div>
  );
}

function Creators({ value, change }: Edit) {
  const t = useT();
  return (
    <fieldset className="m-0 flex flex-col gap-3 border-0 p-0">
      <SectionTitle>{t("configHub.discovery.who")}</SectionTitle>
      <legend className="sr-only">{t("configHub.discovery.who")}</legend>
      {(["requests", "chosen"] as const).map((mode) => (
        <label key={mode} className="flex cursor-pointer items-start gap-3">
          <input
            type="radio"
            name="discovery-creators"
            className="mt-1"
            checked={value.creator_mode === mode}
            onChange={() => change({ creator_mode: mode })}
          />
          <span className="flex flex-col">
            <span className="font-semibold">{t(`configHub.discovery.mode.${mode}`)}</span>
            <span className="text-muted">{t(`configHub.discovery.mode.${mode}.d`)}</span>
          </span>
        </label>
      ))}
      {value.creator_mode === "chosen" && <Chosen value={value} change={change} />}
    </fieldset>
  );
}

/** Per quando nessuno dei partecipanti può aprire la Discovery: dura un quarto d'ora e resta nel registro. */
function Emergency({ tenant }: { tenant: string }) {
  const t = useT();
  const go = useNavigate();
  const [id, setId] = useState("");
  const [reason, setReason] = useState("");
  const enter = useSingleSubmission({
    mutationFn: () => discoverySettingsApi.enter(id, tenant, reason.trim()),
    onSuccess: (r) => void go({ to: "/discovery", search: { id: r.id } }),
  });
  return (
    <details>
      <summary className="cursor-pointer font-semibold">{t("configHub.discovery.enter")}</summary>
      <form
        className="flex flex-col gap-3 pt-3"
        onSubmit={(ev) => {
          ev.preventDefault();
          enter.mutate();
        }}
      >
        <p className="m-0 text-muted">{t("configHub.discovery.enter.d")}</p>
        <label className="flex flex-col gap-1">
          {t("configHub.discovery.enter.id")}
          <input className="field" value={id} onChange={(ev) => setId(ev.target.value.trim())} />
        </label>
        <label className="flex flex-col gap-1">
          {t("configHub.discovery.enter.why")}
          <input className="field" maxLength={500} value={reason} onChange={(ev) => setReason(ev.target.value)} />
        </label>
        <ErrorNote error={enter.error} />
        <button
          className="btn self-start"
          disabled={enter.isPending || reason.trim().length < 10 || !/^[a-f0-9-]{36}$/i.test(id)}
        >
          {t("configHub.discovery.enter.go")}
        </button>
      </form>
    </details>
  );
}

const lines = (text: string) =>
  text
    .split("\n")
    .map((x) => x.trim())
    .filter(Boolean);

function Form({ saved, tenant }: { saved: DiscoverySettings; tenant: string }) {
  const t = useT();
  const qc = useQueryClient();
  const [value, set] = useState(saved);
  const [repos, setRepos] = useState(saved.repositories.join("\n"));
  const next = { ...value, repositories: lines(repos) };
  const save = useSingleSubmission({
    mutationFn: () => discoverySettingsApi.save(next),
    onSuccess: (r) => {
      qc.setQueryData(["discovery-settings", tenant], r);
      void qc.invalidateQueries({ queryKey: ["discovery", tenant] });
      void qc.invalidateQueries({ queryKey: ["me"] });
      set(r);
      setRepos(r.repositories.join("\n"));
    },
  });
  const changed = JSON.stringify(next) !== JSON.stringify(saved);
  const nobody = value.creator_mode === "chosen" && !value.creators.length;
  const change = (v: Partial<DiscoverySettings>) => {
    save.reset();
    set((old) => ({ ...old, ...v }));
  };
  return (
    <>
      <form
        className="flex flex-col gap-6"
        onSubmit={(ev) => {
          ev.preventDefault();
          save.mutate();
        }}
      >
        <Creators value={value} change={change} />
        <details open={!!saved.repositories.length}>
          <summary className="cursor-pointer font-semibold">{t("configHub.discovery.code")}</summary>
          <div className="flex flex-col gap-2 pt-3">
            <p className="m-0 text-muted">{t("configHub.discovery.code.d")}</p>
            <label className="flex flex-col gap-1">
              {t("configHub.discovery.code.list")}
              <textarea className="field" rows={4} value={repos} onChange={(ev) => setRepos(ev.target.value)} />
            </label>
            <small className="text-muted">{t("configHub.discovery.code.how")}</small>
          </div>
        </details>
        {nobody && <p className="m-0 text-flag">{t("configHub.discovery.nobody")}</p>}
        <ErrorNote error={save.error} />
        <div className="flex items-center gap-3">
          <button className="btn btn-primary" disabled={!changed || save.isPending}>
            {t("configHub.discovery.save")}
          </button>
          {save.isSuccess && !changed && <span role="status">{t("configHub.discovery.saved")}</span>}
        </div>
      </form>
      <Emergency tenant={tenant} />
    </>
  );
}

export function DiscoveryConfig() {
  const t = useT();
  const tenant = useMe().data?.active_tenant?.tenant_id ?? "";
  const settings = useQuery({
    queryKey: ["discovery-settings", tenant],
    queryFn: discoverySettingsApi.get,
    enabled: !!tenant,
    retry: false,
  });
  const forbidden = settings.error instanceof ApiError && settings.error.status === 403;
  return (
    <>
      <PageHeader path={t("configHub.discovery.path")} title={t("configHub.indice.e.discovery.t")} />
      <div className="flex max-w-[760px] flex-col gap-6 px-4 pb-12 md:px-7" data-testid="discovery-config">
        <p className="m-0 text-muted">{t("configHub.discovery.intro")}</p>
        {settings.isPending && <Loading />}
        {forbidden ? (
          <p className="m-0 text-muted">{t("settings.common.needAdminPermission")}</p>
        ) : (
          <ErrorNote error={settings.error} />
        )}
        {settings.data && <Form saved={settings.data} tenant={tenant} />}
      </div>
    </>
  );
}
