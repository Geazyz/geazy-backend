package growth

import (
	"errors"
	"net/http"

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

// Create godoc
// @Summary      Record growth measurement and compute WHO Z-scores + early warning
// @Tags         G-Growth
// @Security     BearerAuth
// @Accept       json
// @Produce      json
// @Param        childId  path      string               true  "Child UUID"
// @Param        request  body      CreateGrowthRequest  true  "Measurement payload"
// @Success      201      {object}  httpx.WebResponse{data=GrowthRecordDTO}
// @Router       /api/v1/children/{childId}/growth [post]
func (h *Handler) Create(c *gin.Context) {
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
	var req CreateGrowthRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.WriteValidationError(c, err)
		return
	}
	res, err := h.svc.Create(c.Request.Context(), userID, childID, req)
	if err != nil {
		switch {
		case errors.Is(err, ErrChildNotFound):
			httpx.WriteError(c, http.StatusNotFound, "NOT_FOUND", "Profil anak tidak ditemukan")
		case errors.Is(err, ErrInvalidDate):
			httpx.WriteError(c, http.StatusBadRequest, "INVALID_MEASUREMENT", "Tanggal pengukuran tidak valid")
		case errors.Is(err, ErrUnrealisticValue):
			httpx.WriteError(c, http.StatusBadRequest, "INVALID_MEASUREMENT", "Nilai berat atau tinggi badan tidak sesuai untuk usia anak")
		case errors.Is(err, ErrOutOfReferenceRange):
			httpx.WriteError(c, http.StatusBadRequest, "OUT_OF_REFERENCE_RANGE", "Usia anak di luar rentang referensi WHO (0–5 tahun)")
		default:
			httpx.WriteError(c, http.StatusInternalServerError, "INTERNAL_ERROR", "Gagal menyimpan catatan pertumbuhan")
		}
		return
	}
	httpx.Success(c, http.StatusCreated, res)
}

// List godoc
// @Summary      List growth records for a child
// @Tags         G-Growth
// @Security     BearerAuth
// @Produce      json
// @Param        childId  path      string  true  "Child UUID"
// @Success      200      {object}  httpx.WebResponse{data=[]GrowthRecordDTO}
// @Router       /api/v1/children/{childId}/growth [get]
func (h *Handler) List(c *gin.Context) {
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
	res, err := h.svc.List(c.Request.Context(), userID, childID)
	if err != nil {
		if errors.Is(err, ErrChildNotFound) {
			httpx.WriteError(c, http.StatusNotFound, "NOT_FOUND", "Profil anak tidak ditemukan")
			return
		}
		httpx.WriteError(c, http.StatusInternalServerError, "INTERNAL_ERROR", "Gagal memuat riwayat pertumbuhan")
		return
	}
	httpx.Success(c, http.StatusOK, res)
}

// Update godoc
// @Summary      Update a growth record and recalculate Z-scores
// @Tags         G-Growth
// @Security     BearerAuth
// @Accept       json
// @Produce      json
// @Param        recordId  path      string               true  "Growth Record UUID"
// @Param        request   body      UpdateGrowthRequest  true  "Updated measurement"
// @Success      200       {object}  httpx.WebResponse{data=GrowthRecordDTO}
// @Router       /api/v1/growth/{recordId} [patch]
func (h *Handler) Update(c *gin.Context) {
	userID, ok := middleware.GetUserID(c)
	if !ok {
		httpx.WriteError(c, http.StatusUnauthorized, "UNAUTHORIZED", "Autentikasi diperlukan")
		return
	}
	recordID, err := uuid.Parse(c.Param("recordId"))
	if err != nil {
		httpx.WriteError(c, http.StatusBadRequest, "INVALID_ID", "ID catatan tidak valid")
		return
	}
	var req UpdateGrowthRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.WriteValidationError(c, err)
		return
	}
	res, err := h.svc.Update(c.Request.Context(), userID, recordID, req)
	if err != nil {
		switch {
		case errors.Is(err, ErrRecordNotFound):
			httpx.WriteError(c, http.StatusNotFound, "NOT_FOUND", "Catatan pertumbuhan tidak ditemukan")
		case errors.Is(err, ErrInvalidDate):
			httpx.WriteError(c, http.StatusBadRequest, "INVALID_MEASUREMENT", "Tanggal pengukuran tidak valid")
		case errors.Is(err, ErrUnrealisticValue):
			httpx.WriteError(c, http.StatusBadRequest, "INVALID_MEASUREMENT", "Nilai berat atau tinggi badan tidak sesuai untuk usia anak")
		case errors.Is(err, ErrOutOfReferenceRange):
			httpx.WriteError(c, http.StatusBadRequest, "OUT_OF_REFERENCE_RANGE", "Usia anak di luar rentang referensi WHO (0–5 tahun)")
		default:
			httpx.WriteError(c, http.StatusInternalServerError, "INTERNAL_ERROR", "Gagal memperbarui catatan pertumbuhan")
		}
		return
	}
	httpx.Success(c, http.StatusOK, res)
}

// Delete godoc
// @Summary      Delete a growth record
// @Tags         G-Growth
// @Security     BearerAuth
// @Produce      json
// @Param        recordId  path      string  true  "Growth Record UUID"
// @Success      200       {object}  httpx.WebResponse
// @Router       /api/v1/growth/{recordId} [delete]
func (h *Handler) Delete(c *gin.Context) {
	userID, ok := middleware.GetUserID(c)
	if !ok {
		httpx.WriteError(c, http.StatusUnauthorized, "UNAUTHORIZED", "Autentikasi diperlukan")
		return
	}
	recordID, err := uuid.Parse(c.Param("recordId"))
	if err != nil {
		httpx.WriteError(c, http.StatusBadRequest, "INVALID_ID", "ID catatan tidak valid")
		return
	}
	if err := h.svc.Delete(c.Request.Context(), userID, recordID); err != nil {
		if errors.Is(err, ErrRecordNotFound) {
			httpx.WriteError(c, http.StatusNotFound, "NOT_FOUND", "Catatan pertumbuhan tidak ditemukan")
			return
		}
		httpx.WriteError(c, http.StatusInternalServerError, "INTERNAL_ERROR", "Gagal menghapus catatan pertumbuhan")
		return
	}
	httpx.Success(c, http.StatusOK, gin.H{"deleted": true})
}
