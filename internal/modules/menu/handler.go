package menu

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

// ListIngredients godoc
// @Summary      List common household MPASI ingredients for G-Menu checklist
// @Tags         G-Menu
// @Security     BearerAuth
// @Produce      json
// @Success      200  {object}  httpx.WebResponse{data=[]datasets.HouseholdIngredient}
// @Router       /api/v1/menu/ingredients [get]
func (h *Handler) ListIngredients(c *gin.Context) {
	httpx.Success(c, http.StatusOK, h.svc.ListIngredients())
}

// GetPantry godoc
// @Summary      Get saved household pantry ingredient keys for a child
// @Tags         G-Menu
// @Security     BearerAuth
// @Produce      json
// @Param        childId  path      string  true  "Child UUID"
// @Success      200      {object}  httpx.WebResponse
// @Router       /api/v1/children/{childId}/menu/pantry [get]
func (h *Handler) GetPantry(c *gin.Context) {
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
	res, err := h.svc.GetPantry(c.Request.Context(), userID, childID)
	if err != nil {
		if errors.Is(err, ErrChildNotFound) {
			httpx.WriteError(c, http.StatusNotFound, "NOT_FOUND", "Profil anak tidak ditemukan")
			return
		}
		httpx.WriteError(c, http.StatusInternalServerError, "INTERNAL_ERROR", "Gagal memuat daftar bahan")
		return
	}
	httpx.Success(c, http.StatusOK, gin.H{"ingredient_keys": res})
}

// SavePantry godoc
// @Summary      Save available household ingredient keys for a child
// @Tags         G-Menu
// @Security     BearerAuth
// @Accept       json
// @Produce      json
// @Param        childId  path      string             true  "Child UUID"
// @Param        request  body      SavePantryRequest  true  "Ingredient keys"
// @Success      200      {object}  httpx.WebResponse
// @Router       /api/v1/children/{childId}/menu/pantry [put]
func (h *Handler) SavePantry(c *gin.Context) {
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
	var req SavePantryRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.WriteValidationError(c, err)
		return
	}
	res, err := h.svc.SavePantry(c.Request.Context(), userID, childID, req.IngredientKeys)
	if err != nil {
		if errors.Is(err, ErrChildNotFound) {
			httpx.WriteError(c, http.StatusNotFound, "NOT_FOUND", "Profil anak tidak ditemukan")
			return
		}
		if errors.Is(err, ErrInvalidPantryKey) {
			httpx.WriteError(c, http.StatusBadRequest, "INVALID_INGREDIENT", "Pilihan bahan makanan tidak valid")
			return
		}
		httpx.WriteError(c, http.StatusInternalServerError, "INTERNAL_ERROR", "Gagal menyimpan daftar bahan")
		return
	}
	httpx.Success(c, http.StatusOK, gin.H{"ingredient_keys": res})
}

// Recommend godoc
// @Summary      Recommend top 3 age-safe MPASI menus closing today's nutrient gaps
// @Tags         G-Menu
// @Security     BearerAuth
// @Accept       json
// @Produce      json
// @Param        childId  path      string                true  "Child UUID"
// @Param        request  body      RecommendMenuRequest  true  "Pantry & meal type filter"
// @Success      200      {object}  httpx.WebResponse{data=RecommendMenuResponse}
// @Router       /api/v1/children/{childId}/menu/recommend [post]
func (h *Handler) Recommend(c *gin.Context) {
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
	var req RecommendMenuRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.WriteValidationError(c, err)
		return
	}
	res, err := h.svc.Recommend(c.Request.Context(), userID, childID, req)
	if err != nil {
		switch {
		case errors.Is(err, ErrChildNotFound):
			httpx.WriteError(c, http.StatusNotFound, "NOT_FOUND", "Profil anak tidak ditemukan")
		case errors.Is(err, ErrInvalidPantryKey):
			httpx.WriteError(c, http.StatusBadRequest, "INVALID_INGREDIENT", "Pilihan bahan makanan tidak valid")
		case errors.Is(err, ErrInvalidDate):
			httpx.WriteError(c, http.StatusBadRequest, "INVALID_DATE", "Tanggal tidak valid")
		case errors.Is(err, ErrNotMPASIEligible):
			httpx.WriteError(c, http.StatusUnprocessableEntity, "AGE_OUT_OF_RANGE", "Usia anak di luar rentang MPASI (6–59 bulan)")
		case errors.Is(err, ErrAgeOutOfRange):
			httpx.WriteError(c, http.StatusUnprocessableEntity, "AGE_OUT_OF_RANGE", "Usia anak di luar rentang referensi AKG")
		default:
			httpx.WriteError(c, http.StatusInternalServerError, "INTERNAL_ERROR", "Gagal memuat rekomendasi menu")
		}
		return
	}
	httpx.Success(c, http.StatusOK, res)
}

