import { EntitySelect, Select } from "../../components/select";
import { CabContext, useMeetingApi } from "../../api/cabSessionApi";
import { useContext, useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { api, type BodyInput, type CalendarBy, type GovBody } from "../../api";
import { ErrorNote } from "../../components/ui";
import { useT } from "../../i18n/react";
import { BookableFields, agendaFieldsOf, agendaFieldsInput } from "../agenda/BookableFields";
import { BodyMembership } from "./BodyMembership";

export function BodyForm({ body, onDone }: { body?: GovBody; onDone: (savedId?: string) => void }) {
  const t = useT();
  const qc = useQueryClient();
  const people = useQuery({ queryKey: ["members"], queryFn: api.members });
  const portfolioApi = useMeetingApi();
  const cab = useContext(CabContext);
  const catalog = useQuery({ queryKey: ["bodies", ...(cab ? ["cab"] : [])], queryFn: portfolioApi.bodies }).data;
  const kinds = catalog?.kinds ?? {};
  const [groups, setGroups] = useState<Record<string, boolean>>(() =>
    Object.fromEntries((body?.groups ?? []).map((g) => [g.group_id, g.voting])),
  );
  const [name, setName] = useState(body?.name ?? "");
  // il tipo di un organo nuovo parte vuoto e si sceglie (salvare lo chiede): «Altro organo» è un tipo come gli altri,
  // non il valore che resta quando nessuno ha guardato il campo.
  const [kind, setKind] = useState(body?.kind ?? "");
  const [missing, setMissing] = useState<"name" | "kind" | null>(null);
  const [chair, setChair] = useState(body?.chair_id ?? "");
  const [secretary, setSecretary] = useState(body?.secretary_id ?? "");
  const [quorum, setQuorum] = useState(body?.quorum != null ? String(body.quorum) : "");
  const [inline, setInline] = useState(body?.inline_decision ?? true);
  const [autoAgenda, setAutoAgenda] = useState(body?.auto_agenda ?? false);
  const [sampleSize, setSampleSize] = useState(String(body?.sample_size ?? 0));
  const [ratify, setRatify] = useState(body?.ratify_offsession ?? false);
  const [agenda, setAgenda] = useState(() => agendaFieldsOf(body));
  const [calendarBy, setCalendarBy] = useState<CalendarBy>(body?.calendar_by ?? "members");
  const [members, setMembers] = useState<Record<string, boolean>>(() =>
    Object.fromEntries((body?.members ?? []).map((m) => [m.member_id, m.voting])),
  );
  const save = useMutation({
    mutationFn: () => {
      const input: BodyInput = {
        name,
        kind,
        chair_id: chair,
        secretary_id: secretary,
        quorum: quorum ? Number(quorum) : null,
        inline_decision: inline,
        auto_agenda: autoAgenda,
        sample_size: Number(sampleSize) || 0,
        ratify_offsession: ratify,
        ...agendaFieldsInput(agenda),
        calendar_by: calendarBy,
        members: Object.entries(members).map(([member_id, voting]) => ({ member_id, voting })),
        groups: Object.entries(groups).map(([group_id, voting]) => ({ group_id, voting })),
        // Descrizione e limite si rimandano com'erano: il modulo non li mostra e salvare non deve cancellarli.
        description: body?.description,
        approval_limit_cents: body?.approval_limit_cents,
        archived: body?.archived ?? false,
      };
      return body ? portfolioApi.updateBody(body.id, input) : portfolioApi.createBody(input);
    },
    onSuccess: (saved) => {
      qc.invalidateQueries({ queryKey: ["bodies"] });
      onDone(saved?.id ?? body?.id);
    },
  });
  // Un utente di servizio (la pipeline) non siede in un organo; se c'è già si vede, così si può togliere.
  const list =
    people.data?.items.filter(
      (m) => m.member_type !== "requester" && (!m.service || m.id in members || m.id === chair || m.id === secretary),
    ) ?? [];
  return (
    <form
      className="mt-2 flex flex-col gap-3 border-l-2 border-accent pl-3"
      noValidate
      onSubmit={(e) => {
        e.preventDefault();
        // L'errore sta sotto il campo (non nel fumetto del browser, che compare lontano dal pulsante).
        const manca = !name.trim() ? "name" : !kind ? "kind" : null;
        setMissing(manca);
        if (manca) {
          document.getElementById(manca === "name" ? "organo-nome" : "organo-tipo")?.focus();
          return;
        }
        save.mutate();
      }}
    >
      <div className="grid grid-cols-1 gap-3 md:grid-cols-3">
        <label className="flex flex-col gap-1">
          <span className="label">
            {t("work.governance.body.name")}{" "}
            <span className="font-normal normal-case text-muted">· {t("bodies.form.obbligatorio")}</span>
          </span>
          <input
            id="organo-nome"
            className="field"
            required
            aria-invalid={missing === "name" || undefined}
            aria-describedby={missing === "name" ? "organo-nome-err" : undefined}
            value={name}
            onChange={(e) => (setName(e.target.value), setMissing(null))}
          />
          {missing === "name" && (
            <span id="organo-nome-err" role="alert" className="text-[12.5px] text-danger">
              {t("bodies.form.nameMissing")}
            </span>
          )}
        </label>
        <label className="flex flex-col gap-1">
          <span className="label">
            {t("work.governance.body.type")}{" "}
            <span className="font-normal normal-case text-muted">· {t("bodies.form.obbligatorio")}</span>
          </span>
          <Select
            id="organo-tipo"
            className="field"
            value={kind}
            aria-invalid={missing === "kind" || undefined}
            aria-describedby={missing === "kind" ? "organo-tipo-err" : undefined}
            onChange={(e) => (setKind(e.target.value), setMissing(null))}
          >
            <option value="">{t("bodies.form.typeChoose")}</option>
            {Object.entries(kinds).map(([k, v]) => (
              <option key={k} value={k}>
                {v}
              </option>
            ))}
            {kind && !kinds[kind] && <option value={kind}>{kind}</option>}
          </Select>
          {missing === "kind" && (
            <span id="organo-tipo-err" role="alert" className="text-[12.5px] text-danger">
              {t("bodies.form.typeMissing")}
            </span>
          )}
        </label>
        <label className="flex flex-col gap-1">
          <span className="label">{t("work.governance.body.quorum")}</span>
          <input
            className="field tabular"
            inputMode="numeric"
            value={quorum}
            onChange={(e) => setQuorum(e.target.value)}
          />
        </label>
        <label className="flex flex-col gap-1">
          <span className="label">{t("work.governance.chair")}</span>
          <EntitySelect
            id="organo-presidente"
            kind="member"
            filter={(o) => !o.requester}
            noneLabel={t("bodies.form.assignLater")}
            className="field"
            value={chair}
            onChange={setChair}
          />
        </label>
        <label className="flex flex-col gap-1">
          <span className="label">{t("work.governance.secretary")}</span>
          <EntitySelect
            kind="member"
            filter={(o) => !o.requester}
            noneLabel="—"
            className="field"
            value={secretary}
            onChange={(v) => setSecretary(v)}
          />
        </label>
      </div>
      <label className="flex items-start gap-2">
        <input type="checkbox" className="mt-1" checked={inline} onChange={(e) => setInline(e.target.checked)} />
        <span className="flex flex-col">
          <span>{t("work.governance.body.inline")}</span>
          <span className="text-[12.5px] text-muted">{t("work.governance.body.inlineHint")}</span>
        </span>
      </label>
      <label className="flex items-start gap-2">
        <input
          type="checkbox"
          className="mt-1"
          checked={autoAgenda}
          onChange={(e) => setAutoAgenda(e.target.checked)}
          data-testid="ordine-automatico"
        />
        <span className="flex flex-col">
          <span>{t("cab.organo.automatico")}</span>
          <span className="text-[12.5px] text-muted">{t("cab.organo.automaticHelp")}</span>
        </span>
      </label>
      {autoAgenda && (
        <label className="flex max-w-xs flex-col gap-1">
          <span className="label">{t("cab.organo.campione")}</span>
          <input
            type="number"
            min={0}
            max={50}
            className="field w-24 font-mono"
            value={sampleSize}
            onChange={(e) => setSampleSize(e.target.value)}
          />
          <span className="text-[12.5px] text-muted">{t("cab.organo.sampleHelp")}</span>
        </label>
      )}
      <label className="flex items-start gap-2">
        <input
          type="checkbox"
          className="mt-1"
          checked={ratify}
          onChange={(e) => setRatify(e.target.checked)}
          data-testid="organo-ratifica"
        />
        <span className="flex flex-col">
          <span>{t("waivers.ratifica.setting")}</span>
          <span className="text-[12.5px] text-muted">{t("waivers.ratifica.settingHint")}</span>
        </span>
      </label>
      <BookableFields value={agenda} onChange={setAgenda} />
      <label className="flex max-w-md flex-col gap-1">
        <span className="label">{t("bodies.cal.by")}</span>
        <Select
          className="field"
          value={calendarBy}
          onChange={(e) => setCalendarBy(e.target.value as CalendarBy)}
          data-testid="organo-calendario"
        >
          <option value="members">{t("bodies.cal.byMembers")}</option>
          <option value="officers">{t("bodies.cal.byOfficers")}</option>
        </Select>
        <span className="text-[12.5px] text-muted">{t("bodies.cal.byHelp")}</span>
      </label>
      <BodyMembership
        list={list}
        chair={chair}
        members={members}
        setMembers={setMembers}
        catalog={catalog}
        groups={groups}
        setGroups={setGroups}
      />
      {body && body.effective.some((m) => m.via_group) && (
        <p className="m-0 text-[12.5px] text-muted">
          {t("work.governance.body.sitting", {
            count: body.effective.length,
            viaGroup: body.effective.filter((m) => m.via_group).length,
          })}
        </p>
      )}
      <div className="flex gap-2">
        <button className="btn btn-primary" disabled={save.isPending}>
          {body ? t("work.governance.body.save") : t("work.governance.body.create")}
        </button>
        <button type="button" className="btn" onClick={() => onDone()}>
          {t("work.governance.cancel")}
        </button>
      </div>
      <ErrorNote error={save.error} />
    </form>
  );
}
