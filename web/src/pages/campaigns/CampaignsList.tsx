import { useState, type FormEvent } from "react";
import { Link, useNavigate } from "@tanstack/react-router";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import { PageHeader, useMe } from "../../shell";
import { PortfolioTabs } from "../../components/portfolio-ui";
import { useT } from "../../i18n/react";
import { OptionSelect } from "../../components/select";
import { EmptyState } from "../../components/emptyState";
import { ErrorNote, Loading, date, useSingleSubmission } from "../../components/ui";
import { campagnaApi } from "../../api/campagnaApi";
import { CeilingBar, StatusChip, intervallo } from "./campaign-ui";

// Le campagne di demand: una per esercizio, con la fase corrente e quanto del plafond è già impegnato.

export function CampagnePage() {
  const t = useT();
  const q = useQuery({ queryKey: ["campagne"], queryFn: campagnaApi.list });
  const [creating, setCreating] = useState(false);
  const perms = useMe().data?.active_tenant?.permissions ?? [];
  const canManage = perms.includes("*") || perms.includes("demand.campaigns");
  return (
    <>
      <PageHeader
        aiuto={t("campaign.intro")}
        path={t("campaign.crumb")}
        title={t("campaign.title")}
        actions={
          canManage ? (
            <button
              className="btn btn-primary"
              onClick={() => setCreating((c) => !c)}
              aria-expanded={creating}
              data-testid="nuova-campagna"
            >
              {t("campaign.nuova")}
            </button>
          ) : undefined
        }
      />
      <PortfolioTabs />
      <div className="flex flex-col gap-5 px-4 pt-5 pb-10 md:px-7">
        {creating && <NewCampaign onDone={() => setCreating(false)} />}
        {q.isLoading && <Loading />}
        {q.error && <ErrorNote error={q.error} />}
        {q.data && q.data.items.length === 0 && !creating && (
          <EmptyState
            title={t("campaign.vuoto.title")}
            text={t("campaign.vuoto.text")}
            action={
              canManage ? (
                <button className="btn" onClick={() => setCreating(true)}>
                  {t("campaign.nuova")}
                </button>
              ) : undefined
            }
          />
        )}
        {q.data && q.data.items.length > 0 && (
          <ul className="m-0 flex list-none flex-col gap-3 p-0" data-testid="elenco-campagne">
            {q.data.items.map((c) => (
              <li
                key={c.id}
                className="flex flex-col gap-2 border border-hair p-3 md:grid md:grid-cols-[minmax(0,1.4fr)_minmax(0,1fr)_minmax(0,1.2fr)] md:items-center md:gap-5"
              >
                <div className="flex min-w-0 flex-col gap-1">
                  <Link to="/campaigns/$id" params={{ id: c.id }} className="text-[16px] font-semibold break-words">
                    {c.title}
                  </Link>
                  <span className="text-[12.5px] text-muted">
                    {t("campaign.esercizio", { year: c.fiscal_year })} ·{" "}
                    {t("campaign.richieste", { count: c.requests })}
                  </span>
                  <span>
                    <StatusChip status={c.status} />
                  </span>
                </div>
                <div className="flex min-w-0 flex-col gap-0.5 text-[13px]">
                  {c.current_phase && c.status !== "closed" ? (
                    <>
                      <span className="label text-muted">{t("campaign.currentStage")}</span>
                      <span className="font-medium">{c.current_phase.label}</span>
                      <span className="text-[12.5px] text-muted">{intervallo(t, c.current_phase)}</span>
                    </>
                  ) : (
                    <span className="text-muted">
                      {c.status === "closed" && c.closed_at
                        ? t("campaign.closedOn", { when: date(c.closed_at) })
                        : t("campaign.noStage")}
                    </span>
                  )}
                </div>
                <CeilingBar envelope={c.envelope_cents} used={c.committed_cents} />
              </li>
            ))}
          </ul>
        )}
      </div>
    </>
  );
}

