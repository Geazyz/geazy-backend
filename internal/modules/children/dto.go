package children

import (
	"time"

	"github.com/google/uuid"
)

type CreateChildRequest struct {
	Nickname        string `json:"nickname" binding:"required,min=1,max=60"`
	BirthDate       string `json:"birth_date" binding:"required"` // YYYY-MM-DD
	Gender          string `json:"gender" binding:"required,oneof=male female"`
	IsBreastfeeding bool   `json:"is_breastfeeding"`
}

type UpdateChildRequest struct {
	Nickname        string `json:"nickname" binding:"required,min=1,max=60"`
	BirthDate       string `json:"birth_date" binding:"required"` // YYYY-MM-DD
	Gender          string `json:"gender" binding:"required,oneof=male female"`
	IsBreastfeeding bool   `json:"is_breastfeeding"`
}

type ChildDTO struct {
	ID              uuid.UUID `json:"id"`
	UserID          uuid.UUID `json:"user_id"`
	Nickname        string    `json:"nickname"`
	BirthDate       string    `json:"birth_date"`
	Gender          string    `json:"gender"`
	IsBreastfeeding bool      `json:"is_breastfeeding"`
	AgeDays         int       `json:"age_days"`
	AgeMonths       int       `json:"age_months"`
	AgeGroup        string    `json:"age_group"` // "under_6m", "mpasi_6_24m", "over_24m"
	MPASIEligible   bool      `json:"mpasi_eligible"`
	CreatedAt       time.Time `json:"created_at"`
	UpdatedAt       time.Time `json:"updated_at"`
}
