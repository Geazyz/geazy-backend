package nutrilog

import (
	"time"

	"github.com/Geazyz/geazy-backend/internal/datasets"
	"github.com/google/uuid"
)

type ParseFoodRequest struct {
	Text string `json:"text" binding:"required,min=2,max=500"`
}

type FoodLogItem struct {
	TKPIFoodID   string             `json:"tkpi_food_id" binding:"required"`
	TKPIFoodName string             `json:"tkpi_food_name"`
	InputName    string             `json:"input_name"`
	Amount       float64            `json:"amount" binding:"required,gt=0"`
	Unit         string             `json:"unit" binding:"required"`
	Grams        float64            `json:"grams" binding:"required,gt=0"`
	Nutrients    datasets.Nutrients `json:"nutrients"`
}

type ParseFoodResponse struct {
	RawText    string             `json:"raw_text"`
	ParserUsed string             `json:"parser_used"` // "groq" | "fallback_rule"
	Items      []FoodLogItem      `json:"items"`
	Total      datasets.Nutrients `json:"total"`
	Disclaimer string             `json:"disclaimer"`
}

type CreateFoodLogRequest struct {
	LoggedDate string        `json:"logged_date" binding:"required"` // YYYY-MM-DD
	MealTime   string        `json:"meal_time" binding:"required,oneof=pagi siang sore malam snack"`
	RawText    string        `json:"raw_text"`
	Items      []FoodLogItem `json:"items" binding:"required,min=1,dive"`
}

type UpdateFoodLogRequest struct {
	MealTime string        `json:"meal_time" binding:"required,oneof=pagi siang sore malam snack"`
	RawText  string        `json:"raw_text"`
	Items    []FoodLogItem `json:"items" binding:"required,min=1,dive"`
}

type FoodLogDTO struct {
	ID             uuid.UUID          `json:"id"`
	ChildID        uuid.UUID          `json:"child_id"`
	LoggedDate     string             `json:"logged_date"`
	MealTime       string             `json:"meal_time"`
	RawText        string             `json:"raw_text"`
	Items          []FoodLogItem      `json:"items"`
	TotalNutrients datasets.Nutrients `json:"total_nutrients"`
	CreatedAt      time.Time          `json:"created_at"`
}

type NutrientProgress struct {
	Key        string  `json:"key"`
	Label      string  `json:"label"`
	Unit       string  `json:"unit"`
	Consumed   float64 `json:"consumed"`
	Target     float64 `json:"target"`
	Percentage float64 `json:"percentage"`
	Deficit    float64 `json:"deficit"`
	IsLow      bool    `json:"is_low"`
}

type DailySummaryDTO struct {
	ChildID         uuid.UUID          `json:"child_id"`
	Date            string             `json:"date"`
	AgeMonths       int                `json:"age_months"`
	IsBreastfeeding bool               `json:"is_breastfeeding"`
	TargetLabel     string             `json:"target_label"`
	LogsCount       int                `json:"logs_count"`
	Logs            []FoodLogDTO       `json:"logs"`
	Progress        []NutrientProgress `json:"progress"`
	LowNutrients    []string           `json:"low_nutrients"`
	Disclaimer      string             `json:"disclaimer"`
}
