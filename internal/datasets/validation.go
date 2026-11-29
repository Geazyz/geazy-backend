package datasets

import (
	"fmt"
	"math"
	"strings"
)

// validate fails fast when a dataset is incomplete or internally inconsistent.
// Deterministic nutrition and growth calculations are only as trustworthy as the
// reference tables behind them, so silently loading partial data is not allowed.
func (s *Store) validate() error {
	var problems []string
	add := func(format string, args ...any) {
		problems = append(problems, fmt.Sprintf(format, args...))
	}

	validateWHOSeries(s.WHO.WFA, "wfa", "day", 0, 1, 1857, add)
	validateWHOSeries(s.WHO.LHFA, "lhfa", "day", 0, 1, 1857, add)
	validateWHOSeries(s.WHO.WFL, "wfl", "length_cm", 45, 0.1, 651, add)
	validateWHOSeries(s.WHO.WFH, "wfh", "height_cm", 65, 0.1, 551, add)

	// Spot-check the WHO day-0 medians to catch columns being read in the wrong
	// order (a failure mode that still produces plausible-looking z-scores).
	checkMedian(s.WHO.WFA, "male", 0, 3.3464, add)
	checkMedian(s.WHO.WFA, "female", 0, 3.2322, add)
	checkMedian(s.WHO.LHFA, "male", 0, 49.8842, add)
	checkMedian(s.WHO.LHFA, "female", 0, 49.1477, add)

	if len(s.TKPI) < 1000 {
		add("tkpi_foods has %d records, expected at least 1000", len(s.TKPI))
	}
	seenFoods := make(map[string]struct{}, len(s.TKPI))
	for i, food := range s.TKPI {
		if food.FoodID == "" {
			add("tkpi_foods[%d] has an empty food_id", i)
			continue
		}
		if _, exists := seenFoods[food.FoodID]; exists {
			add("tkpi_foods has duplicate food_id %q", food.FoodID)
		}
		seenFoods[food.FoodID] = struct{}{}
		if strings.TrimSpace(food.Name) == "" {
			add("tkpi_foods %q has an empty name", food.FoodID)
		}
		for name, value := range map[string]float64{
			"energy_kcal": food.EnergyKcal, "protein_g": food.ProteinG, "fat_g": food.FatG,
			"carbs_g": food.CarbsG, "fiber_g": food.FiberG, "iron_mg": food.IronMg,
			"zinc_mg": food.ZincMg, "calcium_mg": food.CalciumMg,
			"vitamin_a_mcg": food.VitaminAMcg, "vitamin_c_mg": food.VitaminCMg,
		} {
			if !isFiniteNonNegative(value) {
				add("tkpi_foods %q has invalid %s=%v", food.FoodID, name, value)
			}
		}
	}

	if len(s.AKG.Brackets) == 0 {
		add("akg_targets has no brackets")
	}
	seenBrackets := make(map[string]struct{}, len(s.AKG.Brackets))
	for _, bracket := range s.AKG.Brackets {
		if bracket.ID == "" {
			add("akg_targets has a bracket with an empty id")
		}
		if _, exists := seenBrackets[bracket.ID]; exists {
			add("akg_targets has duplicate bracket id %q", bracket.ID)
		}
		seenBrackets[bracket.ID] = struct{}{}
		if bracket.MinAgeMonths < 0 || bracket.MaxAgeMonths < bracket.MinAgeMonths {
			add("akg_targets bracket %q has invalid age range %d-%d", bracket.ID, bracket.MinAgeMonths, bracket.MaxAgeMonths)
		}
		validateNutrientTarget(bracket.ID+"/total_akg", bracket.TotalAKG, add)
		validateNutrientTarget(bracket.ID+"/mpasi_target_if_breastfed", bracket.MPASITargetIfBreastfed, add)
	}
	for month := 0; month <= 59; month++ {
		matches := 0
		for _, bracket := range s.AKG.Brackets {
			if month >= bracket.MinAgeMonths && month <= bracket.MaxAgeMonths {
				matches++
			}
		}
		if matches != 1 {
			add("akg_targets has %d brackets covering age %d months, expected exactly 1", matches, month)
			break
		}
	}

	for unit, grams := range s.URT.DefaultGramsPerUnit {
		if unit == "" || !isFinitePositive(grams) {
			add("urt_conversions has invalid default for unit %q", unit)
		}
	}
	for alias, unit := range s.URT.UnitAliases {
		if _, ok := s.URT.DefaultGramsPerUnit[unit]; !ok {
			if _, specific := s.URT.FoodSpecificGrams[alias]; !specific {
				add("urt_conversions alias %q points to unknown unit %q", alias, unit)
			}
		}
	}

	for _, rule := range s.Safety.TexturesByAge {
		if rule.MinAgeMonths > rule.MaxAgeMonths {
			add("age_safety_rules has invalid texture range %d-%d", rule.MinAgeMonths, rule.MaxAgeMonths)
		}
	}
	for _, rule := range s.Safety.BannedIngredients {
		if rule.Keyword == "" || rule.MinSafeAgeMonths < 0 {
			add("age_safety_rules has an invalid banned ingredient rule")
		}
	}

	householdByKey := make(map[string]HouseholdIngredient, len(s.HouseholdIngredients))
	for _, ingredient := range s.HouseholdIngredients {
		if ingredient.IngredientKey == "" {
			add("household_ingredients has an empty ingredient_key")
			continue
		}
		if _, exists := householdByKey[ingredient.IngredientKey]; exists {
			add("household_ingredients has duplicate key %q", ingredient.IngredientKey)
		}
		householdByKey[ingredient.IngredientKey] = ingredient
		if _, ok := s.TKPIByID[ingredient.TKPIFoodID]; !ok {
			add("household_ingredients %q references unknown tkpi food %q", ingredient.IngredientKey, ingredient.TKPIFoodID)
		}
	}

	seenRecipes := make(map[string]struct{}, len(s.Recipes))
	for _, recipe := range s.Recipes {
		if recipe.RecipeID == "" {
			add("mpasi_recipes has a recipe with an empty id")
			continue
		}
		if _, exists := seenRecipes[recipe.RecipeID]; exists {
			add("mpasi_recipes has duplicate recipe id %q", recipe.RecipeID)
		}
		seenRecipes[recipe.RecipeID] = struct{}{}
		if recipe.MinAgeMonths < 0 || recipe.MaxAgeMonths < recipe.MinAgeMonths {
			add("mpasi_recipes %q has invalid age range %d-%d", recipe.RecipeID, recipe.MinAgeMonths, recipe.MaxAgeMonths)
		}
		if len(recipe.Ingredients) == 0 {
			add("mpasi_recipes %q has no ingredients", recipe.RecipeID)
		}

		var computed Nutrients
		for _, ingredient := range recipe.Ingredients {
			food, ok := s.TKPIByID[ingredient.TKPIFoodID]
			if !ok {
				add("mpasi_recipes %q references unknown tkpi food %q", recipe.RecipeID, ingredient.TKPIFoodID)
				continue
			}
			if !isFinitePositive(ingredient.Grams) {
				add("mpasi_recipes %q ingredient %q has invalid grams", recipe.RecipeID, ingredient.DisplayName)
				continue
			}
			if household, ok := householdByKey[ingredient.IngredientKey]; ok && household.TKPIFoodID != ingredient.TKPIFoodID {
				add("mpasi_recipes %q ingredient key %q maps to %q but household data maps to %q",
					recipe.RecipeID, ingredient.IngredientKey, ingredient.TKPIFoodID, household.TKPIFoodID)
			}
			computed = addRecipeNutrients(computed, food, ingredient.Grams)
		}
		computed = roundRecipeNutrients(computed)
		checkRecipeNutrients(recipe.RecipeID, recipe.BaseNutrients, computed, add)
	}

	validateGrowthModel(s.GrowthModel, add)

	if len(problems) > 0 {
		if len(problems) > 12 {
			problems = append(problems[:12], fmt.Sprintf("…and %d more problem(s)", len(problems)-12))
		}
		return fmt.Errorf("dataset validation failed: %s", strings.Join(problems, "; "))
	}
	return nil
}

