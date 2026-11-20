package menu

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"sort"
	"strings"
	"time"

	"github.com/Geazyz/geazy-backend/internal/clients/groq"
	"github.com/Geazyz/geazy-backend/internal/datasets"
	"github.com/Geazyz/geazy-backend/internal/db/sqlc"
	"github.com/Geazyz/geazy-backend/internal/disclaimer"
	"github.com/Geazyz/geazy-backend/internal/modules/children"
	"github.com/Geazyz/geazy-backend/internal/modules/nutrilog"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

var (
	ErrChildNotFound    = errors.New("child not found")
	ErrRecipeNotFound   = errors.New("recipe not found")
	ErrUnsafeForAge     = errors.New("recipe is not safe for child age")
	ErrInvalidPantryKey = errors.New("pantry contains an unknown ingredient key")
	ErrInvalidDate      = errors.New("date must be YYYY-MM-DD, on or after the child's birth date, and not in the future")
	ErrNotMPASIEligible = errors.New("child is outside the supported MPASI age range (6–59 months)")
	ErrInvalidPortion   = errors.New("portion must be greater than 0 and at most 3")

	// Aliases for errors produced by the nutrition service.
	ErrAgeOutOfRange = nutrilog.ErrAgeOutOfRange
	ErrInvalidItem   = nutrilog.ErrInvalidItem
)

type Service struct {
	q        sqlc.Querier
	store    *datasets.Store
	groq     *groq.Client
	nutriSvc *nutrilog.Service
}

func NewService(q sqlc.Querier, store *datasets.Store, groqClient *groq.Client, nutriSvc *nutrilog.Service) *Service {
	return &Service{
		q:        q,
		store:    store,
		groq:     groqClient,
		nutriSvc: nutriSvc,
	}
}

func (s *Service) ListIngredients() []datasets.HouseholdIngredient {
	return s.store.HouseholdIngredients
}

func (s *Service) SavePantry(ctx context.Context, userID, childID uuid.UUID, keys []string) ([]string, error) {
	if _, err := s.q.GetChildByID(ctx, sqlc.GetChildByIDParams{ID: childID, UserID: userID}); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrChildNotFound
		}
		return nil, err
	}
	if len(keys) > 100 {
		return nil, ErrInvalidPantryKey
	}
	known := make(map[string]struct{}, len(s.store.HouseholdIngredients))
	for _, ingredient := range s.store.HouseholdIngredients {
		known[ingredient.IngredientKey] = struct{}{}
	}
	seen := make(map[string]struct{}, len(keys))
	clean := make([]string, 0, len(keys))
	for _, key := range keys {
		key = strings.TrimSpace(key)
		if _, ok := known[key]; !ok {
			return nil, fmt.Errorf("%w: %q", ErrInvalidPantryKey, key)
		}
		if _, duplicate := seen[key]; duplicate {
			continue
		}
		seen[key] = struct{}{}
		clean = append(clean, key)
	}
	keys = clean
	b, err := json.Marshal(keys)
	if err != nil {
		return nil, fmt.Errorf("encode pantry: %w", err)
	}
	row, err := s.q.UpsertHouseholdPantry(ctx, sqlc.UpsertHouseholdPantryParams{
		ChildID:        childID,
		IngredientKeys: b,
	})
	if err != nil {
		return nil, err
	}
	var out []string
	_ = json.Unmarshal(row.IngredientKeys, &out)
	if out == nil {
		out = []string{}
	}
	return out, nil
}

func (s *Service) GetPantry(ctx context.Context, userID, childID uuid.UUID) ([]string, error) {
	if _, err := s.q.GetChildByID(ctx, sqlc.GetChildByIDParams{ID: childID, UserID: userID}); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrChildNotFound
		}
		return nil, err
	}
	row, err := s.q.GetHouseholdPantry(ctx, childID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return []string{}, nil
		}
		return nil, err
	}
	var out []string
	_ = json.Unmarshal(row.IngredientKeys, &out)
	if out == nil {
		out = []string{}
	}
	return out, nil
}

