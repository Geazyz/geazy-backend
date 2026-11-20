package auth

import (
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/Geazyz/geazy-backend/internal/authutil"
	"github.com/Geazyz/geazy-backend/internal/httpx"
	"github.com/Geazyz/geazy-backend/internal/middleware"
	"github.com/gin-gonic/gin"
)

const (
	refreshCookieName   = "geazy_refresh"
	oauthStateCookie    = "geazy_oauth_state"
	oauthVerifierCookie = "geazy_oauth_verifier"
)

type HandlerOptions struct {
	Secure        bool
	Domain        string
	SameSite      string
	RefreshExpiry time.Duration
	FrontendURL   string
}

type Handler struct {
	svc           *Service
	secure        bool
	domain        string
	sameSite      http.SameSite
	refreshMaxAge int
	frontendURL   string
}

func NewHandler(svc *Service, opts HandlerOptions) *Handler {
	return &Handler{
		svc:           svc,
		secure:        opts.Secure,
		domain:        opts.Domain,
		sameSite:      parseSameSite(opts.SameSite),
		refreshMaxAge: int(opts.RefreshExpiry.Seconds()),
		frontendURL:   strings.TrimRight(opts.FrontendURL, "/"),
	}
}

// Register godoc
// @Summary      Register a parent account
// @Tags         Auth
// @Accept       json
// @Produce      json
// @Param        request  body      RegisterRequest  true  "Registration payload"
// @Success      201      {object}  httpx.WebResponse{data=AuthResponse}
// @Failure      400      {object}  httpx.WebResponse
// @Failure      409      {object}  httpx.WebResponse
// @Router       /api/v1/auth/register [post]
func (h *Handler) Register(c *gin.Context) {
	var req RegisterRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.WriteValidationError(c, err)
		return
	}
	res, err := h.svc.Register(c.Request.Context(), req, requestMeta(c))
	if err != nil {
		switch {
		case errors.Is(err, ErrEmailExists):
			httpx.WriteError(c, http.StatusConflict, "EMAIL_EXISTS", "Email is already registered")
		case errors.Is(err, ErrWeakPassword):
			httpx.WriteError(c, http.StatusBadRequest, "WEAK_PASSWORD", "Password is too weak. Use at least 10 characters and avoid common or personal information.")
		case errors.Is(err, ErrInvalidRequest):
			httpx.WriteError(c, http.StatusBadRequest, "INVALID_REQUEST", "Display name is required")
		case errors.Is(err, ErrTooManyRequests):
			httpx.WriteError(c, http.StatusTooManyRequests, "RATE_LIMITED", "Too many requests, please try again later")
		default:
			httpx.WriteError(c, http.StatusInternalServerError, "INTERNAL_ERROR", "Failed to register user")
		}
		return
	}
	h.setRefreshCookie(c, res.RefreshToken, res.RefreshExpiry)
	httpx.Success(c, http.StatusCreated, res.AuthResponse)
}

// Login godoc
// @Summary      Authenticate user and issue access + refresh tokens
// @Tags         Auth
// @Accept       json
// @Produce      json
// @Param        request  body      LoginRequest  true  "Login payload"
// @Success      200      {object}  httpx.WebResponse{data=AuthResponse}
// @Failure      401      {object}  httpx.WebResponse
// @Router       /api/v1/auth/login [post]
func (h *Handler) Login(c *gin.Context) {
	var req LoginRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.WriteValidationError(c, err)
		return
	}
	res, err := h.svc.Login(c.Request.Context(), req, requestMeta(c))
	if err != nil {
		switch {
		case errors.Is(err, ErrInvalidCredentials):
			httpx.WriteError(c, http.StatusUnauthorized, "INVALID_CREDENTIALS", "Invalid email or password")
		case errors.Is(err, ErrEmailNotVerified):
			httpx.WriteError(c, http.StatusForbidden, "EMAIL_NOT_VERIFIED", "Email belum diverifikasi. Silakan masukkan kode OTP yang telah dikirim ke email Anda untuk mengaktifkan akun.")
		case errors.Is(err, ErrTooManyRequests):
			httpx.WriteError(c, http.StatusTooManyRequests, "RATE_LIMITED", "Too many login attempts, please try again later")
		default:
			httpx.WriteError(c, http.StatusInternalServerError, "INTERNAL_ERROR", "Failed to login")
		}
		return
	}
	h.setRefreshCookie(c, res.RefreshToken, res.RefreshExpiry)
	httpx.Success(c, http.StatusOK, res.AuthResponse)
}

