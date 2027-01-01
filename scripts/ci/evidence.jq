# La fonte deve essere il push riuscito che ha prodotto questa esatta impronta.
$identity[0] as $build |
select(.head_sha==$sha and .conclusion=="success" and .head_branch=="main" and .event=="push") |
select($build == {version:$version, digest:$digest, commit:$sha}) |
{service:$service, kind:$kind, source:("GitHub Actions / "+.name), reference:.html_url,
 version:$version, source_version:$build.version, digest:$digest, source_digest:$build.digest,
 commit:$sha, source_commit:$build.commit, observed_at:.updated_at, outcome:"passed"}
