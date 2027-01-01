import { Select } from "../../components/select";
import { CabContext, useMeetingApi } from "../../api/cabSessionApi";
import { useContext, useState, type FormEvent } from "react";
import { useNavigate } from "@tanstack/react-router";
import { useQueryClient } from "@tanstack/react-query";
import type { GovBody } from "../../api";
import { useMe } from "../../shell";
import { ErrorNote, useSingleSubmission } from "../../components/ui";
import { useT } from "../../i18n/react";

export function NewMeeting({ bodies, onDone }: { bodies: GovBody[]; onDone: () => void }) {
  const t = useT();
  const nav = useNavigate();
  const portfolioApi = useMeetingApi();
  const cab = useContext(CabContext);
  const qc = useQueryClient();
  // L'organo di cui la persona è segretario (o presidente), non il primo dell'elenco.
  const meId = useMe().data?.active_tenant?.member_id;
  const mine =
    (meId && (bodies.find((b) => b.secretary_id === meId) ?? bodies.find((b) => b.chair_id === meId))) || bodies[0];
  const [body, setBody] = useState(mine?.id ?? "");
  const [title, setTitle] = useState("");
  const [when, setWhen] = useState("");
  const [location, setLocation] = useState("");
  const [link, setLink] = useState("");
  const [propose, setPropose] = useState(true);
  const create = useSingleSubmission({
    mutationFn: () =>
      portfolioApi.createMeeting({
        body_id: body,
        title,
        scheduled_at: new Date(when).toISOString(),
        location,
        link,
        propose,
      }),
    onSuccess: (m) => {
      qc.invalidateQueries({ queryKey: ["meetings"] });
      qc.invalidateQueries({ queryKey: ["bodies"] });
      onDone();
      nav({ to: cab ? "/change/cab/meetings/$id" : "/governance/meetings/$id", params: { id: m.id } });
    },
  });
  const sel = bodies.find((b) => b.id === body);
  return (
    <form
      className="grid grid-cols-1 gap-3 border-l-2 border-accent pl-3 md:grid-cols-2"
      onSubmit={(e: FormEvent) => {
        e.preventDefault();
        create.mutate();
      }}
    >
      <label className="flex flex-col gap-1">
        <span className="label">{t("work.governance.form.body")}</span>
        <Select className="field" value={body} onChange={(e) => setBody(e.target.value)}>
          {bodies.map((b) => (
            <option key={b.id} value={b.id}>
              {b.name}
            </option>
          ))}
        </Select>
      </label>
      <label className="flex flex-col gap-1">
        <span className="label">{t("work.governance.form.when")}</span>
        <input
          className="field"
          type="datetime-local"
          required
          value={when}
          onChange={(e) => setWhen(e.target.value)}
        />
      </label>
      <label className="flex flex-col gap-1">
        <span className="label">{t("work.governance.form.title")}</span>
        <input
          className="field"
          placeholder={sel ? t("work.governance.form.titlePh", { name: sel.name }) : ""}
          value={title}
          onChange={(e) => setTitle(e.target.value)}
        />
      </label>
      <label className="flex flex-col gap-1">
        <span className="label">{t("work.governance.form.location")}</span>
        <input className="field" value={location} onChange={(e) => setLocation(e.target.value)} />
      </label>
      <label className="flex flex-col gap-1">
        <span className="label">{t("work.governance.form.link")}</span>
        <input
          className="field"
          type="url"
          placeholder="https://"
          value={link}
          onChange={(e) => setLink(e.target.value)}
        />
      </label>
      <label className="flex items-center gap-2 self-end pb-2">
        <input type="checkbox" checked={propose} onChange={(e) => setPropose(e.target.checked)} />
        {sel && sel.pending > 0
          ? t("work.governance.form.proposePending", { count: sel.pending })
          : t("work.governance.form.propose")}
      </label>
      <div className="flex gap-2 md:col-span-2">
        <button className="btn btn-primary" disabled={create.isPending || !body || !when}>
          {t("work.governance.form.schedule")}
        </button>
      </div>
      <div className="md:col-span-2">
        <ErrorNote error={create.error} />
      </div>
    </form>
  );
}
