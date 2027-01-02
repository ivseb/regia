// Configurazione → Registro di audit: eventi del tenant con filtri (azione, entità, autore,
// date) e verifica della catena di hash. Serve audit.read (anche tramite *).
import { EntitySelect, OptionSelect, Select } from "../../components/select";
import { useNavigate, useSearch } from "@tanstack/react-router";
import { actionLabel, areaLabel, AUDIT_AREAS } from "./auditLabels";
import { useState, type FormEvent } from "react";
import { useInfiniteQuery, useMutation } from "@tanstack/react-query";
import { ApiError } from "../../api";
import { adminApi, type AuditFilter, type AuditItem } from "../../api/adminApi";
import { PageHeader } from "../../shell";
import { ErrorNote, SectionTitle } from "../../components/ui";
import { dateTime } from "../../components/adminUi";
import { useT } from "../../i18n/react";
import { validateAuditSearch } from "../../routeSearch";
import { tr } from "../../i18n/core";
import { Trans } from "../../i18n/Trans";
import { RestoreValues } from "../../configHub/restore";
import { restoredNote } from "../../configHub/LatestChanges";
import { useTypeNames } from "../../api/typesApi";
import { detailLines, entityText, type AuditEntities } from "../../configHub/auditPhrases";

const ACTION_GROUPS: { v: string; label: string }[] = [
  {
    v: "",
    get label() {
      return tr("settings.audit.group.all");
    },
  },
  {
    v: "member",
    get label() {
      return tr("settings.audit.group.member");
    },
  },
  {
    v: "role",
    get label() {
      return tr("settings.audit.group.role");
    },
  },
  {
    v: "group",
    get label() {
      return tr("settings.audit.group.group");
    },
  },
  {
    v: "tenant",
    get label() {
      return tr("settings.audit.group.tenant");
    },
  },
  {
    v: "webhook",
    get label() {
      return tr("settings.audit.group.webhook");
    },
  },
  {
    v: "api_token",
    get label() {
      return tr("settings.audit.group.api_token");
    },
  },
  {
    v: "element",
    get label() {
      return tr("settings.audit.group.element");
    },
  },
  {
    v: "approval",
    get label() {
      return tr("settings.audit.group.approval");
    },
  },
  {
    v: "delegation",
    get label() {
      return tr("settings.audit.group.delegation");
    },
  },
  {
    v: "process",
    get label() {
      return tr("settings.audit.group.process");
    },
  },
  {
    v: "finance",
    get label() {
      return tr("settings.audit.group.finance");
    },
  },
];