func (s *Service) Recommend(ctx context.Context, userID, childID uuid.UUID, req RecommendMenuRequest) (*RecommendMenuResponse, error) {
	dateStr := strings.TrimSpace(req.Date)
	if dateStr == "" {
		dateStr = todayInJakarta().Format("2006-01-02")
	}

	pantryKeys := req.IngredientKeys
	if len(pantryKeys) == 0 {
		var err error
		pantryKeys, err = s.GetPantry(ctx, userID, childID)
		if err != nil {
			return nil, err
		}
	} else {
		if _, err := s.SavePantry(ctx, userID, childID, pantryKeys); err != nil {
			return nil, err
		}
	}
	pantrySet := make(map[string]struct{}, len(pantryKeys))
	for _, k := range pantryKeys {
		pantrySet[k] = struct{}{}
	}

	summary, err := s.nutriSvc.GetDailySummary(ctx, userID, childID, dateStr)
	if err != nil {
		return nil, err
	}

	growthRecords, _ := s.q.ListGrowthRecordsByChild(ctx, childID)
	riskLevel := "GREEN"
	if len(growthRecords) > 0 {
		riskLevel = growthRecords[0].RiskLevel
	}
	priorityBoosted := riskLevel == "YELLOW" || riskLevel == "RED"

	ageMonths := summary.AgeMonths
	if ageMonths < 6 {
		return &RecommendMenuResponse{
			AgeMonths:       ageMonths,
			GrowthRiskLevel: riskLevel,
			PriorityBoosted: priorityBoosted,
			LowNutrients:    summary.LowNutrients,
			Recommendations: []RecommendedRecipeDTO{},
			Disclaimer:      disclaimer.Medical,
		}, nil
	}

	deficits := make(map[string]float64)
	for _, p := range summary.Progress {
		deficits[p.Key] = p.Deficit
	}

	energyWeight := 1.0
	animalWeight := 1.2
	if riskLevel == "YELLOW" {
		energyWeight = 1.5
		animalWeight = 1.8
	} else if riskLevel == "RED" {
		energyWeight = 2.0
		animalWeight = 2.5
	}

	var candidates []RecommendedRecipeDTO
	for _, r := range s.store.Recipes {
		if req.MealType != "" && req.MealType != "all" && r.MealType != req.MealType {
			continue
		}
		safe, _ := s.store.IsRecipeSafeForAge(r, ageMonths)
		if !safe {
			continue
		}

		var matched, missing []string
		for _, ing := range r.Ingredients {
			if _, ok := pantrySet[ing.IngredientKey]; ok {
				matched = append(matched, ing.DisplayName)
			} else {
				missing = append(missing, ing.DisplayName)
			}
		}

		pantryRatio := 1.0
		if len(r.Ingredients) > 0 {
			pantryRatio = float64(len(matched)) / float64(len(r.Ingredients))
		}

		gapPct, weightedGapScore := scoreRecipeAgainstDeficits(r.BaseNutrients, deficits, energyWeight, animalWeight)
		totalScore := (pantryRatio * 60.0) + (weightedGapScore * 40.0)

		candidates = append(candidates, RecommendedRecipeDTO{
			RecipeID:           r.RecipeID,
			Title:              r.Title,
			MealType:           r.MealType,
			Texture:            r.Texture,
			MinAgeMonths:       r.MinAgeMonths,
			MaxAgeMonths:       r.MaxAgeMonths,
			Tags:               r.Tags,
			Score:              math.Round(totalScore*10) / 10,
			GapClosedPercent:   gapPct,
			MatchedIngredients: matched,
			MissingIngredients: missing,
			Ingredients:        r.Ingredients,
			BaseNutrients:      r.BaseNutrients,
		})
	}

	sort.Slice(candidates, func(i, j int) bool {
		if len(candidates[i].MissingIngredients) == 0 && len(candidates[j].MissingIngredients) > 0 {
			return true
		}
		if len(candidates[j].MissingIngredients) == 0 && len(candidates[i].MissingIngredients) > 0 {
			return false
		}
		return candidates[i].Score > candidates[j].Score
	})

	if len(candidates) > 3 {
		candidates = candidates[:3]
	}

	var suggestedAddOns []string
	if len(candidates) > 0 && len(candidates[0].MissingIngredients) > 0 {
		for i, m := range candidates[0].MissingIngredients {
			if i >= 2 {
				break
			}
			suggestedAddOns = append(suggestedAddOns, m)
		}
	}

	return &RecommendMenuResponse{
		AgeMonths:       ageMonths,
		GrowthRiskLevel: riskLevel,
		PriorityBoosted: priorityBoosted,
		LowNutrients:    summary.LowNutrients,
		Recommendations: candidates,
		SuggestedAddOns: suggestedAddOns,
		Disclaimer:      disclaimer.Medical,
	}, nil
}

func (s *Service) GetRecipeDetail(ctx context.Context, userID uuid.UUID, childID *uuid.UUID, recipeID string) (*RecipeDetailDTO, error) {
	recipe, ok := s.store.RecipesByID[recipeID]
	if !ok {
		return nil, ErrRecipeNotFound
	}

	ageMonths := recipe.MinAgeMonths
	if childID != nil {
		child, err := s.q.GetChildByID(ctx, sqlc.GetChildByIDParams{ID: *childID, UserID: userID})
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return nil, ErrChildNotFound
			}
			return nil, err
		}
		_, ageMonths = children.CalculateAgeOnDate(child.BirthDate.Time, todayInJakarta())
		if safe, _ := s.store.IsRecipeSafeForAge(recipe, ageMonths); !safe {
			return nil, ErrUnsafeForAge
		}
	}

	textureRule, _ := s.store.GetTextureForAge(ageMonths)
	textureLabel := textureRule.TextureLabel
	if textureLabel == "" {
		textureLabel = recipe.Texture
	}

	steps := recipe.BaseSteps
	stepsSource := "base_dataset"
	if groqSteps, err := s.groq.GenerateFriendlySteps(ctx, recipe.Title, ageMonths, textureLabel, recipe.BaseSteps); err == nil && len(groqSteps) > 0 {
		steps = groqSteps
		stepsSource = "groq"
	}

	return &RecipeDetailDTO{
		RecipeID:      recipe.RecipeID,
		Title:         recipe.Title,
		MealType:      recipe.MealType,
		TextureCode:   textureRule.TextureCode,
		TextureLabel:  textureLabel,
		MinAgeMonths:  recipe.MinAgeMonths,
		MaxAgeMonths:  recipe.MaxAgeMonths,
		Tags:          recipe.Tags,
		Ingredients:   recipe.Ingredients,
		Steps:         steps,
		StepsSource:   stepsSource,
		BaseNutrients: recipe.BaseNutrients,
		Disclaimer:    disclaimer.Medical,
	}, nil
}

