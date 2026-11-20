-- name: UpsertHouseholdPantry :one
INSERT INTO household_pantries (child_id, ingredient_keys, updated_at)
VALUES ($1, $2, now())
ON CONFLICT (child_id)
DO UPDATE SET ingredient_keys = EXCLUDED.ingredient_keys, updated_at = now()
RETURNING child_id, ingredient_keys, updated_at;

-- name: GetHouseholdPantry :one
SELECT child_id, ingredient_keys, updated_at
FROM household_pantries
WHERE child_id = $1;