export function AuditLog() {
  const t = useT();
  // I filtri applicati stanno nell'indirizzo (area ed entity_id anche da «Ultime modifiche qui»); ciò che si sta
  // scegliendo e non è ancora applicato resta qui, e riparte dall'indirizzo quando questo cambia.
  const filter: AuditFilter = validateAuditSearch(useSearch({ strict: false }));
  const navigate = useNavigate();
  const setFilter = (f: AuditFilter) =>
    void navigate({ to: "/settings/audit", search: validateAuditSearch(f), resetScroll: false });
  const [draft, setDraft] = useState<AuditFilter>(filter);
  const applied = JSON.stringify(filter);
  const [seen, setSeen] = useState(applied);
  if (seen !== applied) {
    setSeen(applied);
    setDraft(filter);
  }
  const page = useInfiniteQuery({
    queryKey: ["audit", filter],
    queryFn: ({ pageParam }) => adminApi.audit(filter, pageParam),
    initialPageParam: undefined as number | undefined,
    getNextPageParam: (last) => last.next_before,
  });
  const verify = useMutation({ mutationFn: adminApi.verifyAudit });
  const actors: Record<string, string> = Object.assign({}, ...(page.data?.pages ?? []).map((p) => p.actors ?? {}));
  const entities: AuditEntities = Object.assign({}, ...(page.data?.pages ?? []).map((p) => p.entities ?? {}));
  const items = (page.data?.pages ?? []).flatMap((p) => p.items);
  // Gli eventi che chi legge può ripristinare («Ripristina questi valori»).
  const restorable = new Set((page.data?.pages ?? []).flatMap((p) => p.restorable ?? []));

  function submit(e: FormEvent) {
    e.preventDefault();
    setFilter({ ...draft });
  }

  if (page.error instanceof ApiError && page.error.status === 403) {
    return (
      <>
        <PageHeader path={t("settings.path.audit")} title={t("settings.audit.auditLog")} />
        <p className="px-4 text-muted md:px-7">{t("settings.audit.needReadPermission")}</p>
      </>
    );
  }
  const v = verify.data;
  return (
    <>
      <PageHeader path={t("settings.path.audit")} title={t("settings.audit.auditLog")} />
      <div className="flex max-w-[1100px] flex-col gap-6 px-4 pb-10 md:px-7">
        <section className="flex flex-col gap-2">
          <SectionTitle>{t("settings.audit.integrity")}</SectionTitle>
          <p className="m-0 max-w-[680px] text-muted">{t("settings.audit.everyEventContainsThe")}</p>
          <div className="flex flex-wrap items-center gap-3">
            <button className="btn" disabled={verify.isPending} onClick={() => verify.mutate()}>
              {verify.isPending ? t("settings.audit.verifyInProgress") : t("settings.audit.verifyChain")}
            </button>
            {v && (
              <span role="status" className={v.intact ? "font-semibold text-ok" : "font-semibold text-danger"}>
                {v.intact
                  ? t("settings.audit.chainOk", { count: v.entries })
                  : t("settings.audit.chainBroken", { seq: v.broken_seq ?? "" })}
              </span>
            )}
          </div>
          {v?.last_hash && (
            <span className="break-all font-mono text-[11.5px] text-muted">
              {t("settings.audit.lastEvent", { seq: v.last_seq ?? "", hash: v.last_hash })}
            </span>
          )}
          <ErrorNote error={verify.error} />
        </section>

        <form
          onSubmit={submit}
          className="grid grid-cols-1 gap-3 border-b border-hair pb-4 sm:grid-cols-2 lg:grid-cols-3 lg:items-end 2xl:grid-cols-[1.2fr_1.2fr_1.2fr_1fr_1fr_auto]"
        >
          <label className="flex flex-col gap-1.5">
            <span className="label">{t("settings.audit.azione")}</span>
            <Select
              className="field"
              value={draft.action ?? ""}
              onChange={(e) => setDraft({ ...draft, action: e.target.value || undefined })}
            >
              {ACTION_GROUPS.map((a) => (
                <option key={a.v} value={a.v}>
                  {a.label}
                </option>
              ))}
            </Select>
          </label>
          <label className="flex flex-col gap-1.5">
            <span className="label">{t("settings.audit.areaLabel")}</span>
            <OptionSelect
              aria-label={t("settings.audit.areaLabel")}
              className="field"
              value={draft.area ?? ""}
              onChange={(v) => setDraft({ ...draft, area: v || undefined })}
              options={AUDIT_AREAS.map((a) => ({ value: a, label: areaLabel(a) }))}
              noneLabel={t("settings.audit.areaAll")}
            />
          </label>
          <label className="flex flex-col gap-1.5">
            <span className="label">{t("settings.audit.autore")}</span>
            <EntitySelect
              kind="member"
              noneLabel={t("settings.audit.anyone")}
              className="field"
              value={draft.actor ?? ""}
              onChange={(v) => setDraft({ ...draft, actor: v || undefined })}
            />
          </label>
          <label className="flex flex-col gap-1.5">
            <span className="label">{t("settings.common.dal")}</span>
            <input
              className="field"
              type="date"
              value={draft.from ?? ""}
              onChange={(e) => setDraft({ ...draft, from: e.target.value || undefined })}
            />
          </label>
          <label className="flex flex-col gap-1.5">
            <span className="label">{t("settings.common.al")}</span>
            <input
              className="field"
              type="date"
              value={draft.to ?? ""}
              onChange={(e) => setDraft({ ...draft, to: e.target.value || undefined })}
            />
          </label>
          <div className="flex gap-2">
            <button className="btn btn-primary">{t("settings.audit.applyFilter")}</button>
            <button
              type="button"
              className="btn"
              onClick={() => {
                setDraft({});
                setFilter({});
              }}
            >
              {t("settings.common.reset")}
            </button>
          </div>
          {filter.entity_id && (
            <p className="m-0 text-[12.5px] col-span-full">
              <Trans
                k="settings.audit.onlyEntity"
                slots={{ id: <span className="font-mono">{filter.entity_id}</span> }}
              />{" "}
              <button
                type="button"
                className="text-muted underline"
                onClick={() => {
                  const f = { ...filter, entity_id: undefined, entity_type: undefined };
                  setFilter(f);
                }}
              >
                {t("settings.common.drop2")}
              </button>
            </p>
          )}
        </form>

        <div className="flex flex-wrap items-center gap-3">
          <a className="btn no-underline" href={adminApi.auditExportUrl(filter)} download data-testid="esporta-audit">
            {t("settings.audit.esporta")}
          </a>
          <span className="text-[12.5px] text-muted">{t("settings.audit.exportHelp")}</span>
        </div>
        <ErrorNote error={page.error} />
        <ol className="m-0 flex list-none flex-col p-0">
          {items.map((it) => (
            <AuditRow
              key={it.seq}
              it={it}
              restorable={restorable.has(it.seq)}
              entities={entities}
              actor={it.actor_member_id ? actors[it.actor_member_id] : undefined}
              onEntity={() => {
                const f = { ...filter, entity_type: it.entity_type, entity_id: it.entity_id ?? undefined };
                setFilter(f);
              }}
            />
          ))}
          {!page.isPending && items.length === 0 && (
            <li className="py-8 text-muted">{t("settings.audit.noEventWithThese")}</li>
          )}
        </ol>
        {page.hasNextPage && (
          <div>
            <button className="btn" disabled={page.isFetchingNextPage} onClick={() => page.fetchNextPage()}>
              {page.isFetchingNextPage ? t("settings.audit.caricamento") : t("settings.audit.previousEvents")}
            </button>
          </div>
        )}
      </div>
    </>
  );
}

