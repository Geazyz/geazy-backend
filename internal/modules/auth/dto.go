package auth

import (
	"time"

	"github.com/google/uuid"
)

type RegisterRequest struct {
	Email       string `json:"email" binding:"required,email,max=254" example:"rina@example.com"`      // Alamat email pengguna
	Password    string `json:"password" binding:"required,min=10,max=128" example:"PasswordKuat2026!"` // Kata sandi minimal 10 karakter
	DisplayName string `json:"display_name" binding:"required,min=2,max=80" example:"Ibu Rina"`        // Nama tampilan orang tua (2-80 karakter)
}

// VerifyEmailRequest is used to verify an account email using a 5-digit OTP.
type VerifyEmailRequest struct {
	Email string `json:"email" binding:"required,email,max=254" example:"rina@example.com"` // Alamat email yang didaftarkan
	OTP   string `json:"otp" binding:"required,len=5" example:"12345"`                      // Kode OTP verifikasi email 5 digit
}

// ResendVerificationRequest requests a new email verification OTP.
type ResendVerificationRequest struct {
	Email string `json:"email" binding:"required,email,max=254" example:"rina@example.com"`
}

type LoginRequest struct {
	Email    string `json:"email" binding:"required,email,max=254" example:"rina@example.com"`
	Password string `json:"password" binding:"required,max=128" example:"PasswordKuat2026!"`
}

type RefreshRequest struct {
	// RefreshToken is optional for browser clients (the HttpOnly cookie is
	// preferred) and supported for API clients that cannot use cookies.
	RefreshToken string `json:"refresh_token" binding:"omitempty,max=512"` // Opsional untuk klien non-browser (klien web memakai cookie HttpOnly geazy_refresh)
}

type ForgotPasswordRequest struct {
	Email string `json:"email" binding:"required,email,max=254" example:"rina@example.com"`
}

// ResendOTPRequest is used to resend a forgot-password OTP with cooldown enforcement.
type ResendOTPRequest struct {
	Email string `json:"email" binding:"required,email,max=254" example:"rina@example.com"`
}

// ResetPasswordRequest supports both the legacy link token and the OTP reset token.
type ResetPasswordRequest struct {
	Token      string `json:"token" binding:"omitempty,min=20,max=1024"`                              // Token reset tautan (legacy)
	ResetToken string `json:"reset_token" binding:"omitempty,min=20,max=1024"`                        // Token reset singkat dari /auth/verify-otp
	Password   string `json:"password" binding:"required,min=10,max=128" example:"PasswordBaru2026!"` // Kata sandi baru minimal 10 karakter
}

// VerifyOTPRequest is used for the OTP-based forgot-password flow (step 2).
type VerifyOTPRequest struct {
	Email string `json:"email" binding:"required,email,max=254" example:"rina@example.com"`
	OTP   string `json:"otp" binding:"required,len=5" example:"12345"` // Kode OTP reset password 5 digit
}

// ResetPasswordWithOTPRequest is step 3 of the OTP flow: set new password
// using the short-lived reset JWT returned by VerifyOTP.
type ResetPasswordWithOTPRequest struct {
	ResetToken string `json:"reset_token" binding:"required,min=20,max=1024"`
	Password   string `json:"password" binding:"required,min=10,max=128" example:"PasswordBaru2026!"`
}

// ChangePasswordRequest is used by authenticated users to change their password.
type ChangePasswordRequest struct {
	OldPassword string `json:"old_password" binding:"required,max=128" example:"PasswordKuat2026!"`
	NewPassword string `json:"new_password" binding:"required,min=10,max=128" example:"PasswordBaru2026!"`
}

type UserDTO struct {
	ID            uuid.UUID `json:"id" example:"550e8400-e29b-41d4-a716-446655440010"`
	Email         string    `json:"email" example:"rina@example.com"`
	DisplayName   string    `json:"display_name" example:"Ibu Rina"`
	Role          string    `json:"role" example:"parent"`
	EmailVerified bool      `json:"email_verified" example:"true"`
	AvatarURL     string    `json:"avatar_url,omitempty" example:"https://lh3.googleusercontent.com/..."`
	CreatedAt     time.Time `json:"created_at" example:"2026-11-29T10:00:00Z"`
}

// RegisterResponse is returned after registration before email OTP verification.
type RegisterResponse struct {
	User    UserDTO `json:"user"`
	Message string  `json:"message" example:"Akun berhasil dibuat. Silakan verifikasi email dengan kode OTP."`
}

// AuthResponse deliberately excludes the refresh token. Browsers receive it
// in an HttpOnly cookie; API clients receive a Set-Cookie header as well.
type AuthResponse struct {
	AccessToken string  `json:"access_token" example:"eyJhbGciOiJIUzI1NiIs..."` // JWT access token (Authorization: Bearer <token>)
	ExpiresIn   int64   `json:"expires_in" example:"900"`                       // Masa berlaku access token dalam detik
	User        UserDTO `json:"user"`
}

// VerifyOTPResponse is returned when a forgot-password OTP is successfully verified.
type VerifyOTPResponse struct {
	ResetToken string `json:"reset_token" example:"eyJhbGciOiJIUzI1NiIs..."` // Token sekali pakai untuk dikirim ke POST /api/v1/auth/reset-password
}

// LogoutResponse confirms refresh token revocation.
type LogoutResponse struct {
	LoggedOut bool `json:"logged_out" example:"true"`
}

type Session struct {
	AuthResponse
	RefreshToken  string
	RefreshExpiry time.Time
}

type MessageResponse struct {
	Message string `json:"message"`
	// DevResetLink is only populated outside production when SMTP is not
	// configured (legacy link-based flow).
	DevResetLink string `json:"dev_reset_link,omitempty"`
	// DevOTP is only populated outside production when SMTP is not configured,
	// so the OTP flow can be tested locally without a mail server.
	DevOTP string `json:"dev_otp,omitempty"`
	// CooldownSeconds indicates how many seconds the client must wait before requesting another OTP.
	CooldownSeconds int `json:"cooldown_seconds,omitempty"`
}

type ClientMeta struct {
	IP        string
	UserAgent string
}
