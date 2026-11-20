package menu

import (
	"github.com/Geazyz/geazy-backend/internal/datasets"
)

type SavePantryRequest struct {
	IngredientKeys []string `json:"ingredient_keys" binding:"omitempty,max=100,dive,min=1,max=80"`
}

type RecommendMenuRequest struct {
	Date           string   `json:"date" binding:"omitempty,datetime=2006-01-02"` // YYYY-MM-DD, defaults to today
	IngredientKeys []string `json:"ingredient_keys" binding:"omitempty,max=100,dive,min=1,max=80"`
	MealType       string   `json:"meal_type" binding:"omitempty,oneof=utama snack all"`
}

type RecommendedRecipeDTO struct {
	RecipeID           string                      `json:"recipe_id"`
	Title              string                      `json:"title"`
	MealType           string                      `json:"meal_type"`
	Texture            string                      `json:"texture"`
	MinAgeMonths       int                         `json:"min_age_months"`
	MaxAgeMonths       int                         `json:"max_age_months"`
	Tags               []string                    `json:"tags"`
	Score              float64                     `json:"score"`
	GapClosedPercent   float64                     `json:"gap_closed_percent"`
	MatchedIngredients []string                    `json:"matched_ingredients"`
	MissingIngredients []string                    `json:"missing_ingredients"`
	Ingredients        []datasets.RecipeIngredient `json:"ingredients"`
	BaseNutrients      datasets.Nutrients          `json:"base_nutrients"`
}

type RecommendMenuResponse struct {
	AgeMonths       int                    `json:"age_months"`
	GrowthRiskLevel string                 `json:"growth_risk_level"`
	PriorityBoosted bool                   `json:"priority_boosted"`
	LowNutrients    []string               `json:"low_nutrients"`
	Recommendations []RecommendedRecipeDTO `json:"recommendations"`
	SuggestedAddOns []string               `json:"suggested_add_ons,omitempty"`
	Disclaimer      string                 `json:"disclaimer"`
}

type RecipeDetailDTO struct {
	RecipeID      string                      `json:"recipe_id"`
	Title         string                      `json:"title"`
	MealType      string                      `json:"meal_type"`
	TextureCode   string                      `json:"texture_code"`
	TextureLabel  string                      `json:"texture_label"`
	MinAgeMonths  int                         `json:"min_age_months"`
	MaxAgeMonths  int                         `json:"max_age_months"`
	Tags          []string                    `json:"tags"`
	Ingredients   []datasets.RecipeIngredient `json:"ingredients"`
	Steps         []string                    `json:"steps"`
	StepsSource   string                      `json:"steps_source"` // "groq" | "base_dataset"
	BaseNutrients datasets.Nutrients          `json:"base_nutrients"`
	Disclaimer    string                      `json:"disclaimer"`
}

type LogRecipeRequest struct {
	LoggedDate string  `json:"logged_date" binding:"omitempty,datetime=2006-01-02"` // YYYY-MM-DD, defaults to today
	MealTime   string  `json:"meal_time" binding:"required,oneof=pagi siang sore malam snack"`
	Portion    float64 `json:"portion" binding:"omitempty,gt=0,lte=3"` // 1.0 = full recipe
}
