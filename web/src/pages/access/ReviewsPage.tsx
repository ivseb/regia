// Configurazione → Persone e accessi → Revisione degli accessi: campagne, accessi alle applicazioni
// del catalogo e accessi in scadenza. Regole in internal/modules/access; guida in
// docs/access-review.md.
import { useState } from "react";
import { Link, useNavigate } from "@tanstack/react-router";
import { useQuery } from "@tanstack/react-query";
import { PageHeader } from "../../shell";
import { ErrorNote, Loading, SectionTitle, useSingleSubmission } from "../../components/ui";
import { Select } from "../../components/select";
import { useT } from "../../i18n/react";
import { fmtDate, fmtDateTime } from "../../i18n/format";
import { api } from "../../api";
import {
  accessApi,
  progress,
  type AppSummary,
  type CampaignInput,
  type CampaignKind,
  type Part,
} from "../../api/accessApi";
import { DueText, ReviewsNav, StatusChip, type ReviewsTab } from "./ui";
import { Tag } from "../../components/adminUi";
import { WhoCanDoIt } from "../../components/WhoCanDoIt";
import { EmergencyReviews } from "./EmergencyReviews";

export function ReviewsPage({ tab }: { tab: ReviewsTab }) {
  const t = useT();
  return (
    <>
      <PageHeader path={t("access.path")} title={t("access.title")} />
      <ReviewsNav active={tab} />
      <div className="flex max-w-[1100px] flex-col gap-6 px-4 py-4 md:px-7">
        {tab === "campaigns" && <CampaignsTab />}
        {tab === "campaigns" && <EmergencyReviews />}
        {tab === "applications" && <ApplicationsTab />}
        {tab === "deadlines" && <ExpiringTab />}
      </div>
    </>
  );
}

function CampaignsTab() {
  const t = useT();
  const list = useQuery({ queryKey: ["access", "campaigns"], queryFn: accessApi.campaigns });
  const [creating, setCreating] = useState(false);
  if (list.isPending) return <Loading />;
  if (list.error) return <ErrorNote error={list.error} />;
  const items = list.data.items;
  return (
    <>
      <p className="m-0 max-w-3xl text-muted">{t("access.intro")}</p>
      {list.data.can_manage && !creating && (
        <div>
          <button type="button" className="btn btn-primary" onClick={() => setCreating(true)}>
            {t("access.new")}
          </button>
        </div>
      )}
      {/* Chi non lancia le campagne legge chi lo fa e a chi chiedere il ruolo, non un pulsante che manca. */}
      {!list.data.can_manage && <WhoCanDoIt perm="access.review" what={t("whoDoesWhat.what.accessReview")} />}
      {creating && <NewCampaign onCancel={() => setCreating(false)} />}
      <section className="flex flex-col gap-2" aria-label={t("access.list")}>
        <SectionTitle aside={<span className="font-mono text-[11.5px] text-muted tabular">{items.length}</span>}>
          {t("access.list")}
        </SectionTitle>
        {items.length === 0 && (
          <p className="m-0 text-muted">{list.data.can_see_all ? t("access.empty") : t("access.emptyMine")}</p>
        )}
        <ul className="m-0 flex list-none flex-col p-0">
          {items.map((c) => (
            <li
              key={c.id}
              className="grid grid-cols-1 gap-x-3 gap-y-1 border-b border-hair py-2 lg:grid-cols-[minmax(0,1fr)_8rem_12rem_9rem]"
            >
              <span className="min-w-0">
                <Link
                  to="/settings/access-reviews/$number"
                  params={{ number: String(c.number) }}
                  className="font-medium text-fg no-underline hover:underline"
                >
                  <span className="font-mono text-[12px] text-muted">{t("access.number", { n: c.number })}</span>{" "}
                  {c.title}
                </Link>
                <span className="block text-[12px] text-muted">{t(`access.kind.${c.kind}`)}</span>
              </span>
              <span>
                <StatusChip c={c} />
              </span>
              <span className="text-[12.5px]">
                <DueText due={c.due_on} status={c.status} />
              </span>
              <span className="text-[12.5px] tabular">
                {c.status === "draft" ? (
                  <span className="text-muted">—</span>
                ) : (
                  <>
                    {t("access.progress", {
                      pct: progress(c.counts),
                      done: c.counts.total - c.counts.pending,
                      total: c.counts.total,
                    })}
                    {c.mine > 0 && <span className="block text-accent">{t("access.mine", { count: c.mine })}</span>}
                  </>
                )}
              </span>
            </li>
          ))}
        </ul>
      </section>
    </>
  );
}

