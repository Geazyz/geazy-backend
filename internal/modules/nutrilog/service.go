package nutrilog

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/Geazyz/geazy-backend/internal/clients/groq"
	"github.com/Geazyz/geazy-backend/internal/datasets"
	"github.com/Geazyz/geazy-backend/internal/db/sqlc"
	"github.com/Geazyz/geazy-backend/internal/disclaimer"
	"github.com/Geazyz/geazy-backend/internal/modules/children"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

var (
	ErrChildNotFound    = errors.New("child not found")
	ErrLogNotFound      = errors.New("food log not found")
	ErrInvalidDate      = errors.New("date must be YYYY-MM-DD, on or after the child's birth date, and not in the future")
	ErrInvalidItem      = errors.New("food log item is invalid or references an unknown TKPI food")
	ErrNotMPASIEligible = errors.New("child is outside the supported MPASI age range (6–59 months)")
	ErrAgeOutOfRange    = errors.New("child age is outside the available AKG reference range")
)

type Service struct {
	q     sqlc.Querier
	store *datasets.Store
	groq  *groq.Client
}

func NewService(q sqlc.Querier, store *datasets.Store, groqClient *groq.Client) *Service {
	return &Service{q: q, store: store, groq: groqClient}
}

func (s *Service) ParseFoodText(ctx context.Context, rawText string) (*ParseFoodResponse, error) {
	rawText = strings.TrimSpace(rawText)
	if rawText == "" {
		return nil, ErrInvalidItem
	}
	if len([]rune(rawText)) > 500 {
		rawText = string([]rune(rawText)[:500])
	}

	parserUsed := "groq"
	parsedItems, err := s.groq.ParseFoodText(ctx, rawText)
	if err != nil || len(parsedItems) == 0 {
		parserUsed = "fallback_rule"
		parsedItems = fallbackParseText(rawText)
	}

	items := make([]FoodLogItem, 0, len(parsedItems))
	var total datasets.Nutrients

	for _, p := range parsedItems {
		p.Name = strings.TrimSpace(p.Name)
		if p.Name == "" || strings.TrimSpace(p.Unit) == "" {
			continue
		}
		if p.Amount <= 0 || p.Amount > 1000 {
			p.Amount = 1
		}
		grams, normUnit := s.store.ConvertURTToGrams(p.Name, p.Amount, p.Unit)
		match := s.store.FindBestTKPIMatch(p.Name)

		item := FoodLogItem{
			InputName: p.Name,
			Amount:    p.Amount,
			Unit:      normUnit,
			Grams:     grams,
		}
		if match != nil {
			item.TKPIFoodID = match.FoodID
			item.TKPIFoodName = match.Name
			item.Nutrients = computeItemNutrients(*match, grams)
			total = addNutrients(total, item.Nutrients)
		}
		items = append(items, item)
	}

	return &ParseFoodResponse{
		RawText:    rawText,
		ParserUsed: parserUsed,
		Items:      items,
		Total:      roundNutrients(total),
		Disclaimer: disclaimer.Medical,
	}, nil
}

func (s *Service) SearchFoods(query string, limit int) []datasets.TKPIFood {
	return s.store.SearchTKPI(query, limit)
}

func (s *Service) CreateLog(ctx context.Context, userID, childID uuid.UUID, req CreateFoodLogRequest) (*FoodLogDTO, error) {
	child, err := s.q.GetChildByID(ctx, sqlc.GetChildByIDParams{ID: childID, UserID: userID})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrChildNotFound
		}
		return nil, err
	}

	loggedDate, err := parseLogDate(child, req.LoggedDate)
	if err != nil {
		return nil, err
	}
	_, ageMonths := children.CalculateAgeOnDate(child.BirthDate.Time, loggedDate)
	if ageMonths < 6 || ageMonths > 59 {
		return nil, ErrNotMPASIEligible
	}

	items, total, err := s.recalculateItems(req.Items)
	if err != nil {
		return nil, err
	}
	itemsJSON, err := json.Marshal(items)
	if err != nil {
		return nil, fmt.Errorf("encode log items: %w", err)
	}
	totalJSON, err := json.Marshal(total)
	if err != nil {
		return nil, fmt.Errorf("encode log nutrients: %w", err)
	}

	row, err := s.q.CreateFoodLog(ctx, sqlc.CreateFoodLogParams{
		ChildID:        childID,
		LoggedDate:     pgtype.Date{Time: loggedDate, Valid: true},
		MealTime:       req.MealTime,
		RawText:        req.RawText,
		Items:          itemsJSON,
		TotalNutrients: totalJSON,
	})
	if err != nil {
		return nil, fmt.Errorf("create food log: %w", err)
	}
	dto := toDTO(row)
	return &dto, nil
}

