-- name: CreateChild :one
INSERT INTO children (user_id, nickname, birth_date, gender, is_breastfeeding)
VALUES ($1, $2, $3, $4, $5)
RETURNING id, user_id, nickname, birth_date, gender, is_breastfeeding, created_at, updated_at;

-- name: ListChildrenByUser :many
SELECT id, user_id, nickname, birth_date, gender, is_breastfeeding, created_at, updated_at
FROM children
WHERE user_id = $1
ORDER BY created_at ASC;

-- name: GetChildByID :one
SELECT id, user_id, nickname, birth_date, gender, is_breastfeeding, created_at, updated_at
FROM children
WHERE id = $1 AND user_id = $2;

-- name: UpdateChild :one
UPDATE children
SET nickname = $3,
    birth_date = $4,
    gender = $5,
    is_breastfeeding = $6,
    updated_at = now()
WHERE id = $1 AND user_id = $2
RETURNING id, user_id, nickname, birth_date, gender, is_breastfeeding, created_at, updated_at;

-- name: DeleteChild :execrows
DELETE FROM children
WHERE id = $1 AND user_id = $2;
