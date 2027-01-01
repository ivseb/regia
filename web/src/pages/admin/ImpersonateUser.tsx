// Simulare un utente (docs/impersonate-user.md, web/src/pages/admin/impersonate.ts): la finestra in cui chi amministra sceglie
// la persona leggendo chi è per Regia (profili, ruoli, gruppi, team, organi), e la barra che resta in
// basso per tutta la simulazione: dice nei panni di chi si è, fa cambiare persona e fa tornare se stessi.
import { useEffect, useMemo, useState } from "react";
import { useMutation, useQuery } from "@tanstack/react-query";
import type { Me } from "../../api";
import { todoApi } from "../../api/todoApi";
import { simulateApi, type SimulatePerson } from "../../api/impersonationApi";
import { closeSimulate, openSimulate, useSimulateOpen } from "./impersonate";
import { Avatar } from "../../components/moduleIcon";
import { Select } from "../../components/select";
import { ago, ErrorNote, Loading } from "../../components/ui";
import { useT } from "../../i18n/react";
import { tr } from "../../i18n/core";
import type { Key } from "../../i18n/core";
import { bodyNameKey, profileNameKey } from "../todo/TodoRole";
import { useExplain } from "../../components/tidy";

type Body = { name: string; role: "chair" | "secretary" | "member" };

/**
 * I profili della persona in parole («Project manager, Team»). Chi siede in un organo ha il nome
 * dell'organo e il suo posto («Segretario di «Comitato investimenti»»), come in «Da fare».
 */
function profileNames(profiles: string[], bodies: Body[]): string[] {
  return profiles.flatMap((p) => {
    if (p === "committee") return bodies.map((b) => tr(bodyNameKey(b.role), { body: b.name }));
    const k = profileNameKey(p);
    return k ? [tr(k)] : [];
  });
}

/** Il nome di un profilo senza la persona, per il filtro («Organi» per chi siede in un organo). */
function profileLabel(profile: string): string | null {
  if (profile === "committee") return tr("impersonate.card.bodies");
  const k = profileNameKey(profile);
  return k ? tr(k) : null;
}

function typeLabel(type: string): string {
  const known = ["standard", "requester", "service", "supplier"];
  return known.includes(type) ? tr(`impersonate.type.${type}` as Key) : type;
}

/** Una riga di ciò che la persona è: i profili, o il tipo di accesso per chi non ne ha. */
function summary(p: SimulatePerson): string {
  const names = profileNames(p.profiles, p.bodies);
  if (p.supplier) return tr("impersonate.summary.supplier", { supplier: p.supplier });
  return names.length > 0 ? names.join(", ") : typeLabel(p.member_type);
}

/** Dopo aver cambiato persona si riparte dall'inizio, con una pagina pulita: niente dati dell'altra in memoria. */
function restart() {
  window.location.assign("/");
}

/** La finestra e la barra: montate una volta sola, sopra qualunque guscio (interno, portale, fornitore). */
export function SimulateLayer({ me }: { me: Me }) {
  const open = useSimulateOpen();
  return (
    <>
      {me.impersonated_by && <SimulateBar me={me} />}
      {open && !me.impersonated_by?.read_only && <SimulateDialog preselect={open.member} />}
    </>
  );
}

