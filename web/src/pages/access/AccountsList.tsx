// I conti di un'applicazione: ricerca, stato, segnali e ordine li applica il server, una pagina alla volta.
import type { AccountsView } from "../../api/accessApi";
import { Tag } from "../../components/adminUi";
import { Pages } from "../../components/Pages";
import { Select } from "../../components/select";
import { SortPicker } from "../../components/sorting";
import { SectionTitle } from "../../components/ui";
import { fmtDate, fmtDateTime } from "../../i18n/format";
import { useT } from "../../i18n/react";
import { useAddressText } from "../../lib/useAddressText";
import { ACCOUNT_SIGNALS, type AccountsSearch } from "../../routeSearch";
import { countsText } from "./accountCounts";

export const ACCOUNTS_PAGE = 50;

type Props = {
  data: AccountsView;
  search: AccountsSearch;
  onSearch: (next: AccountsSearch) => void;
  busy: boolean;
};

export function AccountsList({ data, search, onSearch, busy }: Props) {
  const t = useT();
  const page = (search.page ?? 1) - 1;
  const narrowed = !!(search.q || search.signal);
  return (
    <section className="flex flex-col gap-3" aria-label={t("access.accounts.title")}>
      <SectionTitle
        aside={
          <span className="tabular text-[12.5px] text-muted" role="status">
            {t("access.accounts.count", { count: data.total })}
          </span>
        }
      >
        {t("access.accounts.title")}
      </SectionTitle>
      <AccountFilters search={search} onSearch={onSearch} />
      <Pages
        page={page}
        size={ACCOUNTS_PAGE}
        total={data.total}
        more={(page + 1) * ACCOUNTS_PAGE < data.total}
        busy={busy}
        change={(p) => onSearch({ ...search, page: p ? p + 1 : undefined })}
      />
      {data.accounts.length === 0 && (
        <p className="m-0 text-muted">
          {t(narrowed ? "access.accounts.none_filtered" : `access.accounts.empty.${search.status ?? "active"}`)}
        </p>
      )}
      <ul className="m-0 flex list-none flex-col p-0">
        {data.accounts.map((a) => (
          <li
            key={a.id}
            className="grid grid-cols-1 gap-x-3 gap-y-1 border-b border-hair py-2 md:grid-cols-[minmax(0,1fr)_minmax(0,1fr)_10rem]"
          >
            <span className="min-w-0">
              <span className="font-medium">{a.name || a.account}</span>{" "}
              <span className="font-mono text-[11.5px] text-muted">{a.account}</span>
              <span className="block text-[12px] break-all text-muted">{a.email}</span>
            </span>
            <span className="flex flex-wrap items-start gap-1 text-[12px]">
              {a.roles.map((r) => (
                <Tag key={r} tone="muted">
                  {r}
                </Tag>
              ))}
              {a.privileged && <Tag tone="flag">{t("access.hint.privileged")}</Tag>}
              {a.member_status === "suspended" && <Tag tone="danger">{t("access.hint.memberSuspended")}</Tag>}
              {a.member_status === "none" && <Tag tone="flag">{t("access.hint.unmatched")}</Tag>}
              {a.dormant && <Tag tone="muted">{t("access.hint.dormant")}</Tag>}
              {a.revocations_requested > 0 && <Tag tone="flag">{t("access.accounts.requested")}</Tag>}
            </span>
            <span className="text-[12px] text-muted">
              {a.status === "removed" && a.removed_at
                ? t("access.accounts.removedOn", { date: fmtDate(a.removed_at) })
                : a.last_login_at
                  ? t("access.hint.lastLogin", { date: fmtDate(a.last_login_at) })
                  : t("access.accounts.seenSince", { date: fmtDate(a.first_seen_at) })}
              {a.member && <span className="block">{t("access.accounts.member", { name: a.member.name })}</span>}
            </span>
          </li>
        ))}
      </ul>
      {data.imports.length > 0 && (
        <>
          <SectionTitle>{t("access.accounts.imports")}</SectionTitle>
          <ul className="m-0 flex list-none flex-col p-0 text-[12.5px]">
            {data.imports.map((im) => (
              <li key={im.id} className="border-b border-hair py-1.5">
                {fmtDateTime(im.created_at)} · {t(`access.accounts.source.${im.source}`)} ·{" "}
                {t(`access.accounts.mode.${im.mode}`)}
                {im.actor && ` · ${im.actor.name}`}
                <span className="block text-muted">{countsText(t, im.counts)}</span>
              </li>
            ))}
          </ul>
        </>
      )}
    </section>
  );
}

function AccountFilters({ search, onSearch }: Pick<Props, "search" | "onSearch">) {
  const t = useT();
  // Ogni cambio di filtro riparte dalla prima pagina.
  const set = (part: AccountsSearch) => onSearch({ ...search, page: undefined, ...part });
  const [text, setText] = useAddressText(search.q ?? "", (q) => set({ q: q || undefined }));
  const second = search.status === "removed" ? "removed" : "last_login";
  return (
    <div className="flex flex-wrap items-end gap-3">
      <label className="flex min-w-0 flex-[1_1_220px] flex-col gap-1">
        <span className="label">{t("access.accounts.searchLabel")}</span>
        <input
          type="search"
          className="field"
          value={text}
          placeholder={t("access.accounts.search")}
          onChange={(e) => setText(e.target.value)}
        />
      </label>
      <label className="flex flex-col gap-1">
        <span className="label">{t("access.accounts.status")}</span>
        <Select
          className="field w-32"
          value={search.status ?? "active"}
          // Un conto attivo non ha la data di rimozione, di uno rimosso si legge solo quella: l'ordine per data non resta.
          onChange={(e) =>
            set({
              status: e.target.value === "active" ? undefined : (e.target.value as AccountsSearch["status"]),
              sort: search.sort?.endsWith("name") ? search.sort : undefined,
            })
          }
        >
          <option value="active">{t("access.accounts.active")}</option>
          <option value="removed">{t("access.accounts.removed")}</option>
          <option value="all">{t("access.accounts.all")}</option>
        </Select>
      </label>
      <label className="flex min-w-0 flex-col gap-1">
        <span className="label">{t("access.accounts.signal")}</span>
        <Select
          className="field w-56 max-w-full"
          value={search.signal ?? ""}
          onChange={(e) => set({ signal: (e.target.value || undefined) as AccountsSearch["signal"] })}
        >
          <option value="">{t("access.accounts.signalAny")}</option>
          {ACCOUNT_SIGNALS.map((s) => (
            <option key={s} value={s}>
              {t(`access.accounts.signal.${s}`)}
            </option>
          ))}
        </Select>
      </label>
      <SortPicker
        sort={search.sort}
        onSort={(sort) => set({ sort })}
        options={[
          { field: "name", label: t("access.accounts.sort.name") },
          { field: second, label: t(`access.accounts.sort.${second}`) },
        ]}
      />
      {(text || search.signal) && (
        <button
          type="button"
          className="touch-44 pb-2 font-semibold text-accent underline"
          onClick={() => {
            setText("");
            set({ q: undefined, signal: undefined });
          }}
        >
          {t("access.accounts.clear")}
        </button>
      )}
    </div>
  );
}