function NewCampaign({ onDone }: { onDone: () => void }) {
  const t = useT();
  const qc = useQueryClient();
  const navigate = useNavigate();
  const years = useQuery({ queryKey: ["campagne", "esercizi"], queryFn: campagnaApi.years });
  const fields = useQuery({ queryKey: ["campagne", "campi"], queryFn: campagnaApi.fields });
  const [year, setYear] = useState("");
  const [title, setTitle] = useState("");
  const [group, setGroup] = useState("");
  const [subgroup, setSubgroup] = useState("");
  const free = (years.data?.items ?? []).filter((y) => !y.campaign_id);
  const create = useSingleSubmission({
    mutationFn: () =>
      campagnaApi.create({
        fiscal_year_id: year,
        title,
        group_field: group || undefined,
        subgroup_field: subgroup || undefined,
      }),
    onSuccess: async (c) => {
      await qc.invalidateQueries({ queryKey: ["campagne"] });
      onDone();
      navigate({ to: "/campaigns/$id", params: { id: c.id } });
    },
  });
  const campi = (fields.data?.items ?? []).map((f) => ({ value: f.key, label: f.name }));
  const perms = useMe().data?.active_tenant?.permissions ?? [];
  const canCreateYear = perms.includes("*") || perms.includes("finance.write");
  // Senza un esercizio libero il modulo non si potrebbe inviare: al suo posto si dice che cosa manca e chi lo crea.
  if (years.data && free.length === 0) {
    const none = years.data.items.length === 0;
    return (
      <EmptyState
        title={t(none ? "campaign.years.noneTitle" : "campaign.years.allUsedTitle")}
        text={t(none ? "campaign.years.noneText" : "campaign.years.allUsedText")}
        action={
          canCreateYear ? (
            <Link to="/finance" search={{ tab: "structure" }} className="btn no-underline">
              {t("campaign.years.create")}
            </Link>
          ) : (
            <p className="m-0 text-[13px] text-muted">{t("campaign.years.askFinance")}</p>
          )
        }
      />
    );
  }
  const submit = (e: FormEvent) => {
    e.preventDefault();
    create.mutate();
  };
  return (
    <form
      onSubmit={submit}
      className="flex max-w-3xl flex-col gap-3 border border-hair p-3"
      aria-label={t("campaign.nuova")}
      data-testid="form-nuova-campagna"
    >
      <div className="grid gap-3 sm:grid-cols-2">
        <label className="flex min-w-0 flex-col gap-1">
          <span className="label text-muted">{t("campaign.form.esercizio")}</span>
          <OptionSelect
            className="field"
            required
            value={year}
            onChange={(v) => {
              setYear(v);
              if (!title)
                setTitle(t("campaign.form.proposedTitle", { year: free.find((y) => y.id === v)?.name ?? "" }));
            }}
            placeholder={t("campaign.form.chooseFiscalYear")}
            options={free.map((y) => ({
              value: y.id,
              label: `${y.name}${y.envelope_cents != null ? ` · ${t("campaign.form.withCeiling")}` : ""}`,
            }))}
          />
        </label>
        <label className="flex min-w-0 flex-col gap-1">
          <span className="label text-muted">{t("campaign.form.titolo")}</span>
          <input className="field" required maxLength={200} value={title} onChange={(e) => setTitle(e.target.value)} />
        </label>
        <label className="flex min-w-0 flex-col gap-1">
          <span className="label text-muted">{t("campaign.form.gruppo")}</span>
          <OptionSelect
            className="field"
            value={group}
            onChange={setGroup}
            noneLabel={t("campaign.form.noGroup")}
            options={campi}
          />
          <span className="text-[12px] text-muted">{t("campaign.form.groupHelp")}</span>
        </label>
        <label className="flex min-w-0 flex-col gap-1">
          <span className="label text-muted">{t("campaign.form.subgroup")}</span>
          <OptionSelect
            className="field"
            value={subgroup}
            onChange={setSubgroup}
            noneLabel={t("campaign.form.noGroup")}
            options={campi.filter((c) => c.value !== group)}
          />
        </label>
      </div>
      <ErrorNote error={create.error} />
      <div className="flex flex-wrap gap-2">
        <button className="btn btn-primary" disabled={create.isPending || !year || !title.trim()}>
          {t("campaign.form.crea")}
        </button>
        <button type="button" className="btn" onClick={onDone}>
          {t("common.cancel")}
        </button>
      </div>
    </form>
  );
}
