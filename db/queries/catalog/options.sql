-- name: ListOptionGroups :many
-- UC-10: the store's groups in display order; archived ones only when asked.
SELECT * FROM option_groups
WHERE household_id = @household_id AND store_id = @store_id
  AND (@with_archived::boolean OR status = 'ACTIVE')
ORDER BY sort_order, id;

-- name: GetOptionGroupForUpdate :one
SELECT * FROM option_groups
WHERE household_id = @household_id AND store_id = @store_id AND id = @id
FOR UPDATE;

-- name: GetOptionGroup :one
SELECT * FROM option_groups
WHERE household_id = @household_id AND store_id = @store_id AND id = @id;

-- name: SetOptionGroupOrder :execrows
-- Sets sort_order to each id's position in ids (0-based).
UPDATE option_groups g SET sort_order = o.pos - 1
FROM unnest(@ids::uuid[]) WITH ORDINALITY AS o(id, pos)
WHERE g.household_id = @household_id AND g.store_id = @store_id AND g.id = o.id;

-- name: NextOptionGroupSortOrder :one
SELECT coalesce(max(sort_order) + 1, 0)::int FROM option_groups
WHERE household_id = @household_id AND store_id = @store_id;

-- name: InsertOptionGroup :exec
INSERT INTO option_groups (id, household_id, store_id, name, selection, required, max_select, sort_order, created_at)
VALUES (@id, @household_id, @store_id, @name, @selection, @required, sqlc.narg(max_select), @sort_order, @created_at);

-- name: UpdateOptionGroup :execrows
UPDATE option_groups SET name = @name, selection = @selection, required = @required,
    max_select = sqlc.narg(max_select), sort_order = @sort_order, status = @status
WHERE household_id = @household_id AND store_id = @store_id AND id = @id;

-- name: DeleteOptionGroup :execrows
-- Only a group never ordered goes; its options and links go with it.
DELETE FROM option_groups
WHERE household_id = @household_id AND store_id = @store_id AND id = @id AND NOT used;

-- name: ListOptions :many
-- The options of some groups, in display order.
SELECT * FROM options
WHERE household_id = @household_id AND store_id = @store_id AND group_id = ANY(@group_ids::uuid[])
  AND (@with_archived::boolean OR status = 'ACTIVE')
ORDER BY group_id, sort_order, id;

-- name: InsertOption :exec
INSERT INTO options (id, household_id, store_id, group_id, name, price_delta, sort_order)
VALUES (@id, @household_id, @store_id, @group_id, @name, @price_delta, @sort_order);

-- name: ArchiveGroupOptions :exec
-- Saving a group first takes all its options out of the unique name index,
-- so that two options may swap names; each is then written as it ends up.
UPDATE options SET status = 'ARCHIVED'
WHERE household_id = @household_id AND store_id = @store_id AND group_id = @group_id;

-- name: UpdateOption :execrows
UPDATE options SET name = @name, price_delta = @price_delta, sort_order = @sort_order, status = @status
WHERE household_id = @household_id AND store_id = @store_id AND id = @id;

-- name: DeleteOption :execrows
DELETE FROM options
WHERE household_id = @household_id AND store_id = @store_id AND id = @id AND NOT used;

-- name: ListOptionIngredients :many
-- What the options take from stock (BR-14), with the ingredient's name and
-- unit for the form.
SELECT i.option_id, i.product_id, i.quantity, p.name, p.unit
FROM option_ingredients i JOIN products p ON p.id = i.product_id
WHERE i.household_id = @household_id AND i.store_id = @store_id AND i.option_id = ANY(@option_ids::uuid[])
ORDER BY i.option_id, search_key(p.name), p.id;

-- name: DeleteOptionIngredients :exec
DELETE FROM option_ingredients
WHERE household_id = @household_id AND store_id = @store_id AND option_id = @option_id;

-- name: InsertOptionIngredients :exec
INSERT INTO option_ingredients (household_id, store_id, option_id, product_id, quantity)
SELECT @household_id, @store_id, @option_id, unnest(@product_ids::uuid[]), unnest(@quantities::bigint[]);

-- name: MarkOptionGroupsUsed :exec
-- The groups of options on an order are archived from now on instead of
-- deleted (M7 plan Q5). Groups go first: editing a group locks it before
-- its options, so taking them in the same order cannot deadlock.
UPDATE option_groups g SET used = true
WHERE g.household_id = @household_id AND g.store_id = @store_id AND NOT g.used
  AND g.id IN (SELECT o.group_id FROM options o
               WHERE o.household_id = @household_id AND o.store_id = @store_id AND o.id = ANY(@ids::uuid[]));

-- name: MarkOptionsUsed :exec
UPDATE options SET used = true
WHERE household_id = @household_id AND store_id = @store_id AND id = ANY(@ids::uuid[]) AND NOT used;

-- name: ListProductOptionGroups :many
-- The groups linked to some products, in each product's order.
SELECT product_id, group_id, sort_order FROM product_option_groups
WHERE household_id = @household_id AND store_id = @store_id AND product_id = ANY(@product_ids::uuid[])
ORDER BY product_id, sort_order;

-- name: ListLinkedOptionGroups :many
-- The active groups of some products, in each product's order: what the
-- till offers and the order checks (UC-10, M7 plan Q6).
SELECT l.product_id, sqlc.embed(g) FROM product_option_groups l
JOIN option_groups g ON g.id = l.group_id
WHERE l.household_id = @household_id AND l.store_id = @store_id AND l.product_id = ANY(@product_ids::uuid[])
  AND g.status = 'ACTIVE'
ORDER BY l.product_id, l.sort_order;

-- name: DeleteProductOptionGroups :exec
DELETE FROM product_option_groups
WHERE household_id = @household_id AND store_id = @store_id AND product_id = @product_id;

-- name: InsertProductOptionGroups :exec
INSERT INTO product_option_groups (household_id, store_id, product_id, group_id, sort_order)
SELECT @household_id, @store_id, @product_id, g.id, g.ord - 1
FROM unnest(@group_ids::uuid[]) WITH ORDINALITY AS g(id, ord);

-- name: MarkOptionGroupsSeeded :execrows
-- M7 plan Q13: false when the store was seeded already.
INSERT INTO option_group_seeds (household_id, store_id, seeded_at)
VALUES (@household_id, @store_id, @seeded_at)
ON CONFLICT (store_id) DO NOTHING;
