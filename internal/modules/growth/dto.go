package growth

import (
	"time"

	"github.com/google/uuid"
)

type CreateGrowthRequest struct {
	MeasuredAt string  `json:"measured_at" binding:"required" example:"2026-11-29"`        // Tanggal pengukuran format YYYY-MM-DD (tidak boleh melebihi hari ini atau sebelum tanggal lahir)
	WeightKg   float64 `json:"weight_kg" binding:"required,gte=0.5,lte=40" example:"8.6"`  // Berat badan anak dalam kg (0.5 - 40)
	HeightCm   float64 `json:"height_cm" binding:"required,gte=25,lte=140" example:"74.5"` // Tinggi/panjang badan anak dalam cm (25 - 140)
}

type UpdateGrowthRequest struct {
	MeasuredAt string  `json:"measured_at" binding:"required" example:"2026-11-29"`        // Tanggal pengukuran format YYYY-MM-DD
	WeightKg   float64 `json:"weight_kg" binding:"required,gte=0.5,lte=40" example:"8.7"`  // Berat badan anak dalam kg (0.5 - 40)
	HeightCm   float64 `json:"height_cm" binding:"required,gte=25,lte=140" example:"74.8"` // Tinggi/panjang badan anak dalam cm (25 - 140)
}

type GrowthRecordDTO struct {
	ID                uuid.UUID `json:"id" example:"550e8400-e29b-41d4-a716-446655440000"`                                                                                                                                      // UUID catatan pengukuran
	ChildID           uuid.UUID `json:"child_id" example:"550e8400-e29b-41d4-a716-446655440001"`                                                                                                                                // UUID profil anak
	MeasuredAt        string    `json:"measured_at" example:"2026-11-29"`                                                                                                                                                       // Tanggal pengukuran (YYYY-MM-DD)
	AgeDays           int       `json:"age_days" example:"365"`                                                                                                                                                                 // Usia anak saat diukur dalam hari (0-1856 hari / 0-5 tahun WHO)
	AgeMonths         int       `json:"age_months" example:"12"`                                                                                                                                                                // Perkiraan usia anak dalam bulan (age_days / 30.4375)
	WeightKg          float64   `json:"weight_kg" example:"8.6"`                                                                                                                                                                // Berat badan dalam kg
	HeightCm          float64   `json:"height_cm" example:"74.5"`                                                                                                                                                               // Tinggi/panjang badan dalam cm
	ZTBU              float64   `json:"z_tbu" example:"-1.85"`                                                                                                                                                                  // Z-score Tinggi/Panjang Badan menurut Umur (TB/U, indikator stunting)
	ZBBTB             float64   `json:"z_bbtb" example:"-0.42"`                                                                                                                                                                 // Z-score Berat Badan menurut Tinggi Badan (BB/TB, indikator wasting)
	ZBBU              float64   `json:"z_bbu" example:"-1.15"`                                                                                                                                                                  // Z-score Berat Badan menurut Umur (BB/U, indikator underweight)
	StuntingStatus    string    `json:"stunting_status" example:"Normal"`                                                                                                                                                       // Klasifikasi TB/U WHO/Permenkes 2/2020: Normal | Tinggi | Pendek (Stunted) | Sangat Pendek (Severely Stunted)
	WastingStatus     string    `json:"wasting_status" example:"Gizi Baik (Normal)"`                                                                                                                                            // Klasifikasi BB/TB WHO/Permenkes 2/2020: Gizi Baik (Normal) | Gizi Lebih / Overweight | Gizi Kurang (Wasted) | Gizi Buruk (Severely Wasted)
	UnderweightStatus string    `json:"underweight_status" example:"Berat Badan Normal"`                                                                                                                                        // Klasifikasi BB/U WHO/Permenkes 2/2020: Berat Badan Normal | Risiko Berat Badan Lebih | Berat Badan Kurang | Berat Badan Sangat Kurang
	SummarySentence   string    `json:"summary_sentence" example:"Tinggi badan Normal (z=-1.85) dan berat badan menurut tinggi Gizi Baik (Normal)."`                                                                            // Ringkasan status pertumbuhan dalam satu kalimat
	RiskLevel         string    `json:"risk_level" enums:"GREEN,YELLOW,RED" example:"YELLOW"`                                                                                                                                   // Level risiko peringatan dini: GREEN (Normal) | YELLOW (Waspada) | RED (Prioritas Tinggi / rujuk Puskesmas)
	RiskSource        string    `json:"risk_source" enums:"ds_model,rule_2t_fallback,single_record" example:"ds_model"`                                                                                                         // Sumber analisis risiko: ds_model (>=2 pengukuran & model ML aktif) | rule_2t_fallback (aturan 1T/2T & penurunan Z) | single_record (baru 1 pengukuran)
	ModelScore        *float64  `json:"model_score" example:"0.2981"`                                                                                                                                                           // Probabilitas risiko stunting 60-180 hari (0.0-1.0) dari model ML; bernilai null jika risk_source=single_record atau anak sudah mengalami stunting/wasting (z < -2.0)
	RiskReasons       []string  `json:"risk_reasons" example:"Pertumbuhan mendekati batas stunting; risiko stunting dalam 2-6 bulan ke depan meningkat (probabilitas 30%). Prioritaskan menu padat energi dan protein hewani."` // Daftar alasan risiko & rekomendasi tindak lanjut untuk ditampilkan ke pengguna
	Disclaimer        string    `json:"disclaimer" example:"Informasi ini merupakan alat bantu skrining gizi awal dan bukan pengganti diagnosis tenaga kesehatan."`                                                             // Disclaimer medis standar
	CreatedAt         time.Time `json:"created_at" example:"2026-11-29T10:15:30Z"`                                                                                                                                              // Waktu pencatatan dibuat
}