function SimulateBar({ me }: { me: Me }) {
  const t = useT();
  const by = me.impersonated_by!;
  // Chi è la persona per Regia: la stessa lettura di «Da fare» (un fornitore non la può fare: resta il tipo).
  const profilo = useQuery({
    queryKey: ["me", "profilo"],
    queryFn: todoApi.profile,
    enabled: !!me.active_tenant,
    staleTime: 5 * 60_000,
    retry: false,
  });
  const names = profileNames(profilo.data?.profiles ?? [], profilo.data?.bodies ?? []);
  const what = names.length > 0 ? names.slice(0, 3).join(", ") : typeLabel(me.active_tenant?.member_type ?? "standard");
  const stop = useMutation({ mutationFn: simulateApi.stop, onSuccess: restart });
  // La barra è fissa in basso: la pagina lascia lo spazio, così l'ultima riga non resta coperta.
  useEffect(() => {
    document.documentElement.dataset.simula = "on";
    if (by.read_only) document.documentElement.dataset.preview = "on";
    return () => {
      delete document.documentElement.dataset.simula;
      delete document.documentElement.dataset.preview;
    };
  }, [by.read_only]);
  return (
    <div
      role="region"
      aria-label={t("impersonate.bar.label")}
      data-testid="simula-barra"
      className="fixed inset-x-0 bottom-0 z-50 flex flex-wrap items-center gap-x-3 gap-y-1.5 border-t-2 border-flag bg-bg px-4 py-2 md:inset-x-auto md:bottom-3 md:left-1/2 md:max-w-[min(820px,calc(100vw-2rem))] md:-translate-x-1/2 md:flex-nowrap md:border-2 md:shadow-[4px_4px_0_var(--rule)]"
    >
      {/* Sul telefono due righe: chi si sta simulando, poi i due comandi larghi quanto lo schermo. */}
      <span className="flex w-full min-w-0 items-center gap-2.5 md:w-auto">
        <Avatar name={me.display_name} className="size-7 text-[11px]" />
        <span className="min-w-0 flex-1 text-[13px] leading-tight md:flex-none">
          <strong className="block text-[12px]" data-testid="simula-modalita">
            {by.read_only ? t("impersonate.preview") : t("impersonate.operational")}
          </strong>
          <span className="text-muted">{t("impersonate.bar.as")}</span>{" "}
          <strong className="[overflow-wrap:anywhere]">{me.display_name}</strong>
          <span className="block truncate text-[12px] text-muted md:max-w-[340px]" data-testid="simula-barra-profili">
            {what}
          </span>
        </span>
      </span>
      <span className="flex w-full shrink-0 items-center gap-1.5 md:w-auto">
        {!by.read_only && (
          <button
            type="button"
            className="btn flex-1 justify-center py-1 md:flex-none"
            aria-haspopup="dialog"
            data-testid="simula-cambia"
            onClick={() => openSimulate()}
          >
            {t("impersonate.bar.change")}
          </button>
        )}
        <button
          type="button"
          className="btn btn-primary flex-1 justify-center py-1 md:flex-none"
          disabled={stop.isPending}
          data-testid="simula-torna"
          onClick={() => stop.mutate()}
        >
          {t("impersonate.bar.back", { name: by.display_name.split(/\s+/)[0] || by.display_name })}
        </button>
      </span>
      {stop.error && (
        <span className="basis-full">
          <ErrorNote error={stop.error} />
        </span>
      )}
    </div>
  );
}

