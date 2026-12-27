-- name: UnitReach :many
-- Che cosa può fare la persona e in quali unità, una riga «unità permesso» per coppia.
with recursive t(id, sub, perms) as (
  select g.unit_id, g.include_sub, g.permissions from unit_grants(sqlc.arg(member_id)::uuid) g
  union
  select u.id, true, t.perms from org_units u join t on u.parent_id = t.id where t.sub and not u.archived)
select distinct (t.id::text || ' ' || p)::text as reach from t, unnest(t.perms) p;

-- name: NewUnitReach :many
-- Come UnitReach, sulle sole unità che c'erano già: una nuova è vuota e guidarla non apre niente.
with recursive t(id, sub, perms) as (
  select g.unit_id, g.include_sub, g.permissions from unit_grants(sqlc.arg(member_id)::uuid) g
  union
  select u.id, true, t.perms from org_units u join t on u.parent_id = t.id where t.sub and not u.archived)
select distinct (t.id::text || ' ' || p)::text as reach from t, unnest(t.perms) p where t.id = any(sqlc.arg(units)::uuid[]);

-- name: AllUnitIDs :many
select id::text from org_units;
