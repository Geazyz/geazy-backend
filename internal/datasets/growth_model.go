package datasets

import (
	"fmt"
	"math"
)

// GrowthModelRiskRules stores calibrated probability and z-drop thresholds.
type GrowthModelRiskRules struct {
	ScoreYellow float64 `json:"score_yellow"`
	ScoreRed    float64 `json:"score_red"`
	ZDropYellow float64 `json:"z_drop_yellow"`
}

// GrowthModel represents the serialized LogisticRegression stunting early-warning artifact.
type GrowthModel struct {
	Version      string               `json:"version"`
	Algorithm    string               `json:"algorithm"`
	Features     []string             `json:"features"`
	Intercept    float64              `json:"intercept"`
	Coefficients []float64            `json:"coefficients"`
	Centers      []float64            `json:"centers"`
	Scales       []float64            `json:"scales"`
	HorizonDays  []int                `json:"horizon_days"`
	RiskRules    GrowthModelRiskRules `json:"risk_rules"`
}

// EarlyWarningResult represents the model evaluation output for a growth measurement.
type EarlyWarningResult struct {
	RiskLevel  string   `json:"risk_level"`
	ModelScore *float64 `json:"model_score"`
	Reasons    []string `json:"reasons"`
}

// IsLoaded reports whether the GrowthModel parameters have been populated and validated.
func (m *GrowthModel) IsLoaded() bool {
	return m != nil && len(m.Coefficients) == 2 && len(m.Centers) == 2 && len(m.Scales) == 2 && m.Scales[0] > 0 && m.Scales[1] > 0
}

// PredictProbability computes the 60–180 day stunting onset probability (0.0–1.0)
// from WHO HAZ (z_tbu) and WAZ (z_bbu) z-scores.
func (m *GrowthModel) PredictProbability(zTBU, zBBU float64) float64 {
	xHaz := (zTBU - m.Centers[0]) / m.Scales[0]
	xWaz := (zBBU - m.Centers[1]) / m.Scales[1]
	logit := m.Intercept + m.Coefficients[0]*xHaz + m.Coefficients[1]*xWaz
	if logit > 30 {
		logit = 30
	} else if logit < -30 {
		logit = -30
	}
	return 1.0 / (1.0 + math.Exp(-logit))
}

// Evaluate classifies early-warning stunting risk ("GREEN" | "YELLOW" | "RED")
// and returns calibrated probability when the child is not already stunted/wasted.
func (m *GrowthModel) Evaluate(zTBU, zBBTB, zBBU float64) EarlyWarningResult {
	var reasons []string

	if zTBU < -2.0 || zBBTB < -2.0 {
		if zTBU < -2.0 {
			reasons = append(reasons, "Tinggi badan anak saat ini sudah di bawah standar WHO (stunting).")
		}
		if zBBTB < -2.0 {
			reasons = append(reasons, "Berat badan terlalu rendah dibandingkan panjang badannya (gizi kurang/buruk).")
		}
		return EarlyWarningResult{RiskLevel: "RED", ModelScore: nil, Reasons: reasons}
	}

	prob := m.PredictProbability(zTBU, zBBU)
	rounded := math.Round(prob*10000) / 10000

	switch {
	case prob >= m.RiskRules.ScoreRed:
		reasons = append(reasons, fmt.Sprintf(
			"Kombinasi TB/U dan BB/U menunjukkan risiko tinggi stunting dalam 2-6 bulan ke depan (probabilitas %.0f%%). Segera periksakan ke Posyandu/Puskesmas.",
			prob*100,
		))
		return EarlyWarningResult{RiskLevel: "RED", ModelScore: &rounded, Reasons: reasons}
	case prob >= m.RiskRules.ScoreYellow:
		reasons = append(reasons, fmt.Sprintf(
			"Pertumbuhan mendekati batas stunting; risiko stunting dalam 2-6 bulan ke depan meningkat (probabilitas %.0f%%). Prioritaskan menu padat energi dan protein hewani.",
			prob*100,
		))
		return EarlyWarningResult{RiskLevel: "YELLOW", ModelScore: &rounded, Reasons: reasons}
	default:
		reasons = append(reasons, "Pertumbuhan anak mengikuti jalur normal sesuai standar WHO.")
		return EarlyWarningResult{RiskLevel: "GREEN", ModelScore: &rounded, Reasons: reasons}
	}
}
