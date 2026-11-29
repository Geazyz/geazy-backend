package datasets

import (
	"math"
	"testing"
)

func TestLoadAndCalculations(t *testing.T) {
	store, err := Load("../../data/datasets")
	if err != nil {
		t.Fatalf("failed to load datasets: %v", err)
	}
	if len(store.TKPI) < 1000 {
		t.Fatalf("expected >1000 TKPI foods, got %d", len(store.TKPI))
	}
	if len(store.Recipes) < 15 {
		t.Fatalf("expected >=15 recipes, got %d", len(store.Recipes))
	}

	// WHO WFA male day 0 median is 3.3464 kg -> Z-score should be ~0.0
	z, err := store.CalculateZScore("wfa", "male", 0, 3.3464)
	if err != nil {
		t.Fatalf("CalculateZScore failed: %v", err)
	}
	if math.Abs(z) > 0.05 {
		t.Fatalf("expected z-score near 0.0, got %v", z)
	}

	// URT conversion: 3 sdm nasi tim -> 45g
	grams, unit := store.ConvertURTToGrams("nasi tim", 3, "sendok makan")
	if unit != "sdm" || grams != 45.0 {
		t.Fatalf("expected 45g sdm, got %vg %s", grams, unit)
	}

	// Age safety: honey banned under 12m
	unsafeRecipe := MPASIRecipe{
		RecipeID:     "test_honey",
		MinAgeMonths: 6,
		MaxAgeMonths: 23,
		Ingredients: []RecipeIngredient{
			{DisplayName: "Madu murni"},
		},
	}
	safe, _ := store.IsRecipeSafeForAge(unsafeRecipe, 9)
	if safe {
		t.Fatalf("expected honey recipe to be blocked at 9 months")
	}

	// TKPI matching: "bayam" must resolve to Bayam, segar (DR0008)
	// and "hati ayam" to Ayam, hati, segar (FR0007) from official panganku.org TKPI codes.
	bayam := store.FindBestTKPIMatch("bayam")
	if bayam == nil || bayam.FoodID != "DR0008" {
		t.Fatalf("expected bayam to match DR0008 (Bayam, segar), got %+v", bayam)
	}
	hati := store.FindBestTKPIMatch("hati ayam")
	if hati == nil || hati.FoodID != "FR0007" {
		t.Fatalf("expected hati ayam to match FR0007 (Ayam, hati, segar), got %+v", hati)
	}

	if !store.GrowthModel.IsLoaded() {
		t.Fatalf("expected growth early warning model to be loaded")
	}

	growthCases := []struct {
		name              string
		zTBU, zBBTB, zBBU float64
		wantLevel         string
		wantScore         *float64
	}{
		{"normal", -0.40, 0.20, 0.10, "GREEN", ptrFloat64(0.0196)},
		{"approaching_stunting", -1.70, -0.80, -1.57, "YELLOW", ptrFloat64(0.3938)},
		{"high_risk", -1.90, -1.30, -2.20, "RED", ptrFloat64(0.5834)},
		{"already_stunted", -2.30, -0.50, -1.80, "RED", nil},
	}
	for _, tc := range growthCases {
		res := store.GrowthModel.Evaluate(tc.zTBU, tc.zBBTB, tc.zBBU)
		if res.RiskLevel != tc.wantLevel {
			t.Fatalf("growth case %s: expected level %s, got %s", tc.name, tc.wantLevel, res.RiskLevel)
		}
		if tc.wantScore == nil {
			if res.ModelScore != nil {
				t.Fatalf("growth case %s: expected nil model_score, got %v", tc.name, *res.ModelScore)
			}
		} else if res.ModelScore == nil || math.Abs(*res.ModelScore-*tc.wantScore) > 1e-4 {
			t.Fatalf("growth case %s: expected model_score %.4f, got %v", tc.name, *tc.wantScore, res.ModelScore)
		}
	}
}

func ptrFloat64(v float64) *float64 {
	return &v
}