func validateWHOSeries(seriesMap map[string]WHOSeries, indicator, xAxis string, start, step float64, minCount int, add func(string, ...any)) {
	for _, sex := range []string{"male", "female"} {
		series, ok := seriesMap[sex]
		if !ok {
			add("who_lms_standards is missing %s/%s", indicator, sex)
			continue
		}
		if series.Indicator == "" || series.XAxis != xAxis {
			add("who_lms_standards %s/%s has unexpected indicator/x_axis %q/%q", indicator, sex, series.Indicator, series.XAxis)
		}
		if math.Abs(series.Start-start) > 1e-9 || math.Abs(series.Step-step) > 1e-9 {
			add("who_lms_standards %s/%s has unexpected start/step %v/%v", indicator, sex, series.Start, series.Step)
		}
		if series.Count != len(series.LMS) {
			add("who_lms_standards %s/%s count=%d but has %d rows", indicator, sex, series.Count, len(series.LMS))
		}
		if len(series.LMS) < minCount {
			add("who_lms_standards %s/%s has %d rows, expected at least %d", indicator, sex, len(series.LMS), minCount)
		}
		for i, row := range series.LMS {
			if !isFinite(row[0]) || !isFinitePositive(row[1]) || !isFinitePositive(row[2]) {
				add("who_lms_standards %s/%s row %d has invalid LMS", indicator, sex, i)
				break
			}
		}
	}
}

