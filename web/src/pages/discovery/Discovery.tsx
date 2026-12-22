import { useMe } from "../../shell";
import { Loading } from "../../components/ui";
import { Directory } from "./Directory";
import { pageOf } from "./model";
import { Workspace } from "./Workspace";
import "./discovery.css";

export default function Discovery({ id, view, item }: { id?: string; view?: string; item?: string }) {
  const me = useMe().data?.active_tenant;
  if (!me) return <Loading />;
  const session = { tenant: me.tenant_id, member: me.member_id };
  const k = [session.tenant, session.member, id].join(":");
  return id ? (
    <Workspace key={k} {...session} id={id} page={pageOf(view) ?? "home"} item={item} />
  ) : (
    <Directory key={k} {...session} />
  );
}
