-- name: CreateGrowthRecord :one
INSERT INTO growth_records (
    child_id, measured_at, age_days, weight_kg, height_cm,
    z_tbu, z_bbtb, z_bbu,
    stunting_status, wasting_status, underweight_status,
    risk_level, risk_source, risk_reasons
)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14)
RETURNING id, child_id, measured_at, age_days, weight_kg, height_cm,
          z_tbu, z_bbtb, z_bbu, stunting_status, wasting_status, underweight_status,
          risk_level, risk_source, risk_reasons, created_at, updated_at;

-- name: ListGrowthRecordsByChild :many
SELECT id, child_id, measured_at, age_days, weight_kg, height_cm,
       z_tbu, z_bbtb, z_bbu, stunting_status, wasting_status, underweight_status,
       risk_level, risk_source, risk_reasons, created_at, updated_at
FROM growth_records
WHERE child_id = $1
ORDER BY measured_at DESC, created_at DESC;

-- name: ListGrowthRecordsByChildAsc :many
SELECT id, child_id, measured_at, age_days, weight_kg, height_cm,
       z_tbu, z_bbtb, z_bbu, stunting_status, wasting_status, underweight_status,
       risk_level, risk_source, risk_reasons, created_at, updated_at
FROM growth_records
WHERE child_id = $1
ORDER BY measured_at ASC, created_at ASC;

-- name: GetGrowthRecordByID :one
SELECT gr.id, gr.child_id, gr.measured_at, gr.age_days, gr.weight_kg, gr.height_cm,
       gr.z_tbu, gr.z_bbtb, gr.z_bbu, gr.stunting_status, gr.wasting_status, gr.underweight_status,
       gr.risk_level, gr.risk_source, gr.risk_reasons, gr.created_at, gr.updated_at
FROM growth_records gr
JOIN children c ON c.id = gr.child_id
WHERE gr.id = $1 AND c.user_id = $2;

-- name: UpdateGrowthRecord :one
UPDATE growth_records
SET measured_at = $3,
    age_days = $4,
    weight_kg = $5,
    height_cm = $6,
    z_tbu = $7,
    z_bbtb = $8,
    z_bbu = $9,
    stunting_status = $10,
    wasting_status = $11,
    underweight_status = $12,
    risk_level = $13,
    risk_source = $14,
    risk_reasons = $15,
    updated_at = now()
WHERE id = $1 AND child_id = $2
RETURNING id, child_id, measured_at, age_days, weight_kg, height_cm,
          z_tbu, z_bbtb, z_bbu, stunting_status, wasting_status, underweight_status,
          risk_level, risk_source, risk_reasons, created_at, updated_at;

-- name: UpdateGrowthRisk :exec
UPDATE growth_records
SET risk_level = $2,
    risk_source = $3,
    risk_reasons = $4,
    updated_at = now()
WHERE id = $1;

-- name: DeleteGrowthRecord :execrows
DELETE FROM growth_records gr
USING children c
WHERE gr.id = $1 AND gr.child_id = c.id AND c.user_id = $2;