const PARTS: Part[] = ["roles", "groups", "group_roles", "externals", "unit_assignments"];
// La revisione per responsabile si sceglie: di partenza le parti sono quelle di chi gestisce gli accessi.
const DEFAULT_PARTS: Part[] = PARTS.filter((p) => p !== "unit_assignments");

function NewCampaign({ onCancel }: { onCancel: () => void }) {
  const t = useT();
  const nav = useNavigate();
  const members = useQuery({ queryKey: ["members"], queryFn: api.members });
  const apps = useQuery({ queryKey: ["access", "apps"], queryFn: accessApi.applications });
  const [kind, setKind] = useState<CampaignKind>("regia");
  const [title, setTitle] = useState("");
  const [description, setDescription] = useState("");
  const [due, setDue] = useState("");
  const [reminder, setReminder] = useState(7);
  const [undecided, setUndecided] = useState<"keep" | "revoke">("keep");
  const [reviewer, setReviewer] = useState("");
  const [parts, setParts] = useState<Part[]>(DEFAULT_PARTS);
  const [selected, setSelected] = useState<string[]>([]);
  const [controls, setControls] = useState("");
  const create = useSingleSubmission({
    mutationFn: () => {
      const input: CampaignInput = {
        kind,
        title,
        description,
        due_on: due,
        reminder_days: reminder,
        undecided,
        default_reviewer_id: reviewer,
        scope: {
          parts: kind === "regia" ? parts : [],
          applications: kind === "applications" ? selected : [],
          controls: controls
            .split(/[\s,;]+/)
            .map((s) => s.trim())
            .filter(Boolean),
        },
      };
      return accessApi.create(input);
    },
    onSuccess: (c) => nav({ to: "/settings/access-reviews/$number", params: { number: String(c.number) } }),
  });
  const withAccounts = (apps.data?.items ?? []).filter((a) => a.accounts > 0);
  return (
    <form
      className="flex max-w-[720px] flex-col gap-3 border border-hair p-4"
      onSubmit={(e) => {
        e.preventDefault();
        create.mutate();
      }}
    >
      <SectionTitle>{t("access.new")}</SectionTitle>
      <fieldset className="m-0 flex flex-wrap gap-4 border-0 p-0">
        <legend className="label mb-1">{t("access.form.kind")}</legend>
        {(["regia", "applications"] as CampaignKind[]).map((k) => (
          <label key={k} className="flex items-start gap-2">
            <input type="radio" name="kind" className="mt-0.5" checked={kind === k} onChange={() => setKind(k)} />
            <span>
              <span className="font-medium">{t(`access.kind.${k}`)}</span>
              <span className="block text-[12.5px] text-muted">{t(`access.kindHelp.${k}`)}</span>
            </span>
          </label>
        ))}
      </fieldset>
      <label className="flex flex-col gap-1">
        <span className="label">{t("access.form.title")}</span>
        <input
          className="field"
          value={title}
          onChange={(e) => setTitle(e.target.value)}
          required
          maxLength={200}
          placeholder={t("access.form.titlePlaceholder")}
        />
      </label>
      <label className="flex flex-col gap-1">
        <span className="label">{t("access.form.description")}</span>
        <textarea className="field min-h-[56px]" value={description} onChange={(e) => setDescription(e.target.value)} />
      </label>
      {kind === "regia" ? (
        <fieldset className="m-0 flex flex-col gap-1.5 border-0 p-0">
          <legend className="label mb-1">{t("access.form.parts")}</legend>
          {PARTS.map((p) => (
            <label key={p} className="flex items-start gap-2">
              <input
                type="checkbox"
                className="mt-0.5"
                checked={parts.includes(p)}
                onChange={(e) => setParts(e.target.checked ? [...parts, p] : parts.filter((x) => x !== p))}
              />
              <span>
                {t(`access.part.${p}`)}
                <span className="block text-[12px] text-muted">{t(`access.partHelp.${p}`)}</span>
              </span>
            </label>
          ))}
        </fieldset>
      ) : (
        <fieldset className="m-0 flex flex-col gap-1.5 border-0 p-0">
          <legend className="label mb-1">{t("access.form.applications")}</legend>
          {apps.isPending && <Loading rows={2} />}
          {withAccounts.length === 0 && !apps.isPending && (
            <p className="m-0 text-[12.5px] text-muted">{t("access.form.noAccounts")}</p>
          )}
          {withAccounts.map((a) => (
            <div key={a.id} className="flex flex-col">
              <label className="flex items-start gap-2">
                <input
                  type="checkbox"
                  className="mt-0.5"
                  checked={selected.includes(a.id)}
                  onChange={(e) =>
                    setSelected(e.target.checked ? [...selected, a.id] : selected.filter((x) => x !== a.id))
                  }
                />
                <span>
                  {a.title} <span className="font-mono text-[11.5px] text-muted">{a.key}</span>
                  <span className="block text-[12px] text-muted">
                    {t("access.apps.accounts", { count: a.accounts })} ·{" "}
                    {a.owner ? t("access.apps.owner", { name: a.owner.name }) : t("access.apps.noOwner")}
                  </span>
                </span>
              </label>
              {/* Il collegamento sta fuori dall'etichetta della casella. */}
              {!a.owner && (
                <span className="pl-6 text-[12px]">
                  <OwnerLink app={a} />
                </span>
              )}
            </div>
          ))}
        </fieldset>
      )}
      <div className="grid grid-cols-1 gap-3 sm:grid-cols-3">
        <label className="flex flex-col gap-1">
          <span className="label">{t("access.form.due")}</span>
          <input type="date" className="field" value={due} onChange={(e) => setDue(e.target.value)} />
        </label>
        <label className="flex flex-col gap-1">
          <span className="label">{t("access.form.reminder")}</span>
          <input
            type="number"
            min={1}
            max={60}
            className="field tabular"
            value={reminder}
            onChange={(e) => setReminder(Number(e.target.value) || 7)}
          />
        </label>
        <label className="flex flex-col gap-1">
          <span className="label">{t("access.form.undecided")}</span>
          <Select
            className="field"
            value={undecided}
            onChange={(e) => setUndecided(e.target.value as "keep" | "revoke")}
          >
            <option value="keep">{t("access.undecided.keep")}</option>
            <option value="revoke">{t("access.undecided.revoke")}</option>
          </Select>
        </label>
      </div>
      <label className="flex flex-col gap-1">
        <span className="label">{t("access.form.reviewer")}</span>
        <Select className="field" value={reviewer} onChange={(e) => setReviewer(e.target.value)}>
          <option value="">{t("access.form.reviewerNone")}</option>
          {(members.data?.items ?? []).map((m) => (
            <option key={m.id} value={m.id}>
              {m.display_name}
            </option>
          ))}
        </Select>
        <span className="text-[12px] text-muted">
          {kind === "regia" ? t("access.form.reviewerHelpRegia") : t("access.form.reviewerHelpApps")}
        </span>
      </label>
      <label className="flex flex-col gap-1">
        <span className="label">{t("access.form.controls")}</span>
        <input
          className="field font-mono text-[12.5px]"
          value={controls}
          onChange={(e) => setControls(e.target.value)}
          placeholder="GRC-12, GRC-14"
        />
        <span className="text-[12px] text-muted">{t("access.form.controlsHelp")}</span>
      </label>
      <ErrorNote error={create.error} />
      <div className="flex gap-2">
        <button
          className="btn btn-primary"
          disabled={create.isPending || !title.trim() || (kind === "applications" && selected.length === 0)}
        >
          {t("access.form.create")}
        </button>
        <button type="button" className="btn" onClick={onCancel}>
          {t("settings.common.annulla")}
        </button>
      </div>
    </form>
  );
}

