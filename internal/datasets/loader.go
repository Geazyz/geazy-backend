package datasets

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"unicode"
)

type Nutrients struct {
	EnergyKcal     float64 `json:"energy_kcal"`
	ProteinG       float64 `json:"protein_g"`
	AnimalProteinG float64 `json:"animal_protein_g"`
	FatG           float64 `json:"fat_g"`
	CarbsG         float64 `json:"carbs_g"`
	IronMg         float64 `json:"iron_mg"`
	ZincMg         float64 `json:"zinc_mg"`
	CalciumMg      float64 `json:"calcium_mg"`
	VitaminAMcg    float64 `json:"vitamin_a_mcg"`
	VitaminCMg     float64 `json:"vitamin_c_mg"`
}

type WHOSeries struct {
	Indicator string       `json:"indicator"`
	Sex       string       `json:"sex"`
	XAxis     string       `json:"x_axis"`
	Start     float64      `json:"start"`
	Step      float64      `json:"step"`
	Count     int          `json:"count"`
	LMS       [][3]float64 `json:"lms"`
}

type WHOStandards struct {
	Source string               `json:"source"`
	WFA    map[string]WHOSeries `json:"wfa"`
	LHFA   map[string]WHOSeries `json:"lhfa"`
	WFL    map[string]WHOSeries `json:"wfl"`
	WFH    map[string]WHOSeries `json:"wfh"`
}

type TKPIFood struct {
	FoodID             string   `json:"food_id"`
	Name               string   `json:"name"`
	NameNormalized     string   `json:"name_normalized"`
	LatinName          string   `json:"latin_name,omitempty"`
	Category           string   `json:"category"`
	CategoryNormalized string   `json:"category_normalized"`
	FoodType           string   `json:"food_type,omitempty"` // "Mentah" / "Olahan"
	ProteinSource      string   `json:"protein_source"`
	EnergyKcal         float64  `json:"energy_kcal"`
	ProteinG           float64  `json:"protein_g"`
	FatG               float64  `json:"fat_g"`
	CarbsG             float64  `json:"carbs_g"`
	FiberG             float64  `json:"fiber_g"`
	IronMg             float64  `json:"iron_mg"`
	ZincMg             float64  `json:"zinc_mg"`
	CalciumMg          float64  `json:"calcium_mg"`
	VitaminAMcg        float64  `json:"vitamin_a_mcg"`
	VitaminCMg         float64  `json:"vitamin_c_mg"`
	UnitBasis          string   `json:"unit_basis"`
	LegacyOverlay      []string `json:"legacy_overlay,omitempty"`
}

type AKGNutrientTarget struct {
	EnergyKcal        float64 `json:"energy_kcal"`
	ProteinG          float64 `json:"protein_g"`
	AnimalProteinMinG float64 `json:"animal_protein_min_g"`
	FatG              float64 `json:"fat_g"`
	CarbsG            float64 `json:"carbs_g"`
	IronMg            float64 `json:"iron_mg"`
	ZincMg            float64 `json:"zinc_mg"`
	CalciumMg         float64 `json:"calcium_mg"`
	VitaminAMcg       float64 `json:"vitamin_a_mcg"`
	VitaminCMg        float64 `json:"vitamin_c_mg"`
}

type AKGBracket struct {
	ID                     string            `json:"id"`
	Label                  string            `json:"label"`
	MinAgeMonths           int               `json:"min_age_months"`
	MaxAgeMonths           int               `json:"max_age_months"`
	MPASIAllowed           bool              `json:"mpasi_allowed"`
	MealFrequency          string            `json:"meal_frequency,omitempty"`
	PortionPerMealSDM      string            `json:"portion_per_meal_sdm,omitempty"`
	TotalAKG               AKGNutrientTarget `json:"total_akg"`
	MPASITargetIfBreastfed AKGNutrientTarget `json:"mpasi_target_if_breastfed"`
}

type AKGTargets struct {
	Source   string       `json:"source"`
	Notes    string       `json:"notes"`
	Brackets []AKGBracket `json:"brackets"`
}

