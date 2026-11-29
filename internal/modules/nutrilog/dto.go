package nutrilog

import (
	"time"

	"github.com/Geazyz/geazy-backend/internal/datasets"
	"github.com/google/uuid"
)

type ParseFoodRequest struct {
	Text string `json:"text" binding:"required,min=2,max=500" example:"makan pagi bubur beras 4 sdm sama 1 butir telur ayam rebus"` // Catatan makanan bebas bahasa Indonesia (2-500 karakter)
}

type FoodLogItem struct {
	TKPIFoodID   string             `json:"tkpi_food_id" binding:"required" example:"AR001"`    // Kode pangan resmi TKPI Kemenkes
	TKPIFoodName string             `json:"tkpi_food_name" example:"Beras giling, masak, nasi"` // Nama resmi pangan di TKPI
	InputName    string             `json:"input_name" example:"bubur beras"`                   // Nama bahan yang dikenali dari teks input
	Amount       float64            `json:"amount" binding:"required,gt=0" example:"4"`         // Jumlah takaran URT (> 0)
	Unit         string             `json:"unit" binding:"required" example:"sdm"`              // Satuan takaran URT (sdm, sdt, butir, potong, g, ml, dll.)
	Grams        float64            `json:"grams" binding:"required,gt=0" example:"60"`         // Hasil konversi ke gram bersih (BDD)
	Nutrients    datasets.Nutrients `json:"nutrients"`                                          // Kandungan 10 zat gizi terhitung deterministik dari TKPI
}

type ParseFoodResponse struct {
	RawText    string             `json:"raw_text" example:"makan pagi bubur beras 4 sdm sama 1 butir telur ayam rebus"` // Teks input asli
	ParserUsed string             `json:"parser_used" enums:"groq,fallback_rule" example:"groq"`                         // Parser yang dipakai: groq (LLM) | fallback_rule (regex lokal)
	Items      []FoodLogItem      `json:"items"`                                                                         // Daftar kandidat item TKPI untuk dikonfirmasi pengguna
	Total      datasets.Nutrients `json:"total"`                                                                         // Total akumulasi 10 zat gizi seluruh item
	Disclaimer string             `json:"disclaimer"`                                                                    // Disclaimer sumber TKPI & URT
}

type CreateFoodLogRequest struct {
	LoggedDate string        `json:"logged_date" binding:"required" example:"2026-11-29"`                                                               // Tanggal makan format YYYY-MM-DD
	MealTime   string        `json:"meal_time" binding:"required,oneof=pagi siang sore malam snack" enums:"pagi,siang,sore,malam,snack" example:"pagi"` // Waktu makan: pagi | siang | sore | malam | snack
	RawText    string        `json:"raw_text" example:"bubur beras 4 sdm"`                                                                              // Teks catatan asli (opsional)
	Items      []FoodLogItem `json:"items" binding:"required,min=1,dive"`                                                                               // Minimal 1 item makanan terkonfirmasi
}

type UpdateFoodLogRequest struct {
	MealTime string        `json:"meal_time" binding:"required,oneof=pagi siang sore malam snack" enums:"pagi,siang,sore,malam,snack" example:"siang"`
	RawText  string        `json:"raw_text" example:"nasi tim dan telur"`
	Items    []FoodLogItem `json:"items" binding:"required,min=1,dive"`
}

type FoodLogDTO struct {
	ID             uuid.UUID          `json:"id" example:"550e8400-e29b-41d4-a716-446655440020"`
	ChildID        uuid.UUID          `json:"child_id" example:"550e8400-e29b-41d4-a716-446655440001"`
	LoggedDate     string             `json:"logged_date" example:"2026-11-29"`
	MealTime       string             `json:"meal_time" enums:"pagi,siang,sore,malam,snack" example:"pagi"`
	RawText        string             `json:"raw_text" example:"bubur beras 4 sdm"`
	Items          []FoodLogItem      `json:"items"`
	TotalNutrients datasets.Nutrients `json:"total_nutrients"`
	CreatedAt      time.Time          `json:"created_at" example:"2026-11-29T08:00:00Z"`
}

type NutrientProgress struct {
	Key        string  `json:"key" example:"iron_mg"`      // Kunci zat gizi (energy_kcal, protein_g, animal_protein_g, fat_g, carbs_g, iron_mg, zinc_mg, calcium_mg, vitamin_a_mcg, vitamin_c_mg)
	Label      string  `json:"label" example:"Zat Besi"`   // Nama zat gizi dalam bahasa Indonesia
	Unit       string  `json:"unit" example:"mg"`          // Satuan zat gizi (kkal, g, mg, mcg)
	Consumed   float64 `json:"consumed" example:"3.2"`     // Total asupan hari ini
	Target     float64 `json:"target" example:"7"`         // Target harian AKG (disesuaikan usia & status ASI)
	Percentage float64 `json:"percentage" example:"45.71"` // Persentase pemenuhan target (0-100+)
	Deficit    float64 `json:"deficit" example:"3.8"`      // Kekurangan menuju target AKG
	IsLow      bool    `json:"is_low" example:"true"`      // Bernilai true jika asupan < 80% target AKG
}

type DailySummaryDTO struct {
	ChildID         uuid.UUID          `json:"child_id" example:"550e8400-e29b-41d4-a716-446655440001"`
	Date            string             `json:"date" example:"2026-11-29"`                                 // Tanggal ringkasan (YYYY-MM-DD)
	AgeMonths       int                `json:"age_months" example:"12"`                                   // Usia anak dalam bulan
	IsBreastfeeding bool               `json:"is_breastfeeding" example:"true"`                           // Status ASI anak (memengaruhi baseline AKG MPASI)
	TargetLabel     string             `json:"target_label" example:"AKG MPASI 12-23 bulan (dengan ASI)"` // Deskripsi target AKG yang dipakai
	LogsCount       int                `json:"logs_count" example:"2"`                                    // Jumlah catatan makan pada tanggal tersebut
	Logs            []FoodLogDTO       `json:"logs"`                                                      // Daftar catatan makan pada tanggal tersebut
	Progress        []NutrientProgress `json:"progress"`                                                  // Progres 10 zat gizi terhadap target AKG
	LowNutrients    []string           `json:"low_nutrients" example:"energy_kcal,iron_mg"`               // Daftar key zat gizi yang masih < 80% target AKG
	Disclaimer      string             `json:"disclaimer"`
}
