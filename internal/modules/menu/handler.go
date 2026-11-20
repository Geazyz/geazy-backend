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
		httpx.WriteError(c, http.StatusUnauthorized, "UNAUTHORIZED", "Unauthorized")
		return
	}
	childID, err := uuid.Parse(c.Param("childId"))
	if err != nil {
		httpx.WriteError(c, http.StatusBadRequest, "INVALID_ID", "Invalid childId")
		return
	}
	res, err := h.svc.GetPantry(c.Request.Context(), userID, childID)
	if err != nil {
		if errors.Is(err, ErrChildNotFound) {
			httpx.WriteError(c, http.StatusNotFound, "NOT_FOUND", "Child not found")
			return
		}
		httpx.WriteError(c, http.StatusInternalServerError, "INTERNAL_ERROR", "Failed to get pantry")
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
		httpx.WriteError(c, http.StatusUnauthorized, "UNAUTHORIZED", "Unauthorized")
		return
	}
	childID, err := uuid.Parse(c.Param("childId"))
	if err != nil {
		httpx.WriteError(c, http.StatusBadRequest, "INVALID_ID", "Invalid childId")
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
			httpx.WriteError(c, http.StatusNotFound, "NOT_FOUND", "Child not found")
			return
		}
		if errors.Is(err, ErrInvalidPantryKey) {
			httpx.WriteError(c, http.StatusBadRequest, "INVALID_INGREDIENT", err.Error())
			return
		}
		httpx.WriteError(c, http.StatusInternalServerError, "INTERNAL_ERROR", "Failed to save pantry")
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
		httpx.WriteError(c, http.StatusUnauthorized, "UNAUTHORIZED", "Unauthorized")
		return
	}
	childID, err := uuid.Parse(c.Param("childId"))
	if err != nil {
		httpx.WriteError(c, http.StatusBadRequest, "INVALID_ID", "Invalid childId")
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
			httpx.WriteError(c, http.StatusNotFound, "NOT_FOUND", "Child not found")
		case errors.Is(err, ErrInvalidPantryKey):
			httpx.WriteError(c, http.StatusBadRequest, "INVALID_INGREDIENT", err.Error())
		case errors.Is(err, ErrInvalidDate):
			httpx.WriteError(c, http.StatusBadRequest, "INVALID_DATE", err.Error())
		case errors.Is(err, ErrAgeOutOfRange), errors.Is(err, ErrNotMPASIEligible):
			httpx.WriteError(c, http.StatusUnprocessableEntity, "AGE_OUT_OF_RANGE", err.Error())
		default:
			httpx.WriteError(c, http.StatusInternalServerError, "INTERNAL_ERROR", "Failed to recommend menu")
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
		httpx.WriteError(c, http.StatusUnauthorized, "UNAUTHORIZED", "Unauthorized")
		return
	}
	var childID *uuid.UUID
	if rawChildID := c.Query("child_id"); rawChildID != "" {
		parsed, err := uuid.Parse(rawChildID)
		if err != nil {
			httpx.WriteError(c, http.StatusBadRequest, "INVALID_ID", "Invalid child_id")
			return
		}
		childID = &parsed
	}
	res, err := h.svc.GetRecipeDetail(c.Request.Context(), userID, childID, c.Param("recipeId"))
	if err != nil {
		switch {
		case errors.Is(err, ErrRecipeNotFound), errors.Is(err, ErrChildNotFound):
			httpx.WriteError(c, http.StatusNotFound, "NOT_FOUND", err.Error())
		case errors.Is(err, ErrUnsafeForAge):
			httpx.WriteError(c, http.StatusBadRequest, "UNSAFE_FOR_AGE", err.Error())
		default:
			httpx.WriteError(c, http.StatusInternalServerError, "INTERNAL_ERROR", "Failed to get recipe detail")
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
		httpx.WriteError(c, http.StatusUnauthorized, "UNAUTHORIZED", "Unauthorized")
		return
	}
	childID, err := uuid.Parse(c.Param("childId"))
	if err != nil {
		httpx.WriteError(c, http.StatusBadRequest, "INVALID_ID", "Invalid childId")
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
		case errors.Is(err, ErrRecipeNotFound), errors.Is(err, ErrChildNotFound):
			httpx.WriteError(c, http.StatusNotFound, "NOT_FOUND", err.Error())
		case errors.Is(err, ErrUnsafeForAge):
			httpx.WriteError(c, http.StatusUnprocessableEntity, "UNSAFE_FOR_AGE", err.Error())
		case errors.Is(err, ErrInvalidDate):
			httpx.WriteError(c, http.StatusBadRequest, "INVALID_DATE", err.Error())
		case errors.Is(err, ErrInvalidPortion), errors.Is(err, ErrInvalidItem):
			httpx.WriteError(c, http.StatusBadRequest, "INVALID_REQUEST", err.Error())
		case errors.Is(err, ErrNotMPASIEligible):
			httpx.WriteError(c, http.StatusUnprocessableEntity, "NOT_MPASI_ELIGIBLE", err.Error())
		default:
			httpx.WriteError(c, http.StatusInternalServerError, "INTERNAL_ERROR", "Failed to log recipe")
		}
		return
	}
	httpx.Success(c, http.StatusCreated, res)
}