// VerifyEmail godoc
// @Summary      Verify user email using 5-digit OTP
// @Tags         Auth
// @Accept       json
// @Produce      json
// @Param        request  body      VerifyEmailRequest  true  "Verification payload"
// @Success      200      {object}  httpx.WebResponse{data=AuthResponse}
// @Failure      400      {object}  httpx.WebResponse
// @Failure      429      {object}  httpx.WebResponse
// @Router       /api/v1/auth/verify-email [post]
func (h *Handler) VerifyEmail(c *gin.Context) {
	var req VerifyEmailRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.WriteValidationError(c, err)
		return
	}
	res, err := h.svc.VerifyEmail(c.Request.Context(), req, requestMeta(c))
	if err != nil {
		switch {
		case errors.Is(err, ErrInvalidOTP):
			httpx.WriteError(c, http.StatusBadRequest, "INVALID_OTP", "Kode OTP verifikasi salah atau sudah kedaluwarsa")
		case errors.Is(err, ErrOTPLocked):
			httpx.WriteError(c, http.StatusTooManyRequests, "OTP_LOCKED", "Terlalu banyak percobaan salah. Silakan minta kode verifikasi baru.")
		case errors.Is(err, ErrTooManyRequests):
			httpx.WriteError(c, http.StatusTooManyRequests, "RATE_LIMITED", "Terlalu banyak permintaan, silakan coba lagi nanti")
		default:
			httpx.WriteError(c, http.StatusInternalServerError, "INTERNAL_ERROR", "Gagal memverifikasi email")
		}
		return
	}
	h.setRefreshCookie(c, res.RefreshToken, res.RefreshExpiry)
	httpx.Success(c, http.StatusOK, res.AuthResponse)
}

// ResendVerification godoc
// @Summary      Resend account verification OTP
// @Tags         Auth
// @Accept       json
// @Produce      json
// @Param        request  body      ResendVerificationRequest  true  "Email payload"
// @Success      200      {object}  httpx.WebResponse{data=MessageResponse}
// @Router       /api/v1/auth/resend-verification [post]
func (h *Handler) ResendVerification(c *gin.Context) {
	var req ResendVerificationRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.WriteValidationError(c, err)
		return
	}
	res, err := h.svc.ResendVerification(c.Request.Context(), req, requestMeta(c))
	if err != nil {
		var cooldownErr *ErrCooldownActive
		if errors.As(err, &cooldownErr) {
			c.Header("Retry-After", strconv.Itoa(cooldownErr.RemainingSeconds))
			httpx.WriteError(c, http.StatusTooManyRequests, "COOLDOWN_ACTIVE", cooldownErr.Error())
			return
		}
		if errors.Is(err, ErrTooManyRequests) {
			httpx.WriteError(c, http.StatusTooManyRequests, "RATE_LIMITED", "Terlalu banyak permintaan, silakan coba lagi nanti")
			return
		}
		httpx.WriteError(c, http.StatusInternalServerError, "INTERNAL_ERROR", "Gagal mengirim ulang kode verifikasi")
		return
	}
	httpx.Success(c, http.StatusOK, res)
}

// Refresh godoc
// @Summary      Rotate refresh token and issue new access token
// @Tags         Auth
// @Accept       json
// @Produce      json
// @Param        request  body      RefreshRequest  false  "Optional refresh token for non-browser clients"
// @Success      200      {object}  httpx.WebResponse{data=AuthResponse}
// @Failure      401      {object}  httpx.WebResponse
// @Router       /api/v1/auth/refresh [post]
func (h *Handler) Refresh(c *gin.Context) {
	token := h.refreshTokenFromRequest(c)
	res, err := h.svc.Refresh(c.Request.Context(), token, requestMeta(c))
	if err != nil {
		h.clearRefreshCookie(c)
		httpx.WriteError(c, http.StatusUnauthorized, "INVALID_REFRESH_TOKEN", "Invalid or expired refresh token")
		return
	}
	h.setRefreshCookie(c, res.RefreshToken, res.RefreshExpiry)
	httpx.Success(c, http.StatusOK, res.AuthResponse)
}