func (s *Service) GetDailySummary(ctx context.Context, userID, childID uuid.UUID, dateStr string) (*DailySummaryDTO, error) {
	child, err := s.q.GetChildByID(ctx, sqlc.GetChildByIDParams{ID: childID, UserID: userID})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrChildNotFound
		}
		return nil, err
	}

	d, err := parseLogDate(child, dateStr)
	if err != nil {
		return nil, err
	}

	rows, err := s.q.ListFoodLogsByChildAndDate(ctx, sqlc.ListFoodLogsByChildAndDateParams{
		ChildID:    childID,
		LoggedDate: pgtype.Date{Time: d, Valid: true},
	})
	if err != nil {
		return nil, err
	}

	logs := make([]FoodLogDTO, len(rows))
	var consumed datasets.Nutrients
	for i, r := range rows {
		dto := toDTO(r)
		logs[i] = dto
		consumed = addNutrients(consumed, dto.TotalNutrients)
	}
	consumed = roundNutrients(consumed)

	_, ageMonths := children.CalculateAgeOnDate(child.BirthDate.Time, d)
	bracket, target, ok := s.store.FindAKGTarget(ageMonths, child.IsBreastfeeding)
	if !ok {
		return nil, ErrAgeOutOfRange
	}

	progress := BuildProgressList(consumed, target)
	low := make([]string, 0)
	for _, p := range progress {
		if p.IsLow {
			low = append(low, p.Key)
		}
	}

	return &DailySummaryDTO{
		ChildID:         childID,
		Date:            dateStr,
		AgeMonths:       ageMonths,
		IsBreastfeeding: child.IsBreastfeeding,
		TargetLabel:     bracket.Label,
		LogsCount:       len(logs),
		Logs:            logs,
		Progress:        progress,
		LowNutrients:    low,
		Disclaimer:      disclaimer.Medical,
	}, nil
}

func (s *Service) ListHistory(ctx context.Context, userID, childID uuid.UUID, limit int32) ([]FoodLogDTO, error) {
	if _, err := s.q.GetChildByID(ctx, sqlc.GetChildByIDParams{ID: childID, UserID: userID}); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrChildNotFound
		}
		return nil, err
	}
	if limit <= 0 {
		limit = 30
	}
	if limit > 100 {
		limit = 100
	}
	rows, err := s.q.ListFoodLogsByChild(ctx, sqlc.ListFoodLogsByChildParams{
		ChildID: childID,
		Limit:   limit,
	})
	if err != nil {
		return nil, err
	}
	out := make([]FoodLogDTO, len(rows))
	for i, r := range rows {
		out[i] = toDTO(r)
	}
	return out, nil
}

func (s *Service) UpdateLog(ctx context.Context, userID, logID uuid.UUID, req UpdateFoodLogRequest) (*FoodLogDTO, error) {
	existing, err := s.q.GetFoodLogByID(ctx, sqlc.GetFoodLogByIDParams{ID: logID, UserID: userID})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrLogNotFound
		}
		return nil, err
	}

	items, total, err := s.recalculateItems(req.Items)
	if err != nil {
		return nil, err
	}
	itemsJSON, err := json.Marshal(items)
	if err != nil {
		return nil, fmt.Errorf("encode log items: %w", err)
	}
	totalJSON, err := json.Marshal(total)
	if err != nil {
		return nil, fmt.Errorf("encode log nutrients: %w", err)
	}

	updated, err := s.q.UpdateFoodLog(ctx, sqlc.UpdateFoodLogParams{
		ID:             logID,
		ChildID:        existing.ChildID,
		MealTime:       req.MealTime,
		RawText:        req.RawText,
		Items:          itemsJSON,
		TotalNutrients: totalJSON,
	})
	if err != nil {
		return nil, fmt.Errorf("update food log: %w", err)
	}
	dto := toDTO(updated)
	return &dto, nil
}

func (s *Service) DeleteLog(ctx context.Context, userID, logID uuid.UUID) error {
	rows, err := s.q.DeleteFoodLog(ctx, sqlc.DeleteFoodLogParams{ID: logID, UserID: userID})
	if err != nil {
		return fmt.Errorf("delete food log: %w", err)
	}
	if rows == 0 {
		return ErrLogNotFound
	}
	return nil
}

