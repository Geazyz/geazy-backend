-- name: CreateFoodLog :one
INSERT INTO food_logs (child_id, logged_date, meal_time, raw_text, items, total_nutrients)
VALUES ($1, $2, $3, $4, $5, $6)
RETURNING id, child_id, logged_date, meal_time, raw_text, items, total_nutrients, created_at, updated_at;

-- name: ListFoodLogsByChildAndDate :many
SELECT id, child_id, logged_date, meal_time, raw_text, items, total_nutrients, created_at, updated_at
FROM food_logs
WHERE child_id = $1 AND logged_date = $2
ORDER BY created_at ASC;

-- name: ListFoodLogsByChild :many
SELECT id, child_id, logged_date, meal_time, raw_text, items, total_nutrients, created_at, updated_at
FROM food_logs
WHERE child_id = $1
ORDER BY logged_date DESC, created_at DESC
LIMIT $2;

-- name: GetFoodLogByID :one
SELECT fl.id, fl.child_id, fl.logged_date, fl.meal_time, fl.raw_text, fl.items, fl.total_nutrients, fl.created_at, fl.updated_at
FROM food_logs fl
JOIN children c ON c.id = fl.child_id
WHERE fl.id = $1 AND c.user_id = $2;

-- name: UpdateFoodLog :one
UPDATE food_logs
SET meal_time = $3,
    raw_text = $4,
    items = $5,
    total_nutrients = $6,
    updated_at = now()
WHERE id = $1 AND child_id = $2
RETURNING id, child_id, logged_date, meal_time, raw_text, items, total_nutrients, created_at, updated_at;

-- name: DeleteFoodLog :execrows
DELETE FROM food_logs fl
USING children c
WHERE fl.id = $1 AND fl.child_id = c.id AND c.user_id = $2;
