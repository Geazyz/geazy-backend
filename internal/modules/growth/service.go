package growth

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"time"

	"github.com/Geazyz/geazy-backend/internal/datasets"
	"github.com/Geazyz/geazy-backend/internal/db/sqlc"
	"github.com/Geazyz/geazy-backend/internal/disclaimer"
	"github.com/Geazyz/geazy-backend/internal/modules/children"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

var (
	ErrChildNotFound       = errors.New("child not found")
	ErrRecordNotFound      = errors.New("growth record not found")
	ErrInvalidDate         = errors.New("measured_at must be a valid date on or after the child's birth date and not in the future")
	ErrUnrealisticValue    = errors.New("measurement values are unrealistic for child age")
	ErrOutOfReferenceRange = errors.New("child age is outside the WHO 0–5 year reference range")
)

type Service struct {
	q        sqlc.Querier
	store    *datasets.Store
	aiURL    string
	aiClient *http.Client
}

func NewService(q sqlc.Querier, store *datasets.Store, aiURL string, aiTimeout time.Duration) *Service {
	return &Service{
		q:        q,
		store:    store,
		aiURL:    aiURL,
		aiClient: &http.Client{Timeout: aiTimeout},
	}
}

func (s *Service) Create(ctx context.Context, userID, childID uuid.UUID, req CreateGrowthRequest) (*GrowthRecordDTO, error) {
	child, err := s.q.GetChildByID(ctx, sqlc.GetChildByIDParams{ID: childID, UserID: userID})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrChildNotFound
		}
		return nil, err
	}

	measuredAt, ageDays, err := validateMeasurementDate(child, req.MeasuredAt)
	if err != nil {
		return nil, err
	}
	if err := validateMeasurementValues(ageDays, req.WeightKg, req.HeightCm); err != nil {
		return nil, err
	}

	zs, err := s.calculateZScores(child.Gender, ageDays, req.WeightKg, req.HeightCm)
	if err != nil {
		return nil, err
	}

	stuntingStatus := classifyStunting(zs.tbu)
	wastingStatus := classifyWasting(zs.bbtb)
	underweightStatus := classifyUnderweight(zs.bbu)

	allRecords, err := s.q.ListGrowthRecordsByChildAsc(ctx, childID)
	if err != nil {
		return nil, fmt.Errorf("list growth history: %w", err)
	}
	prevRecords := previousRecords(allRecords, measuredAt, uuid.Nil)
	riskLevel, riskSource, reasons := s.evaluateEarlyWarning(ctx, child, measuredAt, req.WeightKg, req.HeightCm, zs.tbu, zs.bbtb, zs.bbu, prevRecords, true)

	reasonsJSON, err := json.Marshal(reasons)
	if err != nil {
		return nil, fmt.Errorf("encode risk reasons: %w", err)
	}
	row, err := s.q.CreateGrowthRecord(ctx, sqlc.CreateGrowthRecordParams{
		ChildID:           childID,
		MeasuredAt:        pgtype.Date{Time: measuredAt, Valid: true},
		AgeDays:           int32(ageDays),
		WeightKg:          req.WeightKg,
		HeightCm:          req.HeightCm,
		ZTbu:              zs.tbu,
		ZBbtb:             zs.bbtb,
		ZBbu:              zs.bbu,
		StuntingStatus:    stuntingStatus,
		WastingStatus:     wastingStatus,
		UnderweightStatus: underweightStatus,
		RiskLevel:         riskLevel,
		RiskSource:        riskSource,
		RiskReasons:       reasonsJSON,
	})
	if err != nil {
		return nil, fmt.Errorf("create growth record: %w", err)
	}

	// A backdated measurement changes the "previous measurement" for records
	// that follow it. Recompute the whole timeline deterministically, keeping
	// the DS model call only for the record the user just created.
	if err := s.recalculateRiskTimeline(ctx, child, row.ID); err != nil {
		return nil, err
	}

	dto := s.toDTO(row)
	return &dto, nil
}

func (s *Service) List(ctx context.Context, userID, childID uuid.UUID) ([]GrowthRecordDTO, error) {
	if _, err := s.q.GetChildByID(ctx, sqlc.GetChildByIDParams{ID: childID, UserID: userID}); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrChildNotFound
		}
		return nil, err
	}
	rows, err := s.q.ListGrowthRecordsByChild(ctx, childID)
	if err != nil {
		return nil, err
	}
	out := make([]GrowthRecordDTO, len(rows))
	for i, r := range rows {
		out[i] = s.toDTO(r)
	}
	return out, nil
}