func (s *Service) recalculateItems(in []FoodLogItem) ([]FoodLogItem, datasets.Nutrients, error) {
	if len(in) == 0 {
		return nil, datasets.Nutrients{}, ErrInvalidItem
	}
	if len(in) > 50 {
		return nil, datasets.Nutrients{}, ErrInvalidItem
	}
	out := make([]FoodLogItem, len(in))
	var total datasets.Nutrients
	for i, item := range in {
		food, ok := s.store.TKPIByID[strings.TrimSpace(item.TKPIFoodID)]
		if !ok {
			return nil, datasets.Nutrients{}, fmt.Errorf("%w: %q", ErrInvalidItem, item.TKPIFoodID)
		}
		if math.IsNaN(item.Grams) || math.IsInf(item.Grams, 0) || item.Grams <= 0 || item.Grams > 2000 {
			return nil, datasets.Nutrients{}, fmt.Errorf("%w: grams for %q must be between 0 and 2000", ErrInvalidItem, food.Name)
		}
		if math.IsNaN(item.Amount) || item.Amount < 0 || item.Amount > 1000 {
			return nil, datasets.Nutrients{}, fmt.Errorf("%w: invalid amount for %q", ErrInvalidItem, food.Name)
		}
		item.Unit = strings.TrimSpace(item.Unit)
		if len(item.Unit) > 30 {
			return nil, datasets.Nutrients{}, fmt.Errorf("%w: unit is too long", ErrInvalidItem)
		}
		item.InputName = strings.TrimSpace(item.InputName)
		if len(item.InputName) > 200 {
			item.InputName = item.InputName[:200]
		}
		out[i] = item
		out[i].TKPIFoodID = food.FoodID
		out[i].TKPIFoodName = food.Name
		out[i].Nutrients = computeItemNutrients(food, item.Grams)
		total = addNutrients(total, out[i].Nutrients)
	}
	return out, roundNutrients(total), nil
}

func BuildProgressList(consumed datasets.Nutrients, target datasets.AKGNutrientTarget) []NutrientProgress {
	specs := []struct {
		key, label, unit string
		c, t             float64
	}{
		{"energy_kcal", "Energi", "kkal", consumed.EnergyKcal, target.EnergyKcal},
		{"protein_g", "Protein Total", "g", consumed.ProteinG, target.ProteinG},
		{"animal_protein_g", "Protein Hewani", "g", consumed.AnimalProteinG, target.AnimalProteinMinG},
		{"fat_g", "Lemak", "g", consumed.FatG, target.FatG},
		{"carbs_g", "Karbohidrat", "g", consumed.CarbsG, target.CarbsG},
		{"iron_mg", "Zat Besi (Fe)", "mg", consumed.IronMg, target.IronMg},
		{"zinc_mg", "Zinc (Seng)", "mg", consumed.ZincMg, target.ZincMg},
		{"calcium_mg", "Kalsium", "mg", consumed.CalciumMg, target.CalciumMg},
		{"vitamin_a_mcg", "Vitamin A", "mcg", consumed.VitaminAMcg, target.VitaminAMcg},
		{"vitamin_c_mg", "Vitamin C", "mg", consumed.VitaminCMg, target.VitaminCMg},
	}

	out := make([]NutrientProgress, 0, len(specs))
	for _, sp := range specs {
		pct := 0.0
		if sp.t > 0 {
			pct = math.Round((sp.c/sp.t)*1000) / 10
		}
		def := math.Max(0, math.Round((sp.t-sp.c)*100)/100)
		out = append(out, NutrientProgress{
			Key:        sp.key,
			Label:      sp.label,
			Unit:       sp.unit,
			Consumed:   sp.c,
			Target:     sp.t,
			Percentage: pct,
			Deficit:    def,
			IsLow:      sp.t > 0 && pct < 80.0,
		})
	}
	return out
}

func computeItemNutrients(food datasets.TKPIFood, grams float64) datasets.Nutrients {
	factor := grams / 100.0
	animalProt := 0.0
	if food.ProteinSource == "animal" {
		animalProt = food.ProteinG * factor
	}
	return roundNutrients(datasets.Nutrients{
		EnergyKcal:     food.EnergyKcal * factor,
		ProteinG:       food.ProteinG * factor,
		AnimalProteinG: animalProt,
		FatG:           food.FatG * factor,
		CarbsG:         food.CarbsG * factor,
		IronMg:         food.IronMg * factor,
		ZincMg:         food.ZincMg * factor,
		CalciumMg:      food.CalciumMg * factor,
		VitaminAMcg:    food.VitaminAMcg * factor,
		VitaminCMg:     food.VitaminCMg * factor,
	})
}