func (s *Service) LogRecipe(ctx context.Context, userID, childID uuid.UUID, recipeID string, req LogRecipeRequest) (*nutrilog.FoodLogDTO, error) {
	recipe, ok := s.store.RecipesByID[recipeID]
	if !ok {
		return nil, ErrRecipeNotFound
	}
	child, err := s.q.GetChildByID(ctx, sqlc.GetChildByIDParams{ID: childID, UserID: userID})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrChildNotFound
		}
		return nil, err
	}
	loggedDate := strings.TrimSpace(req.LoggedDate)
	if loggedDate == "" {
		loggedDate = todayInJakarta().Format("2006-01-02")
	}
	loggedDateParsed, err := time.Parse("2006-01-02", loggedDate)
	if err != nil {
		return nil, ErrInvalidDate
	}
	birth := time.Date(child.BirthDate.Time.Year(), child.BirthDate.Time.Month(), child.BirthDate.Time.Day(), 0, 0, 0, 0, time.UTC)
	loggedDateParsed = time.Date(loggedDateParsed.Year(), loggedDateParsed.Month(), loggedDateParsed.Day(), 0, 0, 0, 0, time.UTC)
	if loggedDateParsed.Before(birth) || loggedDateParsed.After(todayInJakarta()) {
		return nil, ErrInvalidDate
	}
	_, ageMonths := children.CalculateAgeOnDate(child.BirthDate.Time, loggedDateParsed)
	if ageMonths < 6 || ageMonths > 59 {
		return nil, ErrNotMPASIEligible
	}
	if safe, reason := s.store.IsRecipeSafeForAge(recipe, ageMonths); !safe {
		return nil, fmt.Errorf("%w: %s", ErrUnsafeForAge, reason)
	}

	portion := req.Portion
	if portion <= 0 {
		portion = 1.0
	}
	if math.IsNaN(portion) || math.IsInf(portion, 0) || portion > 3 {
		return nil, ErrInvalidPortion
	}

	items := make([]nutrilog.FoodLogItem, len(recipe.Ingredients))
	for i, ing := range recipe.Ingredients {
		items[i] = nutrilog.FoodLogItem{
			TKPIFoodID: ing.TKPIFoodID,
			InputName:  ing.DisplayName,
			Amount:     portion,
			Unit:       ing.URTUnit,
			Grams:      math.Round(ing.Grams*portion*10) / 10,
		}
	}

	return s.nutriSvc.CreateLog(ctx, userID, childID, nutrilog.CreateFoodLogRequest{
		LoggedDate: loggedDate,
		MealTime:   req.MealTime,
		RawText:    "Resep G-Menu: " + recipe.Title,
		Items:      items,
	})
}

func todayInJakarta() time.Time {
	wib := time.FixedZone("WIB", 7*60*60)
	now := time.Now().In(wib)
	return time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
}

func scoreRecipeAgainstDeficits(n datasets.Nutrients, deficits map[string]float64, energyWeight, animalWeight float64) (gapClosedPct float64, weightedScore float64) {
	checks := []struct {
		key    string
		val    float64
		weight float64
	}{
		{"energy_kcal", n.EnergyKcal, energyWeight},
		{"protein_g", n.ProteinG, 1.0},
		{"animal_protein_g", n.AnimalProteinG, animalWeight},
		{"iron_mg", n.IronMg, 1.5},
		{"zinc_mg", n.ZincMg, 1.3},
		{"calcium_mg", n.CalciumMg, 1.0},
	}

	var sumRatio, sumWeight, rawClosed float64
	var activeCount int
	for _, ch := range checks {
		def := deficits[ch.key]
		if def <= 0 {
			continue
		}
		activeCount++
		closed := math.Min(1.0, ch.val/def)
		rawClosed += closed
		sumRatio += closed * ch.weight
		sumWeight += ch.weight
	}
	if activeCount == 0 {
		return 100.0, 1.0
	}
	return math.Round((rawClosed/float64(activeCount))*1000) / 10, sumRatio / sumWeight
}