func (s *Service) Update(ctx context.Context, userID, recordID uuid.UUID, req UpdateGrowthRequest) (*GrowthRecordDTO, error) {
	existing, err := s.q.GetGrowthRecordByID(ctx, sqlc.GetGrowthRecordByIDParams{ID: recordID, UserID: userID})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrRecordNotFound
		}
		return nil, err
	}
	child, err := s.q.GetChildByID(ctx, sqlc.GetChildByIDParams{ID: existing.ChildID, UserID: userID})
	if err != nil {
		return nil, err
	}

	measuredAt, ageDays, err := validateMeasurementDate(child, req.MeasuredAt)
	if err != nil {
		return nil, err
	}
	if err := validateMeasurementValues(ageDays, req.WeightKg, req.HeightCm); err != nil {
		return nil, err
	}

	zs, err := s.calculateZScores(child.Gender, ageDays, req.WeightKg, req.HeightCm)
	if err != nil {
		return nil, err
	}

	stuntingStatus := classifyStunting(zs.tbu)
	wastingStatus := classifyWasting(zs.bbtb)
	underweightStatus := classifyUnderweight(zs.bbu)

	allRecords, err := s.q.ListGrowthRecordsByChildAsc(ctx, child.ID)
	if err != nil {
		return nil, fmt.Errorf("list growth history: %w", err)
	}
	prevRecords := previousRecords(allRecords, measuredAt, recordID)
	riskLevel, riskSource, reasons := s.evaluateEarlyWarning(ctx, child, measuredAt, req.WeightKg, req.HeightCm, zs.tbu, zs.bbtb, zs.bbu, prevRecords, true)
	reasonsJSON, err := json.Marshal(reasons)
	if err != nil {
		return nil, fmt.Errorf("encode risk reasons: %w", err)
	}

	updated, err := s.q.UpdateGrowthRecord(ctx, sqlc.UpdateGrowthRecordParams{
		ID:                recordID,
		ChildID:           child.ID,
		MeasuredAt:        pgtype.Date{Time: measuredAt, Valid: true},
		AgeDays:           int32(ageDays),
		WeightKg:          req.WeightKg,
		HeightCm:          req.HeightCm,
		ZTbu:              zs.tbu,
		ZBbtb:             zs.bbtb,
		ZBbu:              zs.bbu,
		StuntingStatus:    stuntingStatus,
		WastingStatus:     wastingStatus,
		UnderweightStatus: underweightStatus,
		RiskLevel:         riskLevel,
		RiskSource:        riskSource,
		RiskReasons:       reasonsJSON,
	})
	if err != nil {
		return nil, err
	}
	if err := s.recalculateRiskTimeline(ctx, child, updated.ID); err != nil {
		return nil, err
	}
	dto := s.toDTO(updated)
	return &dto, nil
}

func (s *Service) Delete(ctx context.Context, userID, recordID uuid.UUID) error {
	existing, err := s.q.GetGrowthRecordByID(ctx, sqlc.GetGrowthRecordByIDParams{ID: recordID, UserID: userID})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrRecordNotFound
		}
		return fmt.Errorf("get growth record: %w", err)
	}
	rows, err := s.q.DeleteGrowthRecord(ctx, sqlc.DeleteGrowthRecordParams{ID: recordID, UserID: userID})
	if err != nil {
		return fmt.Errorf("delete growth record: %w", err)
	}
	if rows == 0 {
		return ErrRecordNotFound
	}
	child, err := s.q.GetChildByID(ctx, sqlc.GetChildByIDParams{ID: existing.ChildID, UserID: userID})
	if err != nil {
		return fmt.Errorf("get child after delete: %w", err)
	}
	return s.recalculateRiskTimeline(ctx, child, uuid.Nil)
}

type zScores struct {
	tbu, bbtb, bbu float64
}