function SimulateDialog({ preselect }: { preselect?: string }) {
  const t = useT();
  const people = useQuery({ queryKey: ["simula", "people"], queryFn: simulateApi.people, staleTime: 30_000 });
  const [query, setQuery] = useState("");
  const [profile, setProfile] = useState("");
  const [picked, setPicked] = useState<string | undefined>(preselect);
  const start = useMutation({ mutationFn: simulateApi.start, onSuccess: restart });
  // La spiegazione sta dietro il «?» accanto al titolo, come nelle pagine (tidy.tsx).
  const explain = useExplain("simula", t("impersonate.intro"), t("impersonate.title"));
  useEffect(() => {
    const onKey = (e: KeyboardEvent) => e.key === "Escape" && closeSimulate();
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, []);

  const items = useMemo(() => people.data?.items ?? [], [people.data]);
  // I profili presenti tra le persone, per il filtro: «fammi vedere chi è della sicurezza».
  const profiles = useMemo(() => {
    const seen = new Map<string, string>();
    for (const p of items)
      for (const k of p.profiles) if (!seen.has(k) && profileLabel(k)) seen.set(k, profileLabel(k)!);
    return [...seen.entries()].sort((a, b) => a[1].localeCompare(b[1]));
  }, [items]);
  const shown = useMemo(() => {
    const words = query.toLowerCase().split(/\s+/).filter(Boolean);
    return items.filter((p) => {
      if (profile && !p.profiles.includes(profile)) return false;
      if (words.length === 0) return true;
      const hay = [
        p.display_name,
        p.email,
        summary(p),
        p.supplier ?? "",
        ...p.roles.map((r) => r.name),
        ...p.groups,
        ...p.teams,
        ...p.bodies.map((b) => b.name),
        ...p.units.map((u) => u.name),
      ]
        .join(" ")
        .toLowerCase();
      return words.every((w) => hay.includes(w));
    });
  }, [items, query, profile]);
  const selected =
    shown.find((p) => p.member_id === picked) ??
    (window.matchMedia("(min-width: 768px)").matches ? shown[0] : undefined);

  return (
    <div
      className="fixed inset-0 z-[70] flex items-end justify-center bg-fg/30 md:items-center"
      onMouseDown={(e) => e.target === e.currentTarget && closeSimulate()}
    >
      <div
        role="dialog"
        aria-modal="true"
        aria-label={t("impersonate.title")}
        data-testid="simula-finestra"
        className="flex max-h-[90dvh] w-full flex-col gap-3 border-t-2 border-rule bg-bg p-4 md:h-[620px] md:w-[900px] md:max-w-[calc(100vw-2rem)] md:border-2"
      >
        <div className="flex items-baseline justify-between gap-3">
          <span className="flex items-center gap-2">
            <h2 className="m-0 text-[17px] font-bold">{t("impersonate.title")}</h2>
            {explain.bottone}
          </span>
          <button type="button" className="text-[12px] text-muted underline hover:text-fg" onClick={closeSimulate}>
            {t("common.close")}
          </button>
        </div>
        {explain.testo}
        <div className="flex flex-wrap gap-2">
          <input
            type="search"
            autoFocus
            className="field min-w-0 flex-1 basis-56"
            placeholder={t("impersonate.search")}
            aria-label={t("impersonate.search")}
            value={query}
            onChange={(e) => setQuery(e.target.value)}
          />
          {profiles.length > 1 && (
            <Select
              aria-label={t("impersonate.filter.label")}
              className="field basis-52"
              value={profile}
              onChange={(e) => setProfile(e.target.value)}
            >
              <option value="">{t("impersonate.filter.all")}</option>
              {profiles.map(([k, name]) => (
                <option key={k} value={k}>
                  {name}
                </option>
              ))}
            </Select>
          )}
        </div>
        {people.isPending ? (
          <Loading rows={5} />
        ) : people.error ? (
          <ErrorNote error={people.error} />
        ) : items.length === 0 ? (
          <p className="m-0 text-[13.5px]">{t("impersonate.none")}</p>
        ) : (
          <div className="flex min-h-0 flex-1 flex-col gap-4 md:flex-row">
            <ul
              className="m-0 flex min-h-0 list-none flex-col overflow-y-auto p-0 md:w-[330px] md:shrink-0 md:border-r md:border-hair md:pr-3"
              aria-label={t("impersonate.list")}
            >
              {shown.length === 0 && <li className="py-2 text-[13.5px] text-muted">{t("impersonate.empty")}</li>}
              {shown.map((p) => {
                const on = selected?.member_id === p.member_id;
                return (
                  <li key={p.member_id} className="border-b border-hair last:border-b-0">
                    <button
                      type="button"
                      aria-pressed={on}
                      data-testid="simula-persona"
                      className={`flex min-h-11 w-full items-center gap-2.5 px-2 py-2 text-left hover:bg-sel ${on ? "bg-sel" : ""}`}
                      onClick={() =>
                        setPicked(on && !window.matchMedia("(min-width: 768px)").matches ? undefined : p.member_id)
                      }
                    >
                      <Avatar name={p.display_name} className="size-7 text-[11px]" />
                      <span className="flex min-w-0 flex-1 flex-col">
                        <span className="font-semibold [overflow-wrap:anywhere]">
                          {p.display_name}
                          {p.current && (
                            <span className="ml-1.5 text-[12px] font-normal text-muted">
                              · {t("impersonate.current.short")}
                            </span>
                          )}
                        </span>
                        <span className="truncate text-[12.5px] text-muted">{summary(p)}</span>
                      </span>
                    </button>
                    {/* Sul telefono la scheda si apre sotto la riga scelta. */}
                    {on && (
                      <div className="px-2 pb-3 md:hidden">
                        <PersonCard p={p} start={start} />
                      </div>
                    )}
                  </li>
                );
              })}
            </ul>
            <div className="hidden min-h-0 min-w-0 flex-1 overflow-y-auto md:block">
              {selected && <PersonCard p={selected} start={start} />}
            </div>
          </div>
        )}
        {start.error && <ErrorNote error={start.error} />}
      </div>
    </div>
  );
}

/** Una riga della scheda: l'etichetta e i valori. Senza valori non c'è. */
function Row({ label, children }: { label: string; children: React.ReactNode }) {
  return (
    <div className="grid grid-cols-1 gap-x-3 gap-y-0.5 border-t border-hair py-2 sm:grid-cols-[150px_minmax(0,1fr)]">
      <dt className="text-[12.5px] text-muted">{label}</dt>
      <dd className="m-0 text-[13.5px] [overflow-wrap:anywhere]">{children}</dd>
    </div>
  );
}

function PersonCard({
  p,
  start,
}: {
  p: SimulatePerson;
  start: { mutate: (input: { member_id: string; read_only: boolean }) => void; isPending: boolean };
}) {
  const t = useT();
  const names = profileNames(p.profiles, p.bodies);
  return (
    <div className="flex flex-col gap-3" data-testid="simula-scheda">
      <div className="flex flex-col gap-0.5">
        <span className="hidden text-[16px] font-bold [overflow-wrap:anywhere] md:block">{p.display_name}</span>
        <span className="text-[13px] [overflow-wrap:anywhere] text-muted">
          {p.email} · {typeLabel(p.member_type)}
        </span>
        <span className="text-[12.5px] text-muted">
          {p.last_login_at
            ? t("impersonate.card.lastLogin", { when: ago(p.last_login_at) })
            : t("impersonate.card.neverLogin")}
        </span>
      </div>
      <div>
        {!p.current && (
          <button
            type="button"
            className="btn btn-primary touch-44"
            disabled={start.isPending}
            data-testid="simula-anteprima"
            onClick={() => start.mutate({ member_id: p.member_id, read_only: true })}
          >
            {t("impersonate.preview")}
          </button>
        )}
        {!p.current && <p className="my-2 text-[12.5px] text-muted">{t("impersonate.warning")}</p>}
        <button
          type="button"
          className="btn touch-44"
          disabled={start.isPending || p.current}
          data-testid="simula-entra"
          onClick={() => start.mutate({ member_id: p.member_id, read_only: false })}
        >
          {p.current ? t("impersonate.current") : t("impersonate.enter", { name: p.display_name })}
        </button>
        {p.admin && !p.current && <p className="m-0 mt-1.5 text-[12.5px] text-muted">{t("impersonate.card.admin")}</p>}
      </div>
      <dl className="m-0 border-b border-hair">
        <Row label={t("impersonate.card.profiles")}>
          {names.length > 0 ? (
            <strong data-testid="simula-profili">{names.join(", ")}</strong>
          ) : (
            <span className="text-muted">{t("impersonate.card.noProfiles")}</span>
          )}
        </Row>
        {p.supplier && <Row label={t("impersonate.card.supplier")}>{p.supplier}</Row>}
        {p.roles.length > 0 && (
          <Row label={t("impersonate.card.roles")}>
            <ul className="m-0 list-none p-0">
              {p.roles.map((r, i) => (
                <li key={`${r.name}-${r.via_group ?? ""}-${i}`}>
                  {r.name}
                  {r.via_group && (
                    <span className="text-muted"> · {t("impersonate.card.viaGroup", { group: r.via_group })}</span>
                  )}
                </li>
              ))}
            </ul>
          </Row>
        )}
        {p.object_roles.length > 0 && (
          <Row label={t("impersonate.card.objectRoles")}>
            <ul className="m-0 list-none p-0">
              {p.object_roles.map((r) => (
                <li key={r.key}>
                  {r.name} <span className="text-muted">· {t("impersonate.card.elements", { count: r.elements })}</span>
                </li>
              ))}
            </ul>
          </Row>
        )}
        {p.teams.length > 0 && <Row label={t("impersonate.card.teams")}>{p.teams.join(", ")}</Row>}
        {p.groups.length > 0 && <Row label={t("impersonate.card.groups")}>{p.groups.join(", ")}</Row>}
        {p.bodies.length > 0 && (
          <Row label={t("impersonate.card.bodies")}>
            <ul className="m-0 list-none p-0">
              {p.bodies.map((b) => (
                <li key={b.id}>
                  {b.name} <span className="text-muted">· {t(`impersonate.body.${b.role}` as const)}</span>
                </li>
              ))}
            </ul>
          </Row>
        )}
        {p.units.length > 0 && (
          <Row label={t("impersonate.card.units")}>
            <ul className="m-0 list-none p-0">
              {p.units.map((u) => (
                <li key={u.name}>
                  {u.name}
                  {u.role !== "member" && (
                    <span className="text-muted"> · {t(`impersonate.unit.${u.role}` as const)}</span>
                  )}
                </li>
              ))}
            </ul>
          </Row>
        )}
      </dl>
    </div>
  );
}
