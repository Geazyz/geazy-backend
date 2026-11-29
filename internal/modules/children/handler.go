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
// @Tags         Children
// @Security     BearerAuth
// @Accept       json
// @Produce      json
// @Param        request  body      CreateChildRequest  true  "Child profile payload"
// @Success      201      {object}  httpx.WebResponse{data=ChildDTO}
// @Failure      400      {object}  httpx.WebResponse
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
// @Tags         Children
// @Security     BearerAuth
// @Produce      json
// @Success      200  {object}  httpx.WebResponse{data=[]ChildDTO}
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
// @Tags         Children
// @Security     BearerAuth
// @Produce      json
// @Param        childId  path      string  true  "Child UUID"
// @Success      200      {object}  httpx.WebResponse{data=ChildDTO}
// @Failure      404      {object}  httpx.WebResponse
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
// @Tags         Children
// @Security     BearerAuth
// @Accept       json
// @Produce      json
// @Param        childId  path      string              true  "Child UUID"
// @Param        request  body      UpdateChildRequest  true  "Child update payload"
// @Success      200      {object}  httpx.WebResponse{data=ChildDTO}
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
// @Tags         Children
// @Security     BearerAuth
// @Produce      json
// @Param        childId  path      string  true  "Child UUID"
// @Success      200      {object}  httpx.WebResponse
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