type URTConversions struct {
	Source              string                        `json:"source"`
	UnitAliases         map[string]string             `json:"unit_aliases"`
	DefaultGramsPerUnit map[string]float64            `json:"default_grams_per_unit"`
	FoodSpecificGrams   map[string]map[string]float64 `json:"food_specific_grams"`
}

type TextureRule struct {
	MinAgeMonths int    `json:"min_age_months"`
	MaxAgeMonths int    `json:"max_age_months"`
	TextureCode  string `json:"texture_code"`
	TextureLabel string `json:"texture_label"`
	Guidance     string `json:"guidance"`
}

type BannedIngredientRule struct {
	Keyword          string   `json:"keyword"`
	Aliases          []string `json:"aliases"`
	MinSafeAgeMonths int      `json:"min_safe_age_months"`
	Reason           string   `json:"reason"`
	Severity         string   `json:"severity"`
}

type AgeSafetyRules struct {
	Source            string                 `json:"source"`
	TexturesByAge     []TextureRule          `json:"textures_by_age"`
	BannedIngredients []BannedIngredientRule `json:"banned_ingredients"`
}

type HouseholdIngredient struct {
	IngredientKey string   `json:"ingredient_key"`
	DisplayName   string   `json:"display_name"`
	Category      string   `json:"category"`
	TKPIFoodID    string   `json:"tkpi_food_id"`
	TKPIFoodName  string   `json:"tkpi_food_name"`
	Synonyms      []string `json:"synonyms"`
}

type RecipeIngredient struct {
	IngredientKey string  `json:"ingredient_key"`
	TKPIFoodID    string  `json:"tkpi_food_id"`
	DisplayName   string  `json:"display_name"`
	AmountURT     string  `json:"amount_urt"`
	URTUnit       string  `json:"urt_unit"`
	Grams         float64 `json:"grams"`
}

type MPASIRecipe struct {
	RecipeID      string             `json:"recipe_id"`
	Title         string             `json:"title"`
	MinAgeMonths  int                `json:"min_age_months"`
	MaxAgeMonths  int                `json:"max_age_months"`
	Texture       string             `json:"texture"`
	MealType      string             `json:"meal_type"`
	BannedUnder12 bool               `json:"banned_under_12m"`
	Tags          []string           `json:"tags"`
	Ingredients   []RecipeIngredient `json:"ingredients"`
	BaseSteps     []string           `json:"base_steps"`
	BaseNutrients Nutrients          `json:"base_nutrients"`
}

type Store struct {
	WHO                  WHOStandards
	TKPI                 []TKPIFood
	TKPIByID             map[string]TKPIFood
	AKG                  AKGTargets
	URT                  URTConversions
	Safety               AgeSafetyRules
	HouseholdIngredients []HouseholdIngredient
	Recipes              []MPASIRecipe
	RecipesByID          map[string]MPASIRecipe
	GrowthModel          GrowthModel
}

func Load(dir string) (*Store, error) {
	s := &Store{
		TKPIByID:    make(map[string]TKPIFood),
		RecipesByID: make(map[string]MPASIRecipe),
	}

	if err := readJSON(filepath.Join(dir, "who_lms_standards.json"), &s.WHO); err != nil {
		return nil, err
	}
	if err := readJSON(filepath.Join(dir, "tkpi_foods.json"), &s.TKPI); err != nil {
		return nil, err
	}
	for _, f := range s.TKPI {
		s.TKPIByID[f.FoodID] = f
	}
	if err := readJSON(filepath.Join(dir, "akg_targets.json"), &s.AKG); err != nil {
		return nil, err
	}
	if err := readJSON(filepath.Join(dir, "urt_conversions.json"), &s.URT); err != nil {
		return nil, err
	}
	if err := readJSON(filepath.Join(dir, "age_safety_rules.json"), &s.Safety); err != nil {
		return nil, err
	}
	if err := readJSON(filepath.Join(dir, "household_ingredients.json"), &s.HouseholdIngredients); err != nil {
		return nil, err
	}
	if err := readJSON(filepath.Join(dir, "mpasi_recipes.json"), &s.Recipes); err != nil {
		return nil, err
	}
	for _, r := range s.Recipes {
		s.RecipesByID[r.RecipeID] = r
	}
	if err := readJSON(filepath.Join(dir, "growth_early_warning_model.json"), &s.GrowthModel); err != nil {
		return nil, err
	}

	if err := s.validate(); err != nil {
		return nil, err
	}
	return s, nil
}

