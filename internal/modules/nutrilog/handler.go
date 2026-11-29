package nutrilog

import (
	"errors"
	"net/http"
	"strconv"
	"time"

	"github.com/Geazyz/geazy-backend/internal/httpx"
	"github.com/Geazyz/geazy-backend/internal/middleware"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

type Handler struct {
	svc *Service
}

func NewHandler(svc *Service) *Handler {
	return &Handler{svc: svc}
}

// Parse godoc
// @Summary      Parse free-text meal note into TKPI items + URT grams using Groq LLM
// @Tags         G-NutriLog
// @Security     BearerAuth
// @Accept       json
// @Produce      json
// @Param        request  body      ParseFoodRequest  true  "Free-text meal description"
// @Success      200      {object}  httpx.WebResponse{data=ParseFoodResponse}
// @Router       /api/v1/nutrilog/parse [post]
func (h *Handler) Parse(c *gin.Context) {
	var req ParseFoodRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.WriteValidationError(c, err)
		return
	}
	res, err := h.svc.ParseFoodText(c.Request.Context(), req.Text)
	if err != nil {
		if errors.Is(err, ErrInvalidItem) {
			httpx.WriteError(c, http.StatusBadRequest, "INVALID_TEXT", "Deskripsi makanan tidak boleh kosong atau terlalu panjang")
			return
		}
		httpx.WriteError(c, http.StatusInternalServerError, "INTERNAL_ERROR", "Gagal memproses catatan makanan")
		return
	}
	httpx.Success(c, http.StatusOK, res)
}

// SearchFoods godoc
// @Summary      Search TKPI food composition database manually
// @Tags         G-NutriLog
// @Security     BearerAuth
// @Produce      json
// @Param        q      query     string  true   "Search keyword"
// @Param        limit  query     int     false  "Max results (default 15)"
// @Success      200    {object}  httpx.WebResponse{data=[]datasets.TKPIFood}
// @Router       /api/v1/foods/search [get]
func (h *Handler) SearchFoods(c *gin.Context) {
	q := c.Query("q")
	limit, _ := strconv.Atoi(c.DefaultQuery("limit", "15"))
	res := h.svc.SearchFoods(q, limit)
	httpx.Success(c, http.StatusOK, res)
}

// CreateLog godoc
// @Summary      Save confirmed food log items and compute deterministic TKPI nutrients
// @Tags         G-NutriLog
// @Security     BearerAuth
// @Accept       json
// @Produce      json
// @Param        childId  path      string                true  "Child UUID"
// @Param        request  body      CreateFoodLogRequest  true  "Confirmed food log"
// @Success      201      {object}  httpx.WebResponse{data=FoodLogDTO}
// @Router       /api/v1/children/{childId}/nutrilog [post]
func (h *Handler) CreateLog(c *gin.Context) {
	userID, ok := middleware.GetUserID(c)
	if !ok {
		httpx.WriteError(c, http.StatusUnauthorized, "UNAUTHORIZED", "Autentikasi diperlukan")
		return
	}
	childID, err := uuid.Parse(c.Param("childId"))
	if err != nil {
		httpx.WriteError(c, http.StatusBadRequest, "INVALID_ID", "ID anak tidak valid")
		return
	}
	var req CreateFoodLogRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.WriteValidationError(c, err)
		return
	}
	res, err := h.svc.CreateLog(c.Request.Context(), userID, childID, req)
	if err != nil {
		switch {
		case errors.Is(err, ErrChildNotFound):
			httpx.WriteError(c, http.StatusNotFound, "NOT_FOUND", "Profil anak tidak ditemukan")
		case errors.Is(err, ErrInvalidDate):
			httpx.WriteError(c, http.StatusBadRequest, "INVALID_DATE", "Tanggal catatan tidak valid")
		case errors.Is(err, ErrInvalidItem):
			httpx.WriteError(c, http.StatusBadRequest, "INVALID_ITEM", "Data bahan makanan atau takaran tidak valid")
		case errors.Is(err, ErrNotMPASIEligible):
			httpx.WriteError(c, http.StatusUnprocessableEntity, "NOT_MPASI_ELIGIBLE", "Usia anak di luar rentang MPASI (6–59 bulan)")
		default:
			httpx.WriteError(c, http.StatusInternalServerError, "INTERNAL_ERROR", "Gagal menyimpan catatan makanan")
		}
		return
	}
	httpx.Success(c, http.StatusCreated, res)
}

// DailySummary godoc
// @Summary      Get daily nutrition intake vs AKG target and nutrient gaps
// @Tags         G-NutriLog
// @Security     BearerAuth
// @Produce      json
// @Param        childId  path      string  true   "Child UUID"
// @Param        date     query     string  false  "Date YYYY-MM-DD (default today)"
// @Success      200      {object}  httpx.WebResponse{data=DailySummaryDTO}
// @Router       /api/v1/children/{childId}/nutrilog/summary [get]
func (h *Handler) DailySummary(c *gin.Context) {
	userID, ok := middleware.GetUserID(c)
	if !ok {
		httpx.WriteError(c, http.StatusUnauthorized, "UNAUTHORIZED", "Autentikasi diperlukan")
		return
	}
	childID, err := uuid.Parse(c.Param("childId"))
	if err != nil {
		httpx.WriteError(c, http.StatusBadRequest, "INVALID_ID", "ID anak tidak valid")
		return
	}
	dateStr := c.DefaultQuery("date", time.Now().Format("2006-01-02"))
	res, err := h.svc.GetDailySummary(c.Request.Context(), userID, childID, dateStr)
	if err != nil {
		if errors.Is(err, ErrChildNotFound) {
			httpx.WriteError(c, http.StatusNotFound, "NOT_FOUND", "Profil anak tidak ditemukan")
			return
		}
		if errors.Is(err, ErrInvalidDate) {
			httpx.WriteError(c, http.StatusBadRequest, "INVALID_DATE", "Tanggal catatan tidak valid")
			return
		}
		if errors.Is(err, ErrAgeOutOfRange) {
			httpx.WriteError(c, http.StatusUnprocessableEntity, "AGE_OUT_OF_RANGE", "Usia anak di luar rentang referensi AKG")
			return
		}
		httpx.WriteError(c, http.StatusInternalServerError, "INTERNAL_ERROR", "Gagal menghitung ringkasan nutrisi")
		return
	}
	httpx.Success(c, http.StatusOK, res)
}

