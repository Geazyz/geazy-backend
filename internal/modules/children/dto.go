package children

import (
	"time"

	"github.com/google/uuid"
)

type CreateChildRequest struct {
	Nickname        string `json:"nickname" binding:"required,min=1,max=60" example:"Bima"`                        // Nama panggilan anak (1-60 karakter)
	BirthDate       string `json:"birth_date" binding:"required" example:"2025-11-29"`                             // Tanggal lahir format YYYY-MM-DD (tidak boleh di masa depan)
	Gender          string `json:"gender" binding:"required,oneof=male female" enums:"male,female" example:"male"` // Jenis kelamin untuk kurva WHO: male | female
	IsBreastfeeding bool   `json:"is_breastfeeding" example:"true"`                                                // Masih mendapat ASI (memengaruhi target nutrisi harian)
}

type UpdateChildRequest struct {
	Nickname        string `json:"nickname" binding:"required,min=1,max=60" example:"Bima"`
	BirthDate       string `json:"birth_date" binding:"required" example:"2025-11-29"`
	Gender          string `json:"gender" binding:"required,oneof=male female" enums:"male,female" example:"male"`
	IsBreastfeeding bool   `json:"is_breastfeeding" example:"true"`
}

type ChildDTO struct {
	ID              uuid.UUID `json:"id" example:"550e8400-e29b-41d4-a716-446655440001"`
	UserID          uuid.UUID `json:"user_id" example:"550e8400-e29b-41d4-a716-446655440010"`
	Nickname        string    `json:"nickname" example:"Bima"`
	BirthDate       string    `json:"birth_date" example:"2025-11-29"`
	Gender          string    `json:"gender" enums:"male,female" example:"male"`
	IsBreastfeeding bool      `json:"is_breastfeeding" example:"true"`
	AgeDays         int       `json:"age_days" example:"365"`                                                // Usia anak dalam hari
	AgeMonths       int       `json:"age_months" example:"12"`                                               // Perkiraan usia anak dalam bulan
	AgeGroup        string    `json:"age_group" enums:"under_6m,mpasi_6_24m,over_24m" example:"mpasi_6_24m"` // Kelompok usia anak: under_6m (<6 bln) | mpasi_6_24m (6-24 bln) | over_24m (>24 bln)
	MPASIEligible   bool      `json:"mpasi_eligible" example:"true"`                                         // Bernilai true jika usia anak >= 6 bulan dan <= 59 bulan (memenuhi syarat G-NutriLog & G-Menu)
	CreatedAt       time.Time `json:"created_at" example:"2026-11-29T10:00:00Z"`
	UpdatedAt       time.Time `json:"updated_at" example:"2026-11-29T10:00:00Z"`
}