// Logout godoc
// @Summary      Revoke the current refresh token and clear its cookie
// @Tags         Auth
// @Accept       json
// @Produce      json
// @Param        request  body      RefreshRequest  false  "Optional refresh token for non-browser clients"
// @Success      200      {object}  httpx.WebResponse
// @Router       /api/v1/auth/logout [post]
func (h *Handler) Logout(c *gin.Context) {
	token := h.refreshTokenFromRequest(c)
	authHeader := c.GetHeader("Authorization")
	accessToken := strings.TrimSpace(strings.TrimPrefix(authHeader, "Bearer "))
	h.svc.Logout(c.Request.Context(), token, accessToken)
	h.clearRefreshCookie(c)
	httpx.Success(c, http.StatusOK, gin.H{"logged_out": true})
}

// ForgotPassword godoc
// @Summary      Request a 5-digit password reset OTP by email
// @Tags         Auth
// @Accept       json
// @Produce      json
// @Param        request  body      ForgotPasswordRequest  true  "Account email"
// @Success      200      {object}  httpx.WebResponse{data=MessageResponse}
// @Failure      400      {object}  httpx.WebResponse
// @Failure      429      {object}  httpx.WebResponse
// @Router       /api/v1/auth/forgot-password [post]
func (h *Handler) ForgotPassword(c *gin.Context) {
	var req ForgotPasswordRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.WriteValidationError(c, err)
		return
	}
	res, err := h.svc.ForgotPassword(c.Request.Context(), req, requestMeta(c))
	if err != nil {
		var cooldownErr *ErrCooldownActive
		if errors.As(err, &cooldownErr) {
			c.Header("Retry-After", strconv.Itoa(cooldownErr.RemainingSeconds))
			httpx.WriteError(c, http.StatusTooManyRequests, "COOLDOWN_ACTIVE", cooldownErr.Error())
			return
		}
		if errors.Is(err, ErrTooManyRequests) {
			httpx.WriteError(c, http.StatusTooManyRequests, "RATE_LIMITED", "Terlalu banyak permintaan reset, silakan coba lagi nanti")
			return
		}
		httpx.WriteError(c, http.StatusInternalServerError, "INTERNAL_ERROR", "Gagal memproses permintaan reset password")
		return
	}
	httpx.Success(c, http.StatusOK, res)
}

// ResendOTP godoc
// @Summary      Resend 5-digit OTP code for password reset with cooldown enforcement
// @Tags         Auth
// @Accept       json
// @Produce      json
// @Param        request  body      ResendOTPRequest  true  "Account email"
// @Success      200      {object}  httpx.WebResponse{data=MessageResponse}
// @Failure      400      {object}  httpx.WebResponse
// @Failure      429      {object}  httpx.WebResponse
// @Router       /api/v1/auth/resend-otp [post]
func (h *Handler) ResendOTP(c *gin.Context) {
	var req ResendOTPRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.WriteValidationError(c, err)
		return
	}
	res, err := h.svc.ResendOTP(c.Request.Context(), req, requestMeta(c))
	if err != nil {
		var cooldownErr *ErrCooldownActive
		if errors.As(err, &cooldownErr) {
			c.Header("Retry-After", strconv.Itoa(cooldownErr.RemainingSeconds))
			httpx.WriteError(c, http.StatusTooManyRequests, "COOLDOWN_ACTIVE", cooldownErr.Error())
			return
		}
		if errors.Is(err, ErrTooManyRequests) {
			httpx.WriteError(c, http.StatusTooManyRequests, "RATE_LIMITED", "Terlalu banyak permintaan reset, silakan coba lagi nanti")
			return
		}
		httpx.WriteError(c, http.StatusInternalServerError, "INTERNAL_ERROR", "Gagal mengirimkan kode OTP")
		return
	}
	httpx.Success(c, http.StatusOK, res)
}