// History godoc
// @Summary      List recent food logs for a child
// @Tags         G-NutriLog
// @Security     BearerAuth
// @Produce      json
// @Param        childId  path      string  true   "Child UUID"
// @Param        limit    query     int     false  "Max logs (default 30)"
// @Success      200      {object}  httpx.WebResponse{data=[]FoodLogDTO}
// @Router       /api/v1/children/{childId}/nutrilog/history [get]
func (h *Handler) History(c *gin.Context) {
	userID, ok := middleware.GetUserID(c)
	if !ok {
		httpx.WriteError(c, http.StatusUnauthorized, "UNAUTHORIZED", "Autentikasi diperlukan")
		return
	}
	childID, err := uuid.Parse(c.Param("childId"))
	if err != nil {
		httpx.WriteError(c, http.StatusBadRequest, "INVALID_ID", "ID anak tidak valid")
		return
	}
	limit, _ := strconv.Atoi(c.DefaultQuery("limit", "30"))
	res, err := h.svc.ListHistory(c.Request.Context(), userID, childID, int32(limit))
	if err != nil {
		if errors.Is(err, ErrChildNotFound) {
			httpx.WriteError(c, http.StatusNotFound, "NOT_FOUND", "Profil anak tidak ditemukan")
			return
		}
		httpx.WriteError(c, http.StatusInternalServerError, "INTERNAL_ERROR", "Gagal memuat riwayat makanan")
		return
	}
	httpx.Success(c, http.StatusOK, res)
}

// UpdateLog godoc
// @Summary      Update an existing food log and recalculate TKPI nutrients
// @Tags         G-NutriLog
// @Security     BearerAuth
// @Accept       json
// @Produce      json
// @Param        logId    path      string                true  "Food Log UUID"
// @Param        request  body      UpdateFoodLogRequest  true  "Updated food log"
// @Success      200      {object}  httpx.WebResponse{data=FoodLogDTO}
// @Router       /api/v1/nutrilog/{logId} [patch]
func (h *Handler) UpdateLog(c *gin.Context) {
	userID, ok := middleware.GetUserID(c)
	if !ok {
		httpx.WriteError(c, http.StatusUnauthorized, "UNAUTHORIZED", "Autentikasi diperlukan")
		return
	}
	logID, err := uuid.Parse(c.Param("logId"))
	if err != nil {
		httpx.WriteError(c, http.StatusBadRequest, "INVALID_ID", "ID catatan tidak valid")
		return
	}
	var req UpdateFoodLogRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.WriteValidationError(c, err)
		return
	}
	res, err := h.svc.UpdateLog(c.Request.Context(), userID, logID, req)
	if err != nil {
		if errors.Is(err, ErrLogNotFound) {
			httpx.WriteError(c, http.StatusNotFound, "NOT_FOUND", "Catatan makanan tidak ditemukan")
			return
		}
		if errors.Is(err, ErrInvalidItem) {
			httpx.WriteError(c, http.StatusBadRequest, "INVALID_ITEM", "Data bahan makanan atau takaran tidak valid")
			return
		}
		httpx.WriteError(c, http.StatusInternalServerError, "INTERNAL_ERROR", "Gagal memperbarui catatan makanan")
		return
	}
	httpx.Success(c, http.StatusOK, res)
}

// DeleteLog godoc
// @Summary      Delete a food log entry
// @Tags         G-NutriLog
// @Security     BearerAuth
// @Produce      json
// @Param        logId  path      string  true  "Food Log UUID"
// @Success      200    {object}  httpx.WebResponse
// @Router       /api/v1/nutrilog/{logId} [delete]
func (h *Handler) DeleteLog(c *gin.Context) {
	userID, ok := middleware.GetUserID(c)
	if !ok {
		httpx.WriteError(c, http.StatusUnauthorized, "UNAUTHORIZED", "Autentikasi diperlukan")
		return
	}
	logID, err := uuid.Parse(c.Param("logId"))
	if err != nil {
		httpx.WriteError(c, http.StatusBadRequest, "INVALID_ID", "ID catatan tidak valid")
		return
	}
	if err := h.svc.DeleteLog(c.Request.Context(), userID, logID); err != nil {
		if errors.Is(err, ErrLogNotFound) {
			httpx.WriteError(c, http.StatusNotFound, "NOT_FOUND", "Catatan makanan tidak ditemukan")
			return
		}
		httpx.WriteError(c, http.StatusInternalServerError, "INTERNAL_ERROR", "Gagal menghapus catatan makanan")
		return
	}
	httpx.Success(c, http.StatusOK, gin.H{"deleted": true})
}
