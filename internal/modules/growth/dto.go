package growth

import (
	"time"

	"github.com/google/uuid"
)

type CreateGrowthRequest struct {
	MeasuredAt string  `json:"measured_at" binding:"required"` // YYYY-MM-DD
	WeightKg   float64 `json:"weight_kg" binding:"required,gte=0.5,lte=40"`
	HeightCm   float64 `json:"height_cm" binding:"required,gte=25,lte=140"`
}

type UpdateGrowthRequest struct {
	MeasuredAt string  `json:"measured_at" binding:"required"`
	WeightKg   float64 `json:"weight_kg" binding:"required,gte=0.5,lte=40"`
	HeightCm   float64 `json:"height_cm" binding:"required,gte=25,lte=140"`
}

type GrowthRecordDTO struct {
	ID                uuid.UUID `json:"id"`
	ChildID           uuid.UUID `json:"child_id"`
	MeasuredAt        string    `json:"measured_at"`
	AgeDays           int       `json:"age_days"`
	AgeMonths         int       `json:"age_months"`
	WeightKg          float64   `json:"weight_kg"`
	HeightCm          float64   `json:"height_cm"`
	ZTBU              float64   `json:"z_tbu"`
	ZBBTB             float64   `json:"z_bbtb"`
	ZBBU              float64   `json:"z_bbu"`
	StuntingStatus    string    `json:"stunting_status"`
	WastingStatus     string    `json:"wasting_status"`
	UnderweightStatus string    `json:"underweight_status"`
	SummarySentence   string    `json:"summary_sentence"`
	RiskLevel         string    `json:"risk_level"`  // GREEN | YELLOW | RED
	RiskSource        string    `json:"risk_source"` // ds_model | rule_2t_fallback | single_record
	ModelScore        *float64  `json:"model_score"` // calibrated 60-180d stunting probability (nil if single_record or already stunted/wasted)
	RiskReasons       []string  `json:"risk_reasons"`
	Disclaimer        string    `json:"disclaimer"`
	CreatedAt         time.Time `json:"created_at"`
}