func checkMedian(seriesMap map[string]WHOSeries, sex string, index int, expected float64, add func(string, ...any)) {
	series, ok := seriesMap[sex]
	if !ok || index >= len(series.LMS) {
		return
	}
	if math.Abs(series.LMS[index][1]-expected) > 0.01 {
		add("WHO %s/%s day/unit %d median is %v, expected %v", series.Indicator, sex, index, series.LMS[index][1], expected)
	}
}

func validateNutrientTarget(label string, target AKGNutrientTarget, add func(string, ...any)) {
	for name, value := range map[string]float64{
		"energy_kcal": target.EnergyKcal, "protein_g": target.ProteinG,
		"animal_protein_min_g": target.AnimalProteinMinG, "fat_g": target.FatG,
		"carbs_g": target.CarbsG, "iron_mg": target.IronMg, "zinc_mg": target.ZincMg,
		"calcium_mg": target.CalciumMg, "vitamin_a_mcg": target.VitaminAMcg,
		"vitamin_c_mg": target.VitaminCMg,
	} {
		if !isFiniteNonNegative(value) {
			add("akg_targets %s has invalid %s=%v", label, name, value)
		}
	}
}

func addRecipeNutrients(total Nutrients, food TKPIFood, grams float64) Nutrients {
	factor := grams / 100.0
	animal := 0.0
	if food.ProteinSource == "animal" {
		animal = food.ProteinG * factor
	}
	return Nutrients{
		EnergyKcal:     total.EnergyKcal + food.EnergyKcal*factor,
		ProteinG:       total.ProteinG + food.ProteinG*factor,
		AnimalProteinG: total.AnimalProteinG + animal,
		FatG:           total.FatG + food.FatG*factor,
		CarbsG:         total.CarbsG + food.CarbsG*factor,
		IronMg:         total.IronMg + food.IronMg*factor,
		ZincMg:         total.ZincMg + food.ZincMg*factor,
		CalciumMg:      total.CalciumMg + food.CalciumMg*factor,
		VitaminAMcg:    total.VitaminAMcg + food.VitaminAMcg*factor,
		VitaminCMg:     total.VitaminCMg + food.VitaminCMg*factor,
	}
}