// VerifyOTP godoc
// @Summary      Verify 5-digit OTP code for password reset
// @Tags         Auth
// @Accept       json
// @Produce      json
// @Param        request  body      VerifyOTPRequest  true  "Email and 5-digit OTP code"
// @Success      200      {object}  httpx.WebResponse{data=object}
// @Failure      400      {object}  httpx.WebResponse
// @Router       /api/v1/auth/verify-otp [post]
func (h *Handler) VerifyOTP(c *gin.Context) {
	var req VerifyOTPRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.WriteValidationError(c, err)
		return
	}
	resetToken, err := h.svc.VerifyOTP(c.Request.Context(), req)
	if err != nil {
		switch {
		case errors.Is(err, ErrInvalidOTP):
			httpx.WriteError(c, http.StatusBadRequest, "INVALID_OTP", "Kode OTP salah atau sudah kedaluwarsa")
		case errors.Is(err, ErrOTPLocked):
			httpx.WriteError(c, http.StatusTooManyRequests, "OTP_LOCKED", "Terlalu banyak percobaan salah. Silakan minta kode OTP baru")
		default:
			httpx.WriteError(c, http.StatusInternalServerError, "INTERNAL_ERROR", "Gagal memverifikasi OTP")
		}
		return
	}
	httpx.Success(c, http.StatusOK, gin.H{"reset_token": resetToken})
}

// ResetPassword godoc
// @Summary      Set a new password using a single-use reset token
// @Tags         Auth
// @Accept       json
// @Produce      json
// @Param        request  body      ResetPasswordRequest  true  "Reset token and new password"
// @Success      200      {object}  httpx.WebResponse{data=MessageResponse}
// @Failure      400      {object}  httpx.WebResponse
// @Router       /api/v1/auth/reset-password [post]
func (h *Handler) ResetPassword(c *gin.Context) {
	var req ResetPasswordRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.WriteValidationError(c, err)
		return
	}
	err := h.svc.ResetPassword(c.Request.Context(), req)
	if err != nil {
		switch {
		case errors.Is(err, ErrInvalidResetToken), errors.Is(err, ErrInvalidOTP):
			httpx.WriteError(c, http.StatusBadRequest, "INVALID_RESET_TOKEN", "Tautan atau token reset ini tidak valid, kedaluwarsa, atau telah digunakan")
		case errors.Is(err, ErrWeakPassword):
			httpx.WriteError(c, http.StatusBadRequest, "WEAK_PASSWORD", "Password terlalu lemah. Gunakan minimal 10 karakter.")
		default:
			httpx.WriteError(c, http.StatusInternalServerError, "INTERNAL_ERROR", "Gagal mereset password")
		}
		return
	}
	h.clearRefreshCookie(c)
	httpx.Success(c, http.StatusOK, MessageResponse{Message: "Password telah berhasil direset. Silakan masuk dengan password baru."})
}

// ChangePassword godoc
// @Summary      Change password for logged-in user with old password
// @Tags         Auth
// @Security     BearerAuth
// @Accept       json
// @Produce      json
// @Param        request  body      ChangePasswordRequest  true  "Current and new password"
// @Success      200      {object}  httpx.WebResponse{data=MessageResponse}
// @Failure      400      {object}  httpx.WebResponse
// @Failure      401      {object}  httpx.WebResponse
// @Router       /api/v1/auth/change-password [post]
func (h *Handler) ChangePassword(c *gin.Context) {
	userID, ok := middleware.GetUserID(c)
	if !ok {
		httpx.WriteError(c, http.StatusUnauthorized, "UNAUTHORIZED", "Unauthorized")
		return
	}
	var req ChangePasswordRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.WriteValidationError(c, err)
		return
	}
	if err := h.svc.ChangePassword(c.Request.Context(), userID, req); err != nil {
		switch {
		case errors.Is(err, ErrWrongPassword):
			httpx.WriteError(c, http.StatusBadRequest, "WRONG_PASSWORD", "Password lama tidak sesuai")
		case errors.Is(err, ErrPasswordUnchanged):
			httpx.WriteError(c, http.StatusBadRequest, "PASSWORD_UNCHANGED", "Password baru tidak boleh sama dengan password lama")
		case errors.Is(err, ErrWeakPassword):
			httpx.WriteError(c, http.StatusBadRequest, "WEAK_PASSWORD", "Password terlalu lemah. Minimal 10 karakter.")
		default:
			httpx.WriteError(c, http.StatusInternalServerError, "INTERNAL_ERROR", "Gagal mengubah password")
		}
		return
	}
	httpx.Success(c, http.StatusOK, MessageResponse{Message: "Password berhasil diubah. Silakan gunakan password baru pada sesi berikutnya."})
}