func readJSON(path string, dst any) error {
	raw, err := os.ReadFile(path)
	if err != nil {
		return fmt.Errorf("read dataset %s: %w", path, err)
	}
	if err := json.Unmarshal(raw, dst); err != nil {
		return fmt.Errorf("parse dataset %s: %w", path, err)
	}
	return nil
}

// CalculateZScore computes WHO LMS Z-score with linear interpolation across x.
func (s *Store) CalculateZScore(indicator, sex string, x, measurement float64) (float64, error) {
	if math.IsNaN(x) || math.IsInf(x, 0) || math.IsNaN(measurement) || math.IsInf(measurement, 0) {
		return 0, fmt.Errorf("invalid numeric input for WHO z-score")
	}
	if measurement <= 0 {
		return 0, fmt.Errorf("measurement must be greater than zero")
	}

	var seriesMap map[string]WHOSeries
	switch indicator {
	case "wfa":
		seriesMap = s.WHO.WFA
	case "lhfa":
		seriesMap = s.WHO.LHFA
	case "wfl":
		seriesMap = s.WHO.WFL
	case "wfh":
		seriesMap = s.WHO.WFH
	default:
		return 0, fmt.Errorf("unknown WHO indicator: %s", indicator)
	}

	series, ok := seriesMap[sex]
	if !ok || len(series.LMS) == 0 {
		return 0, fmt.Errorf("missing WHO series for %s/%s", indicator, sex)
	}
	if series.Step <= 0 {
		return 0, fmt.Errorf("invalid WHO series step for %s/%s", indicator, sex)
	}

	maxX := series.Start + float64(len(series.LMS)-1)*series.Step
	// Clamp x to reference range instead of crashing so edge cases calculate gracefully
	x = math.Max(series.Start, math.Min(maxX, x))
	pos := (x - series.Start) / series.Step
	idx0 := int(math.Floor(pos))
	if idx0 < 0 {
		idx0 = 0
	}
	if idx0 >= len(series.LMS) {
		idx0 = len(series.LMS) - 1
	}
	idx1 := idx0 + 1
	if idx1 >= len(series.LMS) {
		idx1 = len(series.LMS) - 1
	}
	frac := pos - float64(idx0)
	if idx1 == idx0 {
		frac = 0
	}

	l := series.LMS[idx0][0] + frac*(series.LMS[idx1][0]-series.LMS[idx0][0])
	m := series.LMS[idx0][1] + frac*(series.LMS[idx1][1]-series.LMS[idx0][1])
	sv := series.LMS[idx0][2] + frac*(series.LMS[idx1][2]-series.LMS[idx0][2])

	if m <= 0 || sv <= 0 || measurement <= 0 {
		return 0, fmt.Errorf("invalid LMS or measurement values")
	}

	var z float64
	if math.Abs(l) < 1e-6 {
		z = math.Log(measurement/m) / sv
	} else {
		z = (math.Pow(measurement/m, l) - 1.0) / (l * sv)
	}

	// WHO 2006 restricted z-score adjustment for |z| > 3
	if z > 3.0 {
		sd3pos := m * math.Pow(1.0+l*sv*3.0, 1.0/l)
		sd2pos := m * math.Pow(1.0+l*sv*2.0, 1.0/l)
		sd23pos := sd3pos - sd2pos
		if sd23pos > 0 {
			z = 3.0 + (measurement-sd3pos)/sd23pos
		}
	} else if z < -3.0 {
		sd3neg := m * math.Pow(1.0+l*sv*(-3.0), 1.0/l)
		sd2neg := m * math.Pow(1.0+l*sv*(-2.0), 1.0/l)
		sd23neg := sd2neg - sd3neg
		if sd23neg > 0 {
			z = -3.0 + (measurement-sd3neg)/sd23neg
		}
	}

	return math.Round(z*100) / 100, nil
}