func addNutrients(a, b datasets.Nutrients) datasets.Nutrients {
	return datasets.Nutrients{
		EnergyKcal:     a.EnergyKcal + b.EnergyKcal,
		ProteinG:       a.ProteinG + b.ProteinG,
		AnimalProteinG: a.AnimalProteinG + b.AnimalProteinG,
		FatG:           a.FatG + b.FatG,
		CarbsG:         a.CarbsG + b.CarbsG,
		IronMg:         a.IronMg + b.IronMg,
		ZincMg:         a.ZincMg + b.ZincMg,
		CalciumMg:      a.CalciumMg + b.CalciumMg,
		VitaminAMcg:    a.VitaminAMcg + b.VitaminAMcg,
		VitaminCMg:     a.VitaminCMg + b.VitaminCMg,
	}
}

func roundNutrients(n datasets.Nutrients) datasets.Nutrients {
	r := func(v float64) float64 { return math.Round(v*100) / 100 }
	return datasets.Nutrients{
		EnergyKcal:     r(n.EnergyKcal),
		ProteinG:       r(n.ProteinG),
		AnimalProteinG: r(n.AnimalProteinG),
		FatG:           r(n.FatG),
		CarbsG:         r(n.CarbsG),
		IronMg:         r(n.IronMg),
		ZincMg:         r(n.ZincMg),
		CalciumMg:      r(n.CalciumMg),
		VitaminAMcg:    r(n.VitaminAMcg),
		VitaminCMg:     r(n.VitaminCMg),
	}
}

var numUnitRe = regexp.MustCompile(`(?i)(\d+(?:[.,]\d+)?)\s*(sdm|sdt|potong|ptg|butir|btr|buah|bh|mangkuk|mangkok|gelas|genggam|lembar|ekor|porsi|gram|gr|g|ml)\b`)

func fallbackParseText(raw string) []groq.ParsedFoodItem {
	sep := regexp.MustCompile(`[,+\n]| dan `)
	parts := sep.Split(raw, -1)
	var items []groq.ParsedFoodItem
	for _, p := range parts {
		clean := strings.TrimSpace(p)
		if clean == "" {
			continue
		}
		amount := 1.0
		unit := "porsi"
		name := clean
		if m := numUnitRe.FindStringSubmatch(clean); len(m) == 3 {
			if val, err := strconv.ParseFloat(strings.ReplaceAll(m[1], ",", "."), 64); err == nil {
				amount = val
			}
			unit = strings.ToLower(m[2])
			name = strings.TrimSpace(numUnitRe.ReplaceAllString(clean, ""))
		}
		if name == "" {
			name = clean
		}
		items = append(items, groq.ParsedFoodItem{Name: name, Amount: amount, Unit: unit})
	}
	return items
}

func parseLogDate(child sqlc.Child, raw string) (time.Time, error) {
	d, err := time.Parse("2006-01-02", raw)
	if err != nil {
		return time.Time{}, ErrInvalidDate
	}
	birth := time.Date(child.BirthDate.Time.Year(), child.BirthDate.Time.Month(), child.BirthDate.Time.Day(), 0, 0, 0, 0, time.UTC)
	d = time.Date(d.Year(), d.Month(), d.Day(), 0, 0, 0, 0, time.UTC)
	wib := time.FixedZone("WIB", 7*60*60)
	now := time.Now().In(wib)
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
	if d.Before(birth) || d.After(today) {
		return time.Time{}, ErrInvalidDate
	}
	return d, nil
}

func toDTO(r sqlc.FoodLog) FoodLogDTO {
	var items []FoodLogItem
	var total datasets.Nutrients
	_ = json.Unmarshal(r.Items, &items)
	_ = json.Unmarshal(r.TotalNutrients, &total)
	if items == nil {
		items = []FoodLogItem{}
	}
	return FoodLogDTO{
		ID:             r.ID,
		ChildID:        r.ChildID,
		LoggedDate:     r.LoggedDate.Time.Format("2006-01-02"),
		MealTime:       r.MealTime,
		RawText:        r.RawText,
		Items:          items,
		TotalNutrients: total,
		CreatedAt:      r.CreatedAt.Time,
	}
}