function ApplicationsTab() {
  const t = useT();
  const list = useQuery({ queryKey: ["access", "apps"], queryFn: accessApi.applications });
  if (list.isPending) return <Loading />;
  if (list.error) return <ErrorNote error={list.error} />;
  const items = list.data.items;
  return (
    <>
      <p className="m-0 max-w-3xl text-muted">{t("access.apps.intro")}</p>
      <section className="flex flex-col gap-2" aria-label={t("access.nav.applications")}>
        {items.length === 0 && <p className="m-0 text-muted">{t("access.apps.empty")}</p>}
        <div
          className="hidden grid-cols-[minmax(0,1fr)_7rem_12rem_10rem] gap-x-3 border-b border-hair pb-1 text-[11.5px] text-muted lg:grid"
          aria-hidden="true"
        >
          <span>{t("access.apps.colApp")}</span>
          <span>{t("access.apps.colAccounts")}</span>
          <span>{t("access.apps.colAttention")}</span>
          <span>{t("access.apps.colLast")}</span>
        </div>
        <ul className="m-0 flex list-none flex-col p-0">
          {items.map((a) => (
            <li
              key={a.id}
              className="grid grid-cols-1 gap-x-3 gap-y-1 border-b border-hair py-2 lg:grid-cols-[minmax(0,1fr)_7rem_12rem_10rem]"
            >
              <span className="min-w-0">
                <Link
                  to="/settings/access-reviews/applications/$app"
                  params={{ app: a.key }}
                  className="font-medium text-fg no-underline hover:underline"
                >
                  {a.title}
                </Link>{" "}
                <span className="font-mono text-[11.5px] text-muted">{a.key}</span>
                <span className="block text-[12px] text-muted">
                  {a.owner ? t("access.apps.owner", { name: a.owner.name }) : <NoOwner app={a} />}
                </span>
              </span>
              <span className="text-[12.5px] tabular">{t("access.apps.accounts", { count: a.accounts })}</span>
              <span className="flex flex-wrap gap-1 text-[12px]">
                {a.suspended > 0 && <Tag tone="danger">{t("access.apps.suspended", { count: a.suspended })}</Tag>}
                {a.unmatched > 0 && <Tag tone="flag">{t("access.apps.unmatched", { count: a.unmatched })}</Tag>}
                {a.privileged > 0 && <Tag tone="muted">{t("access.apps.privileged", { count: a.privileged })}</Tag>}
                {a.revocations_requested > 0 && (
                  <Tag tone="flag">{t("access.apps.requested", { count: a.revocations_requested })}</Tag>
                )}
              </span>
              <span className="text-[12px] text-muted">
                {a.last_import_at
                  ? t("access.apps.lastImport", { date: fmtDate(a.last_import_at) })
                  : t("access.apps.neverImported")}
                {a.last_review_at && (
                  <span className="block">{t("access.apps.lastReview", { date: fmtDate(a.last_review_at) })}</span>
                )}
              </span>
            </li>
          ))}
        </ul>
      </section>
    </>
  );
}