// GetRecipeDetail godoc
// @Summary      Get MPASI recipe detail with age-appropriate steps (Groq) and TKPI nutrients
// @Tags         G-Menu
// @Security     BearerAuth
// @Produce      json
// @Param        recipeId  path      string  true   "Recipe ID (e.g. mpasi_001)"
// @Param        child_id  query     string  false  "Optional Child UUID for age-safety & texture"
// @Success      200       {object}  httpx.WebResponse{data=RecipeDetailDTO}
// @Router       /api/v1/menu/recipes/{recipeId} [get]
func (h *Handler) GetRecipeDetail(c *gin.Context) {
	userID, ok := middleware.GetUserID(c)
	if !ok {
		httpx.WriteError(c, http.StatusUnauthorized, "UNAUTHORIZED", "Autentikasi diperlukan")
		return
	}
	var childID *uuid.UUID
	if rawChildID := c.Query("child_id"); rawChildID != "" {
		parsed, err := uuid.Parse(rawChildID)
		if err != nil {
			httpx.WriteError(c, http.StatusBadRequest, "INVALID_ID", "ID anak tidak valid")
			return
		}
		childID = &parsed
	}
	res, err := h.svc.GetRecipeDetail(c.Request.Context(), userID, childID, c.Param("recipeId"))
	if err != nil {
		switch {
		case errors.Is(err, ErrRecipeNotFound):
			httpx.WriteError(c, http.StatusNotFound, "NOT_FOUND", "Resep tidak ditemukan")
		case errors.Is(err, ErrChildNotFound):
			httpx.WriteError(c, http.StatusNotFound, "NOT_FOUND", "Profil anak tidak ditemukan")
		case errors.Is(err, ErrUnsafeForAge):
			httpx.WriteError(c, http.StatusBadRequest, "UNSAFE_FOR_AGE", "Resep ini belum sesuai untuk usia anak")
		default:
			httpx.WriteError(c, http.StatusInternalServerError, "INTERNAL_ERROR", "Gagal memuat detail resep")
		}
		return
	}
	httpx.Success(c, http.StatusOK, res)
}

// LogRecipe godoc
// @Summary      Mark recommended recipe as cooked/given and record it into G-NutriLog
// @Tags         G-Menu
// @Security     BearerAuth
// @Accept       json
// @Produce      json
// @Param        childId   path      string            true  "Child UUID"
// @Param        recipeId  path      string            true  "Recipe ID"
// @Param        request   body      LogRecipeRequest  true  "Portion & meal time"
// @Success      201       {object}  httpx.WebResponse{data=nutrilog.FoodLogDTO}
// @Router       /api/v1/children/{childId}/menu/recipes/{recipeId}/log [post]
func (h *Handler) LogRecipe(c *gin.Context) {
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
	var req LogRecipeRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.WriteValidationError(c, err)
		return
	}
	res, err := h.svc.LogRecipe(c.Request.Context(), userID, childID, c.Param("recipeId"), req)
	if err != nil {
		switch {
		case errors.Is(err, ErrRecipeNotFound):
			httpx.WriteError(c, http.StatusNotFound, "NOT_FOUND", "Resep tidak ditemukan")
		case errors.Is(err, ErrChildNotFound):
			httpx.WriteError(c, http.StatusNotFound, "NOT_FOUND", "Profil anak tidak ditemukan")
		case errors.Is(err, ErrUnsafeForAge):
			httpx.WriteError(c, http.StatusUnprocessableEntity, "UNSAFE_FOR_AGE", "Resep ini belum sesuai untuk usia anak")
		case errors.Is(err, ErrInvalidDate):
			httpx.WriteError(c, http.StatusBadRequest, "INVALID_DATE", "Tanggal tidak valid")
		case errors.Is(err, ErrInvalidPortion):
			httpx.WriteError(c, http.StatusBadRequest, "INVALID_REQUEST", "Porsi harus lebih dari 0 dan maksimal 3")
		case errors.Is(err, ErrInvalidItem):
			httpx.WriteError(c, http.StatusBadRequest, "INVALID_REQUEST", "Data bahan makanan resep tidak valid")
		case errors.Is(err, ErrNotMPASIEligible):
			httpx.WriteError(c, http.StatusUnprocessableEntity, "NOT_MPASI_ELIGIBLE", "Usia anak di luar rentang MPASI (6–59 bulan)")
		default:
			httpx.WriteError(c, http.StatusInternalServerError, "INTERNAL_ERROR", "Gagal mencatat resep")
		}
		return
	}
	httpx.Success(c, http.StatusCreated, res)
}