func (s *Store) SearchTKPI(query string, limit int) []TKPIFood {
	q := strings.ToLower(strings.TrimSpace(query))
	if q == "" {
		return nil
	}
	if limit <= 0 {
		limit = 15
	}
	if limit > 50 {
		limit = 50
	}

	type scored struct {
		food  TKPIFood
		score int
	}
	var hits []scored
	tokens := searchTokens(q)
	if len(tokens) == 0 {
		return nil
	}

	for _, f := range s.TKPI {
		name := f.NameNormalized
		nameTokens := searchTokens(name)

		score := 0
		if name == q {
			score = 250
		} else if hasWordPhrase(name, q) {
			// Whole-word phrase: "ayam" matches "ayam kampung" but never "bayam".
			score = 170
			if strings.HasPrefix(name, q+" ") {
				score += 30
			}
		} else {
			matched := 0
			for _, token := range tokens {
				for _, nameToken := range nameTokens {
					if nameToken == token {
						matched++
						break
					}
					if len(token) >= 3 && strings.HasPrefix(nameToken, token) {
						matched++
						break
					}
				}
			}
			if matched == len(tokens) {
				score = 90 + matched*10
			}
		}
		if score > 0 {
			hits = append(hits, scored{food: f, score: score})
		}
	}

	sort.Slice(hits, func(i, j int) bool {
		if hits[i].score != hits[j].score {
			return hits[i].score > hits[j].score
		}
		if len(hits[i].food.Name) != len(hits[j].food.Name) {
			return len(hits[i].food.Name) < len(hits[j].food.Name)
		}
		return hits[i].food.FoodID < hits[j].food.FoodID
	})

	if len(hits) > limit {
		hits = hits[:limit]
	}
	out := make([]TKPIFood, len(hits))
	for i, h := range hits {
		out[i] = h.food
	}
	return out
}

func searchTokens(s string) []string {
	return strings.FieldsFunc(strings.ToLower(s), func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r)
	})
}

// hasWordPhrase reports whether phrase occurs in name on token boundaries, so
// "ayam" does not match "bayam".
func hasWordPhrase(name, phrase string) bool {
	if phrase == "" {
		return false
	}
	offset := 0
	for {
		idx := strings.Index(name[offset:], phrase)
		if idx < 0 {
			return false
		}
		idx += offset
		beforeOK := idx == 0 || !isWordRune(rune(name[idx-1]))
		end := idx + len(phrase)
		afterOK := end == len(name) || !isWordRune(rune(name[end]))
		if beforeOK && afterOK {
			return true
		}
		offset = idx + 1
		if offset >= len(name) {
			return false
		}
	}
}

func isWordRune(r rune) bool {
	return unicode.IsLetter(r) || unicode.IsDigit(r)
}

func (s *Store) FindBestTKPIMatch(name string) *TKPIFood {
	norm := strings.ToLower(strings.TrimSpace(name))
	padded := " " + norm + " "

	// Pass 1: exact synonym match
	for _, ing := range s.HouseholdIngredients {
		for _, syn := range ing.Synonyms {
			if norm == syn {
				if f, ok := s.TKPIByID[ing.TKPIFoodID]; ok {
					return &f
				}
			}
		}
	}

	// Pass 2: word-boundary synonym match (longest synonym first so "hati ayam" beats "ayam")
	var bestFood *TKPIFood
	bestLen := 0
	for _, ing := range s.HouseholdIngredients {
		for _, syn := range ing.Synonyms {
			if len(syn) > bestLen && strings.Contains(padded, " "+syn+" ") {
				if f, ok := s.TKPIByID[ing.TKPIFoodID]; ok {
					copyF := f
					bestFood = &copyF
					bestLen = len(syn)
				}
			}
		}
	}
	if bestFood != nil {
		return bestFood
	}

	// Pass 3: TKPI full-text search
	hits := s.SearchTKPI(norm, 1)
	if len(hits) > 0 {
		return &hits[0]
	}
	return nil
}

