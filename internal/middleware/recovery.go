package middleware

import (
	"log/slog"
	"net/http"
	"runtime/debug"

	"github.com/Geazyz/geazy-backend/internal/httpx"
	"github.com/gin-gonic/gin"
)

func Recovery(log *slog.Logger) gin.HandlerFunc {
	return func(c *gin.Context) {
		defer func() {
			if rec := recover(); rec != nil {
				reqID, _ := c.Get("request_id")
				log.Error("panic_recovered",
					"request_id", reqID,
					"error", rec,
					"stack", string(debug.Stack()),
				)
				httpx.WriteError(c, http.StatusInternalServerError, "INTERNAL_ERROR", "Terjadi kesalahan pada server")
			}
		}()
		c.Next()
	}
}
