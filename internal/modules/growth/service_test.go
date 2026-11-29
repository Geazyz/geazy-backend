package growth

import (
	"context"
	"encoding/json"
	"math"
	"strings"
	"testing"
	"time"

	"github.com/Geazyz/geazy-backend/internal/datasets"
	"github.com/Geazyz/geazy-backend/internal/db/sqlc"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
)

func loadTestStore(t *testing.T) *datasets.Store {
	t.Helper()
	store, err := datasets.Load("../../../data/datasets")
	if err != nil {
		t.Fatalf("failed to load datasets: %v", err)
	}
	return store
}

func TestEvaluateEarlyWarningWithGrowthModel(t *testing.T) {
	store := loadTestStore(t)
	svc := NewService(nil, store, "", 5*time.Second)
	child := sqlc.Child{ID: uuid.New(), Gender: "male"}
	today := time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC)

	t.Run("single record returns single_record source", func(t *testing.T) {
		level, source, reasons := svc.evaluateEarlyWarning(context.Background(), child, today, 8.5, 72.0, -0.4, 0.2, 0.1, nil, true)
		if level != "GREEN" || source != "single_record" || len(reasons) == 0 {
			t.Fatalf("unexpected single record result: level=%s source=%s reasons=%v", level, source, reasons)
		}
	})

	t.Run("normal longitudinal record uses ds_model GREEN", func(t *testing.T) {
		prev := []sqlc.GrowthRecord{{WeightKg: 8.2, HeightCm: 71.0, ZTbu: -0.45}}
		level, source, reasons := svc.evaluateEarlyWarning(context.Background(), child, today, 8.5, 72.0, -0.40, 0.20, 0.10, prev, true)
		if level != "GREEN" || source != "ds_model" {
			t.Fatalf("expected GREEN/ds_model, got %s/%s (%v)", level, source, reasons)
		}
	})

	t.Run("approaching stunting uses ds_model YELLOW with probability", func(t *testing.T) {
		prev := []sqlc.GrowthRecord{{WeightKg: 7.4, HeightCm: 69.0, ZTbu: -1.60}}
		level, source, reasons := svc.evaluateEarlyWarning(context.Background(), child, today, 7.6, 70.0, -1.70, -0.80, -1.57, prev, true)
		if level != "YELLOW" || source != "ds_model" {
			t.Fatalf("expected YELLOW/ds_model, got %s/%s (%v)", level, source, reasons)
		}
		if len(reasons) == 0 || !strings.Contains(reasons[0], "probabilitas 39%") {
			t.Fatalf("expected probability explanation in reasons, got %v", reasons)
		}
	})

	t.Run("high risk uses ds_model RED", func(t *testing.T) {
		prev := []sqlc.GrowthRecord{{WeightKg: 7.0, HeightCm: 68.0, ZTbu: -1.80}}
		level, source, reasons := svc.evaluateEarlyWarning(context.Background(), child, today, 7.1, 69.0, -1.90, -1.30, -2.20, prev, true)
		if level != "RED" || source != "ds_model" {
			t.Fatalf("expected RED/ds_model, got %s/%s (%v)", level, source, reasons)
		}
		if len(reasons) == 0 || !strings.Contains(reasons[0], "probabilitas 58%") {
			t.Fatalf("expected probability explanation in reasons, got %v", reasons)
		}
	})

	t.Run("normal model score escalated by 1T drops normal message", func(t *testing.T) {
		prev := []sqlc.GrowthRecord{{WeightKg: 8.6, HeightCm: 71.5, ZTbu: -0.35}}
		level, source, reasons := svc.evaluateEarlyWarning(context.Background(), child, today, 8.5, 72.0, -0.40, 0.20, 0.10, prev, true)
		if level != "YELLOW" || source != "ds_model" {
			t.Fatalf("expected YELLOW/ds_model, got %s/%s", level, source)
		}
		for _, r := range reasons {
			if strings.Contains(r, "mengikuti jalur normal") {
				t.Fatalf("unexpected normal message after 1T escalation: %v", reasons)
			}
		}
	})

	t.Run("normal model score escalated by 2T to RED", func(t *testing.T) {
		prev := []sqlc.GrowthRecord{
			{WeightKg: 8.5, HeightCm: 71.5, ZTbu: -0.38},
			{WeightKg: 8.6, HeightCm: 71.0, ZTbu: -0.35},
		}
		level, source, reasons := svc.evaluateEarlyWarning(context.Background(), child, today, 8.5, 72.0, -0.40, 0.20, 0.10, prev, true)
		if level != "RED" || source != "ds_model" {
			t.Fatalf("expected RED/ds_model, got %s/%s (%v)", level, source, reasons)
		}
	})

	t.Run("z-score drop >= 0.5 SD escalates to RED", func(t *testing.T) {
		prev := []sqlc.GrowthRecord{{WeightKg: 8.3, HeightCm: 71.0, ZTbu: 0.20}}
		level, source, reasons := svc.evaluateEarlyWarning(context.Background(), child, today, 8.5, 71.2, -0.40, 0.20, 0.10, prev, true)
		if level != "RED" || source != "ds_model" {
			t.Fatalf("expected RED/ds_model, got %s/%s (%v)", level, source, reasons)
		}
	})

	t.Run("fallback without loaded model uses rule_2t_fallback", func(t *testing.T) {
		noModelSvc := NewService(nil, &datasets.Store{}, "", 5*time.Second)
		prev := []sqlc.GrowthRecord{{WeightKg: 8.2, HeightCm: 71.0, ZTbu: -0.45}}
		level, source, _ := noModelSvc.evaluateEarlyWarning(context.Background(), child, today, 8.5, 72.0, -0.40, 0.20, 0.10, prev, true)
		if level != "GREEN" || source != "rule_2t_fallback" {
			t.Fatalf("expected GREEN/rule_2t_fallback, got %s/%s", level, source)
		}
	})
}

func TestToDTOComputesModelScore(t *testing.T) {
	store := loadTestStore(t)
	svc := NewService(nil, store, "", 5*time.Second)
	reasonsJSON, _ := json.Marshal([]string{"ok"})

	dto := svc.toDTO(sqlc.GrowthRecord{
		ID:          uuid.New(),
		ChildID:     uuid.New(),
		MeasuredAt:  pgtype.Date{Time: time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC), Valid: true},
		AgeDays:     300,
		WeightKg:    7.6,
		HeightCm:    70.0,
		ZTbu:        -1.70,
		ZBbtb:       -0.80,
		ZBbu:        -1.57,
		RiskLevel:   "YELLOW",
		RiskSource:  "ds_model",
		RiskReasons: reasonsJSON,
	})
	if dto.ModelScore == nil || math.Abs(*dto.ModelScore-0.3938) > 1e-4 {
		t.Fatalf("expected model_score 0.3938, got %v", dto.ModelScore)
	}

	stuntedDTO := svc.toDTO(sqlc.GrowthRecord{
		ID:          uuid.New(),
		ChildID:     uuid.New(),
		MeasuredAt:  pgtype.Date{Time: time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC), Valid: true},
		AgeDays:     300,
		WeightKg:    7.0,
		HeightCm:    67.0,
		ZTbu:        -2.30,
		ZBbtb:       -0.50,
		ZBbu:        -1.80,
		RiskLevel:   "RED",
		RiskSource:  "ds_model",
		RiskReasons: reasonsJSON,
	})
	if stuntedDTO.ModelScore != nil {
		t.Fatalf("expected nil model_score when already stunted, got %v", *stuntedDTO.ModelScore)
	}
}