function AuditRow({
  it,
  actor,
  onEntity,
  restorable,
  entities,
}: {
  it: AuditItem;
  actor?: string;
  onEntity: () => void;
  restorable?: boolean;
  entities: AuditEntities;
}) {
  const tn = useTypeNames();
  const t = useT();
  const [open, setOpen] = useState(false);
  const payload = Object.keys(it.payload ?? {}).length > 0;
  return (
    <li className="grid grid-cols-1 gap-x-4 gap-y-0.5 border-b border-hair py-2.5 sm:grid-cols-[150px_minmax(0,1fr)_minmax(0,220px)]">
      <span className="font-mono text-[12px] text-muted tabular">
        <span className="text-fg">#{it.seq}</span> {dateTime(it.at)}
      </span>
      <span className="min-w-0">
        <span className="font-medium">{actionLabel(it.action)}</span>{" "}
        <span className="font-mono text-[11.5px] text-muted">{it.action}</span>
        {restoredNote(it.payload, t) && (
          <span className="block text-[12.5px] text-muted">{restoredNote(it.payload, t)}</span>
        )}
        {it.entity_id && (
          <button
            type="button"
            className="block max-w-full min-w-0 [overflow-wrap:anywhere] text-left font-mono text-[11.5px] text-muted hover:text-accent"
            title={t("settings.audit.showOnlyThisEntity")}
            onClick={onEntity}
          >
            {entityText(it.entity_type, it.entity_id, entities)}
            <span className="text-muted/70"> · {tn.name(it.entity_type, it.entity_type)}</span>
          </button>
        )}
        {payload && (
          <>
            <button
              type="button"
              className="text-[12px] text-muted underline"
              aria-expanded={open}
              onClick={() => setOpen((o) => !o)}
            >
              {open ? t("settings.audit.hideDetails") : t("settings.audit.details")}
            </button>
            {open && (
              <dl
                className="m-0 mt-1 grid grid-cols-[auto_minmax(0,1fr)] gap-x-3 gap-y-0.5 border-l-2 border-hair pl-3 text-[12.5px]"
                data-testid="dettagli-audit"
              >
                {detailLines(it.payload, entities).map((l) => (
                  <div key={l.label} className="contents">
                    <dt className="text-muted">{l.label}</dt>
                    <dd className="m-0 [overflow-wrap:anywhere]">{l.value}</dd>
                  </div>
                ))}
              </dl>
            )}
          </>
        )}
        {restorable && (
          <span className="mt-1 block">
            <RestoreValues seq={it.seq} />
          </span>
        )}
      </span>
      <span className="text-[12.5px] sm:text-right">
        {actor ?? (it.actor_member_id ? t("settings.audit.memberNoLongerPresent") : t("settings.audit.system"))}
        {/* Azione fatta da chi amministra mentre simulava la persona (impersonate.ts): si legge subito chi c'era davvero. */}
        {typeof it.payload?.impersonated_by === "string" && (
          <span className="block text-muted" data-testid="audit-simulata-da">
            {t("impersonate.audit.by", {
              name: entities[it.payload.impersonated_by]?.name ?? t("settings.audit.memberNoLongerPresent"),
            })}
          </span>
        )}
      </span>
    </li>
  );
}
