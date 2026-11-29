package menu

import (
	"github.com/Geazyz/geazy-backend/internal/datasets"
)

type SavePantryRequest struct {
	IngredientKeys []string `json:"ingredient_keys" binding:"omitempty,max=100,dive,min=1,max=80" example:"beras_putih,telur_ayam,wortel"` // Daftar ingredient_key dari GET /api/v1/menu/ingredients
}

type PantryResponse struct {
	IngredientKeys []string `json:"ingredient_keys" example:"beras_putih,telur_ayam,wortel"` // Daftar ingredient_key yang tersimpan di pantry anak
}

type RecommendMenuRequest struct {
	Date           string   `json:"date" binding:"omitempty,datetime=2006-01-02" example:"2026-11-29"`                              // Tanggal evaluasi defisit nutrisi format YYYY-MM-DD (default: hari ini)
	IngredientKeys []string `json:"ingredient_keys" binding:"omitempty,max=100,dive,min=1,max=80" example:"beras_putih,telur_ayam"` // Opsional override daftar bahan di rumah (jika kosong memakai pantry tersimpan)
	MealType       string   `json:"meal_type" binding:"omitempty,oneof=utama snack all" enums:"utama,snack,all" example:"all"`      // Filter jenis hidangan: utama | snack | all
}

type RecommendedRecipeDTO struct {
	RecipeID           string                      `json:"recipe_id" example:"mpasi_001"`                      // ID resep MPASI Kemenkes
	Title              string                      `json:"title" example:"Bubur Telur Puyuh Hati Ayam Wortel"` // Nama resep
	MealType           string                      `json:"meal_type" enums:"utama,snack" example:"utama"`      // Jenis makanan: utama | snack
	Texture            string                      `json:"texture" example:"Lumat / Halus"`                    // Tekstur yang disesuaikan dengan kelompok usia anak
	MinAgeMonths       int                         `json:"min_age_months" example:"6"`                         // Batas minimum usia resep (bulan)
	MaxAgeMonths       int                         `json:"max_age_months" example:"24"`                        // Batas maksimum usia resep (bulan)
	Tags               []string                    `json:"tags" example:"tinggi_protein_hewani,kaya_zat_besi"` // Tag nutrisi/kategori resep
	Score              float64                     `json:"score" example:"0.86"`                               // Skor peringkat rekomendasi gabungan pantry + penutupan defisit gizi
	GapClosedPercent   float64                     `json:"gap_closed_percent" example:"42.5"`                  // Persentase penutupan defisit zat gizi hari ini jika 1 porsi resep dikonsumsi
	MatchedIngredients []string                    `json:"matched_ingredients" example:"beras_putih,wortel"`   // Bahan resep yang tersedia di pantry
	MissingIngredients []string                    `json:"missing_ingredients" example:"hati_ayam"`            // Bahan resep yang belum tersedia di pantry
	Ingredients        []datasets.RecipeIngredient `json:"ingredients"`                                        // Daftar bahan beserta takaran URT dan gram
	BaseNutrients      datasets.Nutrients          `json:"base_nutrients"`                                     // Nilai 10 zat gizi per 1 porsi resep dari TKPI
}

type RecommendMenuResponse struct {
	AgeMonths       int                    `json:"age_months" example:"12"`                                      // Usia anak saat ini (bulan)
	GrowthRiskLevel string                 `json:"growth_risk_level" enums:"GREEN,YELLOW,RED" example:"YELLOW"`  // Level risiko G-Growth terbaru anak (GREEN | YELLOW | RED)
	PriorityBoosted bool                   `json:"priority_boosted" example:"true"`                              // Bernilai true jika growth_risk_level adalah YELLOW atau RED sehingga bobot energi dan protein hewani dinaikkan
	LowNutrients    []string               `json:"low_nutrients" example:"energy_kcal,animal_protein_g,iron_mg"` // Zat gizi yang asupannya hari ini masih di bawah 80% AKG
	Recommendations []RecommendedRecipeDTO `json:"recommendations"`                                              // Maksimal 3 rekomendasi menu terbaik aman-usia
	SuggestedAddOns []string               `json:"suggested_add_ons,omitempty" example:"Telur ayam,Ati ayam"`    // Saran bahan tambahan jika pantry terbatas
	Disclaimer      string                 `json:"disclaimer"`                                                   // Disclaimer medis dan keamanan MPASI
}

type RecipeDetailDTO struct {
	RecipeID      string                      `json:"recipe_id" example:"mpasi_001"`
	Title         string                      `json:"title" example:"Bubur Telur Puyuh Hati Ayam Wortel"`
	MealType      string                      `json:"meal_type" enums:"utama,snack" example:"utama"`
	TextureCode   string                      `json:"texture_code" example:"lumatan"`                // Kode tekstur sesuai usia anak
	TextureLabel  string                      `json:"texture_label" example:"Lumat / Cincang Halus"` // Label deskriptif tekstur MPASI
	MinAgeMonths  int                         `json:"min_age_months" example:"6"`
	MaxAgeMonths  int                         `json:"max_age_months" example:"24"`
	Tags          []string                    `json:"tags" example:"tinggi_protein_hewani"`
	Ingredients   []datasets.RecipeIngredient `json:"ingredients"`
	Steps         []string                    `json:"steps"`                                                 // Langkah memasak yang disesuaikan dengan usia anak
	StepsSource   string                      `json:"steps_source" enums:"groq,base_dataset" example:"groq"` // Sumber langkah memasak: groq (disesuaikan LLM) | base_dataset (bawaan resep)
	BaseNutrients datasets.Nutrients          `json:"base_nutrients"`
	Disclaimer    string                      `json:"disclaimer"`
}

type LogRecipeRequest struct {
	LoggedDate string  `json:"logged_date" binding:"omitempty,datetime=2006-01-02" example:"2026-11-29"`                                           // Tanggal konsumsi format YYYY-MM-DD (default: hari ini)
	MealTime   string  `json:"meal_time" binding:"required,oneof=pagi siang sore malam snack" enums:"pagi,siang,sore,malam,snack" example:"siang"` // Waktu makan: pagi | siang | sore | malam | snack
	Portion    float64 `json:"portion" binding:"omitempty,gt=0,lte=3" example:"1"`                                                                 // Pengali porsi (>0 hingga 3; default 1.0 = 1 porsi penuh)
}
