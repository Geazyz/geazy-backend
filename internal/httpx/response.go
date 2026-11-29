package httpx

import (
	"errors"
	"math"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/go-playground/validator/v10"
)

type FieldError struct {
	Field   string `json:"field"`
	Tag     string `json:"tag"`
	Value   string `json:"value,omitempty"`
	Message string `json:"message"`
}

type ErrorDetail struct {
	Code    string       `json:"code"`
	Message string       `json:"message"`
	Details []FieldError `json:"details,omitempty"`
}

type Meta struct {
	Page       int   `json:"page"`
	Limit      int   `json:"limit"`
	TotalItems int64 `json:"total_items,omitempty"`
	TotalPages int   `json:"total_pages,omitempty"`
}

type WebResponse struct {
	Success   bool         `json:"success"`
	Data      any          `json:"data,omitempty"`
	Meta      *Meta        `json:"meta,omitempty"`
	Error     *ErrorDetail `json:"error,omitempty"`
	RequestID string       `json:"request_id,omitempty"`
}

func NewMeta(page, limit int, totalItems int64) *Meta {
	totalPages := 0
	if limit > 0 && totalItems > 0 {
		totalPages = int(math.Ceil(float64(totalItems) / float64(limit)))
	}
	return &Meta{
		Page:       page,
		Limit:      limit,
		TotalItems: totalItems,
		TotalPages: totalPages,
	}
}

func Success(c *gin.Context, status int, data any) {
	c.JSON(status, WebResponse{
		Success:   true,
		Data:      data,
		RequestID: getRequestID(c),
	})
}

func SuccessPaginated(c *gin.Context, status int, data any, meta *Meta) {
	c.JSON(status, WebResponse{
		Success:   true,
		Data:      data,
		Meta:      meta,
		RequestID: getRequestID(c),
	})
}

func WriteError(c *gin.Context, status int, code, message string) {
	c.AbortWithStatusJSON(status, WebResponse{
		Success: false,
		Error: &ErrorDetail{
			Code:    code,
			Message: message,
		},
		RequestID: getRequestID(c),
	})
}

func WriteValidationError(c *gin.Context, err error) {
	var valErrs validator.ValidationErrors
	if !errors.As(err, &valErrs) {
		WriteError(c, http.StatusBadRequest, "INVALID_REQUEST", "Format permintaan tidak valid")
		return
	}

	details := make([]FieldError, 0, len(valErrs))
	for _, fe := range valErrs {
		details = append(details, FieldError{
			Field:   fe.Field(),
			Tag:     fe.Tag(),
			Value:   fe.Param(),
			Message: msgForTag(fe.Tag(), fe.Param()),
		})
	}

	c.AbortWithStatusJSON(http.StatusBadRequest, WebResponse{
		Success: false,
		Error: &ErrorDetail{
			Code:    "VALIDATION_ERROR",
			Message: "Data yang dimasukkan tidak valid",
			Details: details,
		},
		RequestID: getRequestID(c),
	})
}

func getRequestID(c *gin.Context) string {
	if v, ok := c.Get("request_id"); ok {
		if s, ok := v.(string); ok {
			return s
		}
	}
	return ""
}

func msgForTag(tag, param string) string {
	switch tag {
	case "required":
		return "Field ini wajib diisi"
	case "email":
		return "Format email tidak valid"
	case "min", "gte":
		return "Minimal " + param
	case "max", "lte":
		return "Maksimal " + param
	case "gt":
		return "Harus lebih besar dari " + param
	case "lt":
		return "Harus lebih kecil dari " + param
	case "oneof":
		return "Harus salah satu dari: " + param
	default:
		return "Nilai tidak valid"
	}
}