func (s *Store) ConvertURTToGrams(foodName string, amount float64, unit string) (float64, string) {
	if amount <= 0 {
		amount = 1
	}
	u := strings.ToLower(strings.TrimSpace(unit))
	if mapped, ok := s.URT.UnitAliases[u]; ok {
		u = mapped
	}

	foodNorm := strings.ToLower(strings.TrimSpace(foodName))
	for foodKey, unitMap := range s.URT.FoodSpecificGrams {
		if strings.Contains(foodNorm, foodKey) {
			if g, ok := unitMap[u]; ok {
				return math.Round(amount*g*10) / 10, u
			}
		}
	}

	if g, ok := s.URT.DefaultGramsPerUnit[u]; ok {
		return math.Round(amount*g*10) / 10, u
	}
	// Unknown household units are treated as one generic portion instead of a
	// tablespoon: underestimating by ~6x is more dangerous than a conservative
	// portion estimate, and the value is still visible to the user for review.
	return math.Round(amount*100.0*10) / 10, u
}

func (s *Store) FindAKGTarget(ageMonths int, isBreastfeeding bool) (AKGBracket, AKGNutrientTarget, bool) {
	for _, b := range s.AKG.Brackets {
		if ageMonths >= b.MinAgeMonths && ageMonths <= b.MaxAgeMonths {
			if isBreastfeeding {
				return b, b.MPASITargetIfBreastfed, true
			}
			return b, b.TotalAKG, true
		}
	}
	return AKGBracket{}, AKGNutrientTarget{}, false
}

func (s *Store) GetAKGTarget(ageMonths int, isBreastfeeding bool) (AKGBracket, AKGNutrientTarget) {
	bracket, target, ok := s.FindAKGTarget(ageMonths, isBreastfeeding)
	if ok {
		return bracket, target
	}
	if len(s.AKG.Brackets) == 0 {
		return AKGBracket{}, AKGNutrientTarget{}
	}
	last := s.AKG.Brackets[len(s.AKG.Brackets)-1]
	if isBreastfeeding {
		return last, last.MPASITargetIfBreastfed
	}
	return last, last.TotalAKG
}

func (s *Store) GetTextureForAge(ageMonths int) (TextureRule, bool) {
	for _, t := range s.Safety.TexturesByAge {
		if ageMonths >= t.MinAgeMonths && ageMonths <= t.MaxAgeMonths {
			return t, true
		}
	}
	return TextureRule{}, false
}

func (s *Store) IsRecipeSafeForAge(r MPASIRecipe, ageMonths int) (bool, string) {
	if ageMonths < r.MinAgeMonths || ageMonths > r.MaxAgeMonths {
		return false, fmt.Sprintf("Usia anak (%d bulan) di luar rentang resep (%d-%d bulan)", ageMonths, r.MinAgeMonths, r.MaxAgeMonths)
	}
	if ageMonths < 12 && r.BannedUnder12 {
		return false, "Resep mengandung bahan yang tidak aman untuk bayi di bawah 12 bulan"
	}
	for _, ing := range r.Ingredients {
		nameLower := strings.ToLower(ing.DisplayName)
		for _, rule := range s.Safety.BannedIngredients {
			if ageMonths < rule.MinSafeAgeMonths {
				if strings.Contains(nameLower, rule.Keyword) {
					return false, rule.Reason
				}
				for _, alias := range rule.Aliases {
					if strings.Contains(nameLower, alias) {
						return false, rule.Reason
					}
				}
			}
		}
	}
	return true, ""
}
