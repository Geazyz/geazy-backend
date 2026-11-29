package children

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
// @Summary      Create a child profile
// @Description  Membuat profil anak baru untuk pengguna yang sedang login. Backend otomatis menghitung age_days, age_months, age_group (under_6m, mpasi_6_24m, over_24m), dan mpasi_eligible (true jika usia 6-59 bulan).
// @Tags         Children
// @Security     BearerAuth
// @Accept       json
// @Produce      json
// @Param        request  body      CreateChildRequest  true  "Child profile payload"
// @Success      201      {object}  httpx.WebResponse{data=ChildDTO}
// @Failure      400      {object}  httpx.WebResponse  "Payload atau tanggal lahir tidak valid (tidak boleh di masa depan)"
// @Failure      401      {object}  httpx.WebResponse  "Token tidak valid atau tidak disertakan"
// @Failure      429      {object}  httpx.WebResponse  "Melebihi batas rate limit (30 permintaan/jam per user)"
// @Router       /api/v1/children [post]
func (h *Handler) Create(c *gin.Context) {
	userID, ok := middleware.GetUserID(c)
	if !ok {
		httpx.WriteError(c, http.StatusUnauthorized, "UNAUTHORIZED", "Autentikasi diperlukan")
		return
	}
	var req CreateChildRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.WriteValidationError(c, err)
		return
	}
	res, err := h.svc.Create(c.Request.Context(), userID, req)
	if err != nil {
		if errors.Is(err, ErrInvalidBirthDate) {
			httpx.WriteError(c, http.StatusBadRequest, "INVALID_BIRTH_DATE", "Tanggal lahir tidak valid atau melebihi hari ini")
			return
		}
		httpx.WriteError(c, http.StatusInternalServerError, "INTERNAL_ERROR", "Gagal membuat profil anak")
		return
	}
	httpx.Success(c, http.StatusCreated, res)
}

// List godoc
// @Summary      List child profiles for current user
// @Description  Mengambil seluruh daftar profil anak milik pengguna yang sedang login beserta usia dan status kelayakan MPASI terkini.
// @Tags         Children
// @Security     BearerAuth
// @Produce      json
// @Success      200  {object}  httpx.WebResponse{data=[]ChildDTO}
// @Failure      401  {object}  httpx.WebResponse  "Token tidak valid atau tidak disertakan"
// @Router       /api/v1/children [get]
func (h *Handler) List(c *gin.Context) {
	userID, ok := middleware.GetUserID(c)
	if !ok {
		httpx.WriteError(c, http.StatusUnauthorized, "UNAUTHORIZED", "Autentikasi diperlukan")
		return
	}
	res, err := h.svc.List(c.Request.Context(), userID)
	if err != nil {
		httpx.WriteError(c, http.StatusInternalServerError, "INTERNAL_ERROR", "Gagal memuat daftar anak")
		return
	}
	httpx.Success(c, http.StatusOK, res)
}

// Get godoc
// @Summary      Get child profile by ID
// @Description  Mengambil detail satu profil anak berdasarkan childId milik pengguna yang sedang login.
// @Tags         Children
// @Security     BearerAuth
// @Produce      json
// @Param        childId  path      string  true  "Child UUID"
// @Success      200      {object}  httpx.WebResponse{data=ChildDTO}
// @Failure      400      {object}  httpx.WebResponse  "ID anak bukan UUID valid"
// @Failure      401      {object}  httpx.WebResponse  "Token tidak valid atau tidak disertakan"
// @Failure      404      {object}  httpx.WebResponse  "Profil anak tidak ditemukan"
// @Router       /api/v1/children/{childId} [get]
func (h *Handler) Get(c *gin.Context) {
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
	res, err := h.svc.Get(c.Request.Context(), childID, userID)
	if err != nil {
		if errors.Is(err, ErrChildNotFound) {
			httpx.WriteError(c, http.StatusNotFound, "NOT_FOUND", "Profil anak tidak ditemukan")
			return
		}
		httpx.WriteError(c, http.StatusInternalServerError, "INTERNAL_ERROR", "Gagal memuat profil anak")
		return
	}
	httpx.Success(c, http.StatusOK, res)
}

// Update godoc
// @Summary      Update child profile
// @Description  Memperbarui nama panggilan, tanggal lahir, jenis kelamin, atau status menyusui profil anak.
// @Tags         Children
// @Security     BearerAuth
// @Accept       json
// @Produce      json
// @Param        childId  path      string              true  "Child UUID"
// @Param        request  body      UpdateChildRequest  true  "Child update payload"
// @Success      200      {object}  httpx.WebResponse{data=ChildDTO}
// @Failure      400      {object}  httpx.WebResponse  "Payload atau tanggal lahir tidak valid"
// @Failure      401      {object}  httpx.WebResponse  "Token tidak valid atau tidak disertakan"
// @Failure      404      {object}  httpx.WebResponse  "Profil anak tidak ditemukan"
// @Router       /api/v1/children/{childId} [patch]
func (h *Handler) Update(c *gin.Context) {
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
	var req UpdateChildRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.WriteValidationError(c, err)
		return
	}
	res, err := h.svc.Update(c.Request.Context(), childID, userID, req)
	if err != nil {
		if errors.Is(err, ErrInvalidBirthDate) {
			httpx.WriteError(c, http.StatusBadRequest, "INVALID_BIRTH_DATE", "Tanggal lahir tidak valid atau melebihi hari ini")
			return
		}
		if errors.Is(err, ErrChildNotFound) {
			httpx.WriteError(c, http.StatusNotFound, "NOT_FOUND", "Profil anak tidak ditemukan")
			return
		}
		httpx.WriteError(c, http.StatusInternalServerError, "INTERNAL_ERROR", "Gagal memperbarui profil anak")
		return
	}
	httpx.Success(c, http.StatusOK, res)
}

// Delete godoc
// @Summary      Delete child profile
// @Description  Menghapus profil anak beserta seluruh data pertumbuhan, catatan makan, dan pantry terkait.
// @Tags         Children
// @Security     BearerAuth
// @Produce      json
// @Param        childId  path      string  true  "Child UUID"
// @Success      200      {object}  httpx.WebResponse
// @Failure      400      {object}  httpx.WebResponse  "ID anak bukan UUID valid"
// @Failure      401      {object}  httpx.WebResponse  "Token tidak valid atau tidak disertakan"
// @Failure      404      {object}  httpx.WebResponse  "Profil anak tidak ditemukan"
// @Router       /api/v1/children/{childId} [delete]
func (h *Handler) Delete(c *gin.Context) {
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
	if err := h.svc.Delete(c.Request.Context(), childID, userID); err != nil {
		if errors.Is(err, ErrChildNotFound) {
			httpx.WriteError(c, http.StatusNotFound, "NOT_FOUND", "Profil anak tidak ditemukan")
			return
		}
		httpx.WriteError(c, http.StatusInternalServerError, "INTERNAL_ERROR", "Gagal menghapus profil anak")
		return
	}
	httpx.Success(c, http.StatusOK, gin.H{"deleted": true})
}