func roundRecipeNutrients(n Nutrients) Nutrients {
	round := func(v float64) float64 { return math.Round(v*100) / 100 }
	return Nutrients{
		EnergyKcal: round(n.EnergyKcal), ProteinG: round(n.ProteinG), AnimalProteinG: round(n.AnimalProteinG),
		FatG: round(n.FatG), CarbsG: round(n.CarbsG), IronMg: round(n.IronMg), ZincMg: round(n.ZincMg),
		CalciumMg: round(n.CalciumMg), VitaminAMcg: round(n.VitaminAMcg), VitaminCMg: round(n.VitaminCMg),
	}
}

func checkRecipeNutrients(recipeID string, want, got Nutrients, add func(string, ...any)) {
	const tolerance = 0.11 // base dataset rounds each value to 2 decimals
	checks := []struct {
		name      string
		want, got float64
	}{
		{"energy_kcal", want.EnergyKcal, got.EnergyKcal},
		{"protein_g", want.ProteinG, got.ProteinG},
		{"animal_protein_g", want.AnimalProteinG, got.AnimalProteinG},
		{"fat_g", want.FatG, got.FatG},
		{"carbs_g", want.CarbsG, got.CarbsG},
		{"iron_mg", want.IronMg, got.IronMg},
		{"zinc_mg", want.ZincMg, got.ZincMg},
		{"calcium_mg", want.CalciumMg, got.CalciumMg},
		{"vitamin_a_mcg", want.VitaminAMcg, got.VitaminAMcg},
		{"vitamin_c_mg", want.VitaminCMg, got.VitaminCMg},
	}
	for _, check := range checks {
		if math.Abs(check.want-check.got) > tolerance {
			add("mpasi_recipes %q base_nutrients.%s is %v but TKPI ingredients compute to %v", recipeID, check.name, check.want, check.got)
		}
	}
}

func isFinite(value float64) bool {
	return !math.IsNaN(value) && !math.IsInf(value, 0)
}

func isFinitePositive(value float64) bool {
	return isFinite(value) && value > 0
}

func isFiniteNonNegative(value float64) bool {
	return isFinite(value) && value >= 0
}

func validateGrowthModel(m GrowthModel, add func(string, ...any)) {
	if len(m.Features) != 2 || m.Features[0] != "haz" || m.Features[1] != "waz" {
		add("growth_early_warning_model features must be [haz, waz], got %v", m.Features)
	}
	if len(m.Coefficients) != 2 || len(m.Centers) != 2 || len(m.Scales) != 2 {
		add("growth_early_warning_model coefficients/centers/scales must all have length 2")
		return
	}
	if !isFinite(m.Intercept) {
		add("growth_early_warning_model intercept is invalid: %v", m.Intercept)
	}
	for i := 0; i < 2; i++ {
		if !isFinite(m.Coefficients[i]) {
			add("growth_early_warning_model coefficient[%d] is invalid: %v", i, m.Coefficients[i])
		}
		if !isFinite(m.Centers[i]) {
			add("growth_early_warning_model center[%d] is invalid: %v", i, m.Centers[i])
		}
		if !isFinitePositive(m.Scales[i]) {
			add("growth_early_warning_model scale[%d] must be positive: %v", i, m.Scales[i])
		}
	}
	if !isFinite(m.RiskRules.ScoreYellow) || !isFinite(m.RiskRules.ScoreRed) ||
		m.RiskRules.ScoreYellow <= 0 || m.RiskRules.ScoreYellow >= m.RiskRules.ScoreRed || m.RiskRules.ScoreRed >= 1 {
		add("growth_early_warning_model risk_rules thresholds are invalid: yellow=%v red=%v", m.RiskRules.ScoreYellow, m.RiskRules.ScoreRed)
	}
}