func (s *Service) calculateZScores(gender string, ageDays int, weightKg, heightCm float64) (zScores, error) {
	tbu, err := s.store.CalculateZScore("lhfa", gender, float64(ageDays), heightCm)
	if err != nil {
		return zScores{}, fmt.Errorf("%w: %v", ErrUnrealisticValue, err)
	}
	// WHO uses weight-for-length below 24 months and weight-for-height from
	// 24 months onward. Using the wrong reference table silently distorts z.
	weightForSize := "wfl"
	if ageDays >= 731 {
		weightForSize = "wfh"
	}
	bbtb, err := s.store.CalculateZScore(weightForSize, gender, heightCm, weightKg)
	if err != nil {
		return zScores{}, fmt.Errorf("%w: %v", ErrUnrealisticValue, err)
	}
	bbu, err := s.store.CalculateZScore("wfa", gender, float64(ageDays), weightKg)
	if err != nil {
		return zScores{}, fmt.Errorf("%w: %v", ErrUnrealisticValue, err)
	}
	return zScores{tbu: tbu, bbtb: bbtb, bbu: bbu}, nil
}

func validateMeasurementDate(child sqlc.Child, raw string) (time.Time, int, error) {
	measuredAt, err := time.Parse("2006-01-02", raw)
	if err != nil {
		return time.Time{}, 0, ErrInvalidDate
	}
	birth := dateOnly(child.BirthDate.Time)
	measuredAt = dateOnly(measuredAt)
	if measuredAt.Before(birth) || measuredAt.After(todayInJakarta()) {
		return time.Time{}, 0, ErrInvalidDate
	}
	ageDays, _ := children.CalculateAgeOnDate(birth, measuredAt)
	if ageDays > 1856 {
		return time.Time{}, 0, ErrOutOfReferenceRange
	}
	return measuredAt, ageDays, nil
}

func validateMeasurementValues(ageDays int, weightKg, heightCm float64) error {
	if math.IsNaN(weightKg) || math.IsInf(weightKg, 0) || math.IsNaN(heightCm) || math.IsInf(heightCm, 0) {
		return ErrUnrealisticValue
	}
	// Broad bounds for pediatric 0-5 years (catches typos like 80 kg or 700 cm without false-rejecting tests)
	if weightKg < 0.5 || weightKg > 40.0 || heightCm < 25.0 || heightCm > 140.0 {
		return ErrUnrealisticValue
	}
	return nil
}

func previousRecords(recordsAscending []sqlc.GrowthRecord, measuredAt time.Time, excludeID uuid.UUID) []sqlc.GrowthRecord {
	var prev []sqlc.GrowthRecord
	for i := len(recordsAscending) - 1; i >= 0; i-- {
		record := recordsAscending[i]
		if record.ID == excludeID || !record.MeasuredAt.Valid || record.MeasuredAt.Time.After(measuredAt) {
			continue
		}
		prev = append(prev, record)
	}
	return prev
}

// recalculateRiskTimeline replays the deterministic early-warning rules over
// every record so a backdated insert, edit, or delete cannot leave later
// records with stale "previous measurement" risk levels.
func (s *Service) recalculateRiskTimeline(ctx context.Context, child sqlc.Child, skipID uuid.UUID) error {
	records, err := s.q.ListGrowthRecordsByChildAsc(ctx, child.ID)
	if err != nil {
		return fmt.Errorf("list growth timeline: %w", err)
	}
	for i, record := range records {
		if record.ID == skipID || !record.MeasuredAt.Valid {
			continue
		}
		var prev []sqlc.GrowthRecord
		for j := i - 1; j >= 0; j-- {
			prev = append(prev, records[j])
		}
		level, source, reasons := s.evaluateEarlyWarning(ctx, child, record.MeasuredAt.Time,
			record.WeightKg, record.HeightCm, record.ZTbu, record.ZBbtb, record.ZBbu, prev, false)
		reasonsJSON, err := json.Marshal(reasons)
		if err != nil {
			return fmt.Errorf("encode risk reasons: %w", err)
		}
		if err := s.q.UpdateGrowthRisk(ctx, sqlc.UpdateGrowthRiskParams{
			ID:          record.ID,
			RiskLevel:   level,
			RiskSource:  source,
			RiskReasons: reasonsJSON,
		}); err != nil {
			return fmt.Errorf("update risk for record %s: %w", record.ID, err)
		}
	}
	return nil
}

func dateOnly(t time.Time) time.Time {
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC)
}

func todayInJakarta() time.Time {
	wib := time.FixedZone("WIB", 7*60*60)
	now := time.Now().In(wib)
	return dateOnly(now)
}