// Me godoc
// @Summary      Get current authenticated user profile
// @Tags         Auth
// @Security     BearerAuth
// @Produce      json
// @Success      200  {object}  httpx.WebResponse{data=UserDTO}
// @Failure      401  {object}  httpx.WebResponse
// @Router       /api/v1/auth/me [get]
func (h *Handler) Me(c *gin.Context) {
	userID, ok := middleware.GetUserID(c)
	if !ok {
		httpx.WriteError(c, http.StatusUnauthorized, "UNAUTHORIZED", "Unauthorized")
		return
	}
	u, err := h.svc.Me(c.Request.Context(), userID)
	if err != nil {
		httpx.WriteError(c, http.StatusNotFound, "NOT_FOUND", "User not found")
		return
	}
	httpx.Success(c, http.StatusOK, u)
}

// GoogleStart godoc
// @Summary      Start Google OAuth (PKCE + state)
// @Tags         Auth
// @Success      302
// @Router       /api/v1/auth/google/start [get]
func (h *Handler) GoogleStart(c *gin.Context) {
	if !h.svc.GoogleEnabled() {
		h.redirectError(c, "google_unavailable")
		return
	}
	state, err := authutil.NewOpaqueToken()
	if err != nil {
		h.redirectError(c, "google_unavailable")
		return
	}
	verifier, err := authutil.NewOpaqueToken()
	if err != nil {
		h.redirectError(c, "google_unavailable")
		return
	}
	sum := sha256.Sum256([]byte(verifier))
	challenge := base64.RawURLEncoding.EncodeToString(sum[:])

	authURL, err := h.svc.GoogleAuthURL(state, challenge)
	if err != nil {
		h.redirectError(c, "google_unavailable")
		return
	}
	h.setOAuthCookie(c, oauthStateCookie, state)
	h.setOAuthCookie(c, oauthVerifierCookie, verifier)
	c.Redirect(http.StatusFound, authURL)
}

// GoogleCallback godoc
// @Summary      Google OAuth callback
// @Tags         Auth
// @Param        code   query  string  false  "Authorization code"
// @Param        state  query  string  false  "OAuth state"
// @Param        error  query  string  false  "Provider error"
// @Success      302
// @Router       /api/v1/auth/google/callback [get]
func (h *Handler) GoogleCallback(c *gin.Context) {
	stateCookie, _ := c.Cookie(oauthStateCookie)
	verifier, _ := c.Cookie(oauthVerifierCookie)
	h.clearOAuthCookies(c)

	if c.Query("error") != "" {
		h.svc.logger.Warn("google_callback_provider_error",
			"error", c.Query("error"),
			"error_description", c.Query("error_description"),
		)
		h.redirectError(c, "google_cancelled")
		return
	}
	if c.Query("code") == "" {
		h.svc.logger.Warn("google_callback_missing_code")
		h.redirectError(c, "google_cancelled")
		return
	}
	if stateCookie == "" || verifier == "" {
		h.svc.logger.Warn("google_callback_missing_cookies",
			"has_state_cookie", stateCookie != "",
			"has_verifier_cookie", verifier != "",
			"cookie_domain", h.domain,
			"host", c.Request.Host,
		)
		h.redirectError(c, "google_cancelled")
		return
	}
	if subtle.ConstantTimeCompare([]byte(stateCookie), []byte(c.Query("state"))) != 1 {
		h.svc.logger.Warn("google_callback_state_mismatch",
			"cookie_state_len", len(stateCookie),
			"query_state_len", len(c.Query("state")),
		)
		h.redirectError(c, "invalid_state")
		return
	}

	res, err := h.svc.GoogleCallback(c.Request.Context(), c.Query("code"), verifier, requestMeta(c))
	if err != nil {
		h.svc.logger.Error("google_callback_exchange_failed", "error", err)
		switch {
		case errors.Is(err, ErrOAuthEmailUnverified):
			h.redirectError(c, "email_unverified")
		case errors.Is(err, ErrOAuthAccountConflict):
			h.redirectError(c, "account_conflict")
		default:
			h.redirectError(c, "google_failed")
		}
		return
	}

	h.setRefreshCookie(c, res.RefreshToken, res.RefreshExpiry)
	redirect := h.frontendURL + "/auth/callback?status=success"
	c.Redirect(http.StatusFound, redirect)
}

