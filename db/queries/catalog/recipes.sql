-- name: ListRecipeLines :many
-- UC-11: the recipes of some products, with each ingredient's name and
-- unit, by ingredient name.
SELECT r.product_id, r.ingredient_id, r.quantity, p.name, p.unit
FROM recipe_lines r JOIN products p ON p.id = r.ingredient_id
WHERE r.household_id = @household_id AND r.store_id = @store_id AND r.product_id = ANY(@product_ids::uuid[])
ORDER BY r.product_id, search_key(p.name), p.id;

-- name: DeleteRecipe :exec
DELETE FROM recipe_lines
WHERE household_id = @household_id AND store_id = @store_id AND product_id = @product_id;

-- name: InsertRecipeLines :exec
INSERT INTO recipe_lines (household_id, store_id, product_id, ingredient_id, quantity)
SELECT @household_id, @store_id, @product_id, unnest(@ingredient_ids::uuid[]), unnest(@quantities::bigint[]);

-- name: IsIngredient :one
-- M7 plan Q7: a product a recipe or an option takes from stock keeps its
-- stock tracking and is not deleted.
SELECT EXISTS (SELECT 1 FROM recipe_lines r WHERE r.household_id = @household_id AND r.ingredient_id = @product_id)
    OR EXISTS (SELECT 1 FROM option_ingredients i WHERE i.household_id = @household_id AND i.product_id = @product_id);