func (s *Service) evaluateEarlyWarning(
	ctx context.Context,
	child sqlc.Child,
	measuredAt time.Time,
	weightKg, heightCm, zTBU, zBBTB, zBBU float64,
	prev []sqlc.GrowthRecord,
	allowAI bool,
) (level, source string, reasons []string) {
	// 1. Optional external DS model override when configured
	if allowAI && s.aiURL != "" && len(prev) >= 1 {
		if lvl, rs, ok := s.callDSModel(ctx, child, measuredAt, weightKg, heightCm, zTBU, zBBTB, zBBU, prev); ok {
			return lvl, "ds_model", rs
		}
	}

	// 2. Single-measurement baseline (insufficient longitudinal history for trend/model)
	if len(prev) == 0 {
		return evaluateSingleRecord(zTBU, zBBTB, zBBU)
	}

	// 3. Built-in DS LogisticRegression early-warning model combined with Posyandu 1T/2T rules
	if s.store != nil && s.store.GrowthModel.IsLoaded() {
		eval := s.store.GrowthModel.Evaluate(zTBU, zBBTB, zBBU)
		level = eval.RiskLevel
		source = "ds_model"
		modelNormal := eval.RiskLevel == "GREEN"
		reasons = append([]string{}, eval.Reasons...)

		if zBBU < -2.0 && level == "GREEN" {
			level = "YELLOW"
			reasons = append(reasons, "Berat badan menurut umur berada di bawah -2 SD, perlu perhatian asupan padat energi dan protein hewani.")
		}

		zDropThreshold := 0.5
		if s.store.GrowthModel.RiskRules.ZDropYellow < 0 {
			zDropThreshold = math.Abs(s.store.GrowthModel.RiskRules.ZDropYellow)
		}
		level, reasons = applyPosyanduTrendRules(level, reasons, weightKg, zTBU, zDropThreshold, prev)

		// Drop the "normal" model message if Posyandu trend rules escalated the risk level.
		if modelNormal && level != "GREEN" && len(reasons) > 1 {
			reasons = reasons[1:]
		}
		return level, source, reasons
	}

	// 4. Deterministic rule-based + 2T fallback when model artifact is unavailable
	reasons = []string{}
	level = "GREEN"
	source = "rule_2t_fallback"

	if zTBU < -3.0 || zBBTB < -3.0 {
		level = "RED"
		reasons = append(reasons, "Z-score berada di bawah -3 SD (risiko tinggi stunting/gizi buruk), segera rujuk ke Posyandu/Puskesmas.")
	} else if zTBU < -2.0 || zBBTB < -2.0 || zBBU < -2.0 {
		level = "YELLOW"
		reasons = append(reasons, "Z-score berada di bawah -2 SD, perlu perhatian asupan padat energi dan protein hewani.")
	}

	level, reasons = applyPosyanduTrendRules(level, reasons, weightKg, zTBU, 0.5, prev)
	if len(reasons) == 0 && level == "GREEN" {
		reasons = append(reasons, "Pertumbuhan anak mengikuti jalur normal sesuai standar WHO.")
	}

	return level, source, reasons
}

func evaluateSingleRecord(zTBU, zBBTB, zBBU float64) (string, string, []string) {
	reasons := []string{}
	level := "GREEN"
	if zTBU < -3.0 || zBBTB < -3.0 {
		level = "RED"
		reasons = append(reasons, "Z-score berada di bawah -3 SD (risiko tinggi stunting/gizi buruk), segera rujuk ke Posyandu/Puskesmas.")
	} else if zTBU < -2.0 || zBBTB < -2.0 || zBBU < -2.0 {
		level = "YELLOW"
		reasons = append(reasons, "Z-score berada di bawah -2 SD, perlu perhatian asupan padat energi dan protein hewani.")
	}
	reasons = append(reasons, "Baru 1 kali pengukuran; tambahkan pengukuran bulan berikutnya untuk analisis tren peringatan dini.")
	return level, "single_record", reasons
}

func applyPosyanduTrendRules(
	level string,
	reasons []string,
	weightKg, zTBU, zDropThreshold float64,
	prev []sqlc.GrowthRecord,
) (string, []string) {
	latestPrev := prev[0]
	if weightKg <= latestPrev.WeightKg {
		if level == "GREEN" {
			level = "YELLOW"
		}
		reasons = append(reasons, "Berat badan tidak naik dibandingkan pengukuran sebelumnya (indikasi 1T).")
	}
	if (latestPrev.ZTbu - zTBU) >= zDropThreshold {
		level = "RED"
		reasons = append(reasons, "Terjadi penurunan z-score TB/U signifikan (>= 0.5 SD) dibanding bulan sebelumnya.")
	}
	if len(prev) >= 2 && weightKg <= latestPrev.WeightKg && latestPrev.WeightKg <= prev[1].WeightKg {
		level = "RED"
		reasons = append(reasons, "Berat badan tidak naik 2 kali berturut-turut (aturan 2T Posyandu), segera periksakan ke Puskesmas.")
	}
	return level, reasons
}