func (h *Handler) refreshTokenFromRequest(c *gin.Context) string {
	if cookie, err := c.Cookie(refreshCookieName); err == nil && cookie != "" {
		return cookie
	}
	var req RefreshRequest
	if err := c.ShouldBindJSON(&req); err == nil {
		return req.RefreshToken
	}
	return ""
}

func (h *Handler) setRefreshCookie(c *gin.Context, token string, expires time.Time) {
	maxAge := int(time.Until(expires).Seconds())
	if maxAge <= 0 {
		maxAge = h.refreshMaxAge
	}
	http.SetCookie(c.Writer, &http.Cookie{
		Name:     refreshCookieName,
		Value:    token,
		Path:     "/api/v1/auth",
		Domain:   h.domain,
		MaxAge:   maxAge,
		Expires:  expires,
		HttpOnly: true,
		Secure:   h.secure,
		SameSite: h.sameSite,
	})
}

func (h *Handler) clearRefreshCookie(c *gin.Context) {
	http.SetCookie(c.Writer, &http.Cookie{
		Name:     refreshCookieName,
		Value:    "",
		Path:     "/api/v1/auth",
		Domain:   h.domain,
		MaxAge:   -1,
		Expires:  time.Unix(0, 0),
		HttpOnly: true,
		Secure:   h.secure,
		SameSite: h.sameSite,
	})
}

func (h *Handler) setOAuthCookie(c *gin.Context, name, value string) {
	http.SetCookie(c.Writer, &http.Cookie{
		Name:     name,
		Value:    value,
		Path:     "/api/v1/auth",
		Domain:   h.domain,
		MaxAge:   600,
		Expires:  time.Now().Add(10 * time.Minute),
		HttpOnly: true,
		Secure:   h.secure,
		SameSite: http.SameSiteLaxMode,
	})
}

func (h *Handler) clearOAuthCookies(c *gin.Context) {
	for _, name := range []string{oauthStateCookie, oauthVerifierCookie} {
		http.SetCookie(c.Writer, &http.Cookie{
			Name:     name,
			Value:    "",
			Path:     "/api/v1/auth",
			Domain:   h.domain,
			MaxAge:   -1,
			Expires:  time.Unix(0, 0),
			HttpOnly: true,
			Secure:   h.secure,
			SameSite: http.SameSiteLaxMode,
		})
	}
}

func (h *Handler) redirectError(c *gin.Context, code string) {
	redirect := h.frontendURL + "/auth/callback?error=" + url.QueryEscape(code)
	c.Redirect(http.StatusFound, redirect)
}

func requestMeta(c *gin.Context) ClientMeta {
	return ClientMeta{IP: c.ClientIP(), UserAgent: c.Request.UserAgent()}
}

func parseSameSite(value string) http.SameSite {
	switch strings.ToLower(value) {
	case "strict":
		return http.SameSiteStrictMode
	case "none":
		return http.SameSiteNoneMode
	default:
		return http.SameSiteLaxMode
	}
}
