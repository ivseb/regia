import type { Certification } from "../../api/releasesApi";

/** La condivisione deve riaprire proprio ciò che si sta leggendo. */
export function certificatePath(path: string, version?: number) {
  return version == null ? path : path + "?version=" + version;
}

type Sample = Pick<Certification, "releases" | "test_totals" | "approvals">;
export function certificateComparison(before: Sample, after: Sample) {
  const different = (a: Sample, b: Sample) => {
    const ids = new Set(b.releases.map((r) => r.id));
    return a.releases.filter((r) => !ids.has(r.id));
  };
  const approvals = (c: Sample) => c.approvals.filter((a) => a.approved_at).length;
  const counts = (c: Sample) => {
    const v = c.test_totals;
    return { executed: v.counted ? v.executed : null, failed: v.counted ? v.failed : null, approvals: approvals(c) };
  };
  const left = counts(before),
    right = counts(after);
  const changes = (["executed", "failed", "approvals"] as const)
    .filter((k) => left[k] !== right[k])
    .map((k) => ({ key: k, before: left[k], after: right[k] }));
  return { added: different(after, before), removed: different(before, after), changes };
}