function ExpiringTab() {
  const t = useT();
  const list = useQuery({ queryKey: ["access", "expiring"], queryFn: () => accessApi.expiring(60) });
  if (list.isPending) return <Loading />;
  if (list.error) return <ErrorNote error={list.error} />;
  const items = list.data.items;
  return (
    <>
      <p className="m-0 max-w-3xl text-muted">{t("access.expiring.intro")}</p>
      {items.length === 0 && <p className="m-0 text-muted">{t("access.expiring.empty")}</p>}
      <ul className="m-0 flex list-none flex-col p-0" aria-label={t("access.nav.expiring")}>
        {items.map((x, i) => (
          <li
            key={i}
            className="grid grid-cols-1 gap-x-3 gap-y-0.5 border-b border-hair py-2 lg:grid-cols-[minmax(0,1fr)_12rem_12rem]"
          >
            <span className="min-w-0">
              {x.member_id ? (
                <Link
                  to="/settings/people"
                  search={{ tab: "members", sel: x.member_id }}
                  className="font-medium text-fg no-underline hover:underline"
                >
                  {x.member_name || x.group_name}
                </Link>
              ) : (
                <span className="font-medium">{x.group_name}</span>
              )}
              <span className="block text-[12.5px] text-muted">
                {x.kind === "member"
                  ? t("access.expiring.member")
                  : x.kind === "role"
                    ? t("access.expiring.role", { role: x.role_name })
                    : t("access.expiring.group", { group: x.group_name })}
              </span>
            </span>
            <span className={`text-[12.5px] ${x.expired ? "text-danger" : ""}`}>
              {x.expired
                ? t("access.expiring.expired", { date: fmtDateTime(x.expires_at) })
                : fmtDateTime(x.expires_at)}
            </span>
            <span className="text-[12px] text-muted">
              {x.set_by_name && t("access.expiring.setBy", { name: x.set_by_name })}
            </span>
          </li>
        ))}
      </ul>
    </>
  );
}

/**
 * «senza owner» porta alla scheda dell'applicazione: in «Persone e ruoli» si sceglie il team
 * owner, e da lì si indica il responsabile del team, che è chi rivede gli accessi.
 */
function NoOwner({ app }: { app: AppSummary }) {
  const t = useT();
  return (
    <>
      {t("access.apps.noOwner")} · <OwnerLink app={app} />
    </>
  );
}

function OwnerLink({ app }: { app: AppSummary }) {
  const t = useT();
  return (
    <Link
      to="/e/$key"
      params={{ key: app.key }}
      className="text-accent underline"
      aria-label={t("roles.access.setOwnerLabel", { app: app.key })}
    >
      {t("roles.access.setOwner")}
    </Link>
  );
}