func (s *Service) callDSModel(
	ctx context.Context,
	child sqlc.Child,
	measuredAt time.Time,
	weightKg, heightCm, zTBU, zBBTB, zBBU float64,
	prev []sqlc.GrowthRecord,
) (string, []string, bool) {
	payload := map[string]any{
		"gender": child.Gender,
		"current": map[string]any{
			"measured_at": measuredAt.Format("2006-01-02"),
			"weight_kg":   weightKg,
			"height_cm":   heightCm,
			"z_tbu":       zTBU,
			"z_bbtb":      zBBTB,
			"z_bbu":       zBBU,
		},
		"history_count": len(prev),
	}
	b, _ := json.Marshal(payload)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, s.aiURL+"/predict-early-warning", bytes.NewReader(b))
	if err != nil {
		return "", nil, false
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := s.aiClient.Do(req)
	if err != nil || resp.StatusCode >= 400 {
		return "", nil, false
	}
	defer resp.Body.Close()

	var out struct {
		RiskLevel string   `json:"risk_level"`
		Reasons   []string `json:"reasons"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&out); err != nil {
		return "", nil, false
	}
	if out.RiskLevel != "GREEN" && out.RiskLevel != "YELLOW" && out.RiskLevel != "RED" {
		return "", nil, false
	}
	return out.RiskLevel, out.Reasons, true
}

func classifyStunting(z float64) string {
	switch {
	case z < -3.0:
		return "Sangat Pendek (Severely Stunted)"
	case z < -2.0:
		return "Pendek (Stunted)"
	case z > 3.0:
		return "Tinggi"
	default:
		return "Normal"
	}
}

func classifyWasting(z float64) string {
	switch {
	case z < -3.0:
		return "Gizi Buruk (Severely Wasted)"
	case z < -2.0:
		return "Gizi Kurang (Wasted)"
	case z > 2.0:
		return "Gizi Lebih / Overweight"
	default:
		return "Gizi Baik (Normal)"
	}
}

func classifyUnderweight(z float64) string {
	switch {
	case z < -3.0:
		return "Berat Badan Sangat Kurang"
	case z < -2.0:
		return "Berat Badan Kurang"
	case z > 1.0:
		return "Risiko Berat Badan Lebih"
	default:
		return "Berat Badan Normal"
	}
}

func (s *Service) toDTO(r sqlc.GrowthRecord) GrowthRecordDTO {
	var reasons []string
	_ = json.Unmarshal(r.RiskReasons, &reasons)
	ageMonths := int(float64(r.AgeDays) / 30.4375)

	summary := fmt.Sprintf("Tinggi badan %s (%s) dan berat badan menurut tinggi %s.",
		r.StuntingStatus, fmt.Sprintf("z=%.2f", r.ZTbu), r.WastingStatus)

	var modelScore *float64
	if r.RiskSource == "ds_model" && s.store != nil && s.store.GrowthModel.IsLoaded() && r.ZTbu >= -2.0 && r.ZBbtb >= -2.0 {
		prob := s.store.GrowthModel.PredictProbability(r.ZTbu, r.ZBbu)
		rounded := math.Round(prob*10000) / 10000
		modelScore = &rounded
	}

	return GrowthRecordDTO{
		ID:                r.ID,
		ChildID:           r.ChildID,
		MeasuredAt:        r.MeasuredAt.Time.Format("2006-01-02"),
		AgeDays:           int(r.AgeDays),
		AgeMonths:         ageMonths,
		WeightKg:          r.WeightKg,
		HeightCm:          r.HeightCm,
		ZTBU:              r.ZTbu,
		ZBBTB:             r.ZBbtb,
		ZBBU:              r.ZBbu,
		StuntingStatus:    r.StuntingStatus,
		WastingStatus:     r.WastingStatus,
		UnderweightStatus: r.UnderweightStatus,
		SummarySentence:   summary,
		RiskLevel:         r.RiskLevel,
		RiskSource:        r.RiskSource,
		ModelScore:        modelScore,
		RiskReasons:       reasons,
		Disclaimer:        disclaimer.Medical,
		CreatedAt:         r.CreatedAt.Time,
	}
}
