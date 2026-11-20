package auth

import (
	"time"

	"github.com/google/uuid"
)

type RegisterRequest struct {
	Email       string `json:"email" binding:"required,email,max=254"`
	Password    string `json:"password" binding:"required,min=10,max=128"`
	DisplayName string `json:"display_name" binding:"required,min=2,max=80"`
}

// VerifyEmailRequest is used to verify an account email using a 5-digit OTP.
type VerifyEmailRequest struct {
	Email string `json:"email" binding:"required,email,max=254"`
	OTP   string `json:"otp" binding:"required,len=5"`
}

// ResendVerificationRequest requests a new email verification OTP.
type ResendVerificationRequest struct {
	Email string `json:"email" binding:"required,email,max=254"`
}

type LoginRequest struct {
	Email    string `json:"email" binding:"required,email,max=254"`
	Password string `json:"password" binding:"required,max=128"`
}

type RefreshRequest struct {
	// RefreshToken is optional for browser clients (the HttpOnly cookie is
	// preferred) and supported for API clients that cannot use cookies.
	RefreshToken string `json:"refresh_token" binding:"omitempty,max=512"`
}

type ForgotPasswordRequest struct {
	Email string `json:"email" binding:"required,email,max=254"`
}

// ResendOTPRequest is used to resend a forgot-password OTP with cooldown enforcement.
type ResendOTPRequest struct {
	Email string `json:"email" binding:"required,email,max=254"`
}

// ResetPasswordRequest supports both the legacy link token and the OTP reset token.
type ResetPasswordRequest struct {
	Token      string `json:"token" binding:"omitempty,min=20,max=1024"`
	ResetToken string `json:"reset_token" binding:"omitempty,min=20,max=1024"`
	Password   string `json:"password" binding:"required,min=10,max=128"`
}

// VerifyOTPRequest is used for the OTP-based forgot-password flow (step 2).
type VerifyOTPRequest struct {
	Email string `json:"email" binding:"required,email,max=254"`
	OTP   string `json:"otp" binding:"required,len=5"`
}

// ResetPasswordWithOTPRequest is step 3 of the OTP flow: set new password
// using the short-lived reset JWT returned by VerifyOTP.
type ResetPasswordWithOTPRequest struct {
	ResetToken string `json:"reset_token" binding:"required,min=20,max=1024"`
	Password   string `json:"password" binding:"required,min=10,max=128"`
}

// ChangePasswordRequest is used by authenticated users to change their password.
type ChangePasswordRequest struct {
	OldPassword string `json:"old_password" binding:"required,max=128"`
	NewPassword string `json:"new_password" binding:"required,min=10,max=128"`
}

type UserDTO struct {
	ID            uuid.UUID `json:"id"`
	Email         string    `json:"email"`
	DisplayName   string    `json:"display_name"`
	Role          string    `json:"role"`
	EmailVerified bool      `json:"email_verified"`
	AvatarURL     string    `json:"avatar_url,omitempty"`
	CreatedAt     time.Time `json:"created_at"`
}

// AuthResponse deliberately excludes the refresh token. Browsers receive it
// in an HttpOnly cookie; API clients receive a Set-Cookie header as well.
type AuthResponse struct {
	AccessToken string  `json:"access_token"`
	ExpiresIn   int64   `json:"expires_in"`
	User        UserDTO `json:"user"`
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
