package auth

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/Geazyz/geazy-backend/internal/authutil"
	"github.com/Geazyz/geazy-backend/internal/clients/google"
	"github.com/Geazyz/geazy-backend/internal/db/sqlc"
	"github.com/Geazyz/geazy-backend/internal/middleware"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/redis/go-redis/v9"
)

// fakeQuerier implements queries touched by auth flows for unit testing.
type fakeQuerier struct {
	sqlc.Querier
	user          *sqlc.GetUserByEmailRow
	userByID      *sqlc.GetUserByIDRow
	passwordSet   *string
	revokedAll    bool
	oauthCreated  bool
	usersCreated  int
	markVerified  bool
	oauthEmailVer bool
	activeOTP     *sqlc.PasswordResetOtp
	otpCreated    *sqlc.CreatePasswordOTPParams
	otpUsed       bool
	otpAttempts   int
}

func (f *fakeQuerier) GetUserByEmail(context.Context, string) (sqlc.GetUserByEmailRow, error) {
	if f.user == nil {
		return sqlc.GetUserByEmailRow{}, pgx.ErrNoRows
	}
	return *f.user, nil
}

func (f *fakeQuerier) GetUserByID(_ context.Context, id uuid.UUID) (sqlc.GetUserByIDRow, error) {
	if f.userByID != nil && f.userByID.ID == id {
		return *f.userByID, nil
	}
	if f.user != nil && f.user.ID == id {
		return sqlc.GetUserByIDRow{
			ID:            f.user.ID,
			Email:         f.user.Email,
			PasswordHash:  f.user.PasswordHash,
			DisplayName:   f.user.DisplayName,
			Role:          f.user.Role,
			EmailVerified: f.user.EmailVerified,
		}, nil
	}
	return sqlc.GetUserByIDRow{}, pgx.ErrNoRows
}

func (f *fakeQuerier) CreateUser(_ context.Context, arg sqlc.CreateUserParams) (sqlc.CreateUserRow, error) {
	f.usersCreated++
	return sqlc.CreateUserRow{ID: uuid.New(), Email: arg.Email, DisplayName: arg.DisplayName, Role: arg.Role}, nil
}

func (f *fakeQuerier) CreateOAuthAccount(_ context.Context, arg sqlc.CreateOAuthAccountParams) (sqlc.OauthAccount, error) {
	f.oauthCreated = true
	f.oauthEmailVer = arg.EmailVerified
	return sqlc.OauthAccount{}, nil
}

func (f *fakeQuerier) UpdateUserPassword(_ context.Context, arg sqlc.UpdateUserPasswordParams) error {
	f.passwordSet = &arg.PasswordHash
	if f.user != nil {
		f.user.PasswordHash = arg.PasswordHash
	}
	if f.userByID != nil {
		f.userByID.PasswordHash = arg.PasswordHash
	}
	return nil
}

func (f *fakeQuerier) CreateRefreshToken(context.Context, sqlc.CreateRefreshTokenParams) (sqlc.RefreshToken, error) {
	return sqlc.RefreshToken{ID: uuid.New(), UserID: uuid.New(), FamilyID: uuid.New(), ExpiresAt: pgtype.Timestamptz{Time: time.Now().Add(24 * time.Hour), Valid: true}}, nil
}

func (f *fakeQuerier) UpdateUserLastLogin(context.Context, uuid.UUID) error {
	return nil
}

func (f *fakeQuerier) RevokeAllUserRefreshTokens(context.Context, uuid.UUID) error {
	f.revokedAll = true
	return nil
}

func (f *fakeQuerier) MarkUserEmailVerified(context.Context, uuid.UUID) error {
	f.markVerified = true
	return nil
}

func (f *fakeQuerier) UpdateUserOAuthProfile(context.Context, sqlc.UpdateUserOAuthProfileParams) error {
	return nil
}

func (f *fakeQuerier) InvalidateUserOTPs(context.Context, uuid.UUID) error {
	return nil
}

func (f *fakeQuerier) InvalidateUserPasswordResetTokens(context.Context, uuid.UUID) error {
	return nil
}

func (f *fakeQuerier) CreatePasswordOTP(_ context.Context, arg sqlc.CreatePasswordOTPParams) (sqlc.PasswordResetOtp, error) {
	f.otpCreated = &arg
	f.activeOTP = &sqlc.PasswordResetOtp{
		ID:        uuid.New(),
		UserID:    arg.UserID,
		OtpHash:   arg.OtpHash,
		ExpiresAt: arg.ExpiresAt,
		Attempts:  0,
	}
	return *f.activeOTP, nil
}

func (f *fakeQuerier) GetActiveOTPByUser(_ context.Context, userID uuid.UUID) (sqlc.PasswordResetOtp, error) {
	if f.activeOTP == nil || f.activeOTP.UserID != userID || f.otpUsed {
		return sqlc.PasswordResetOtp{}, pgx.ErrNoRows
	}
	return *f.activeOTP, nil
}

func (f *fakeQuerier) IncrementOTPAttempts(context.Context, uuid.UUID) (sqlc.IncrementOTPAttemptsRow, error) {
	if f.activeOTP != nil {
		f.activeOTP.Attempts++
		f.otpAttempts = int(f.activeOTP.Attempts)
		return sqlc.IncrementOTPAttemptsRow{ID: f.activeOTP.ID, Attempts: f.activeOTP.Attempts}, nil
	}
	return sqlc.IncrementOTPAttemptsRow{}, pgx.ErrNoRows
}

func (f *fakeQuerier) UseOTP(context.Context, uuid.UUID) error {
	f.otpUsed = true
	return nil
}

func googleInfo() google.UserInfo {
	return google.UserInfo{Sub: "sub-123", Email: "Ibu@Example.com", EmailVerified: true, Name: "Ibu Rina"}
}

func TestGoogleLinkClearsPasswordOfUnverifiedManualAccount(t *testing.T) {
	q := &fakeQuerier{user: &sqlc.GetUserByEmailRow{
		ID: uuid.New(), Email: "ibu@example.com", PasswordHash: "attacker-chosen-hash", EmailVerified: false, Role: "parent",
	}}
	svc := NewService(q, Options{})

	user, err := svc.findOrCreateGoogleUser(context.Background(), googleInfo(), "ibu@example.com")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !q.oauthCreated {
		t.Fatal("google identity was not linked")
	}
	if q.passwordSet == nil || *q.passwordSet != "" {
		t.Fatal("pre-registered unverified password must be cleared on link (pre-hijacking defence)")
	}
	if !q.revokedAll {
		t.Fatal("sessions created with the untrusted password must be revoked")
	}
	if user.PasswordHash != "" || !user.EmailVerified {
		t.Fatalf("returned user should be passwordless and verified, got %+v", user)
	}
	if q.usersCreated != 0 {
		t.Fatal("must link to the existing account, not create a duplicate")
	}
}

func TestGoogleLinkKeepsPasswordOfVerifiedAccount(t *testing.T) {
	q := &fakeQuerier{user: &sqlc.GetUserByEmailRow{
		ID: uuid.New(), Email: "ibu@example.com", PasswordHash: "real-hash", EmailVerified: true, Role: "parent",
	}}
	svc := NewService(q, Options{})

	user, err := svc.findOrCreateGoogleUser(context.Background(), googleInfo(), "ibu@example.com")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if q.passwordSet != nil || q.revokedAll {
		t.Fatal("a verified account keeps its password and sessions when Google is linked")
	}
	if user.PasswordHash != "real-hash" {
		t.Fatal("verified account lost its password hash")
	}
}

func TestGoogleCreatesNewVerifiedAccountWhenEmailUnknown(t *testing.T) {
	q := &fakeQuerier{}
	svc := NewService(q, Options{})

	user, err := svc.findOrCreateGoogleUser(context.Background(), googleInfo(), "ibu@example.com")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if q.usersCreated != 1 || !q.oauthCreated || !q.oauthEmailVer {
		t.Fatal("expected a new user plus a verified google identity")
	}
	if user.PasswordHash != "" || !user.EmailVerified || user.Role != "parent" {
		t.Fatalf("unexpected new user %+v", user)
	}
}

func TestGoogleRejectsUnverifiedEmail(t *testing.T) {
	q := &fakeQuerier{user: &sqlc.GetUserByEmailRow{ID: uuid.New(), Email: "ibu@example.com", PasswordHash: "h", EmailVerified: true}}
	svc := NewService(q, Options{})
	info := googleInfo()
	info.EmailVerified = false

	_, err := svc.findOrCreateGoogleUser(context.Background(), info, "ibu@example.com")
	if !errors.Is(err, ErrOAuthEmailUnverified) {
		t.Fatalf("want ErrOAuthEmailUnverified, got %v", err)
	}
	if q.oauthCreated {
		t.Fatal("must never link an unverified provider email")
	}
}

func TestRequestOTPAndVerify_Success(t *testing.T) {
	userID := uuid.New()
	q := &fakeQuerier{user: &sqlc.GetUserByEmailRow{
		ID:            userID,
		Email:         "ibu@example.com",
		DisplayName:   "Ibu Rina",
		EmailVerified: true,
	}}
	svc := NewService(q, Options{
		AppEnv:    "development",
		JWTSecret: "test-jwt-secret-very-long-and-secure-32bytes",
	})

	res, err := svc.RequestOTP(context.Background(), ForgotPasswordRequest{Email: "ibu@example.com"}, ClientMeta{IP: "127.0.0.1"})
	if err != nil {
		t.Fatalf("RequestOTP failed: %v", err)
	}
	if res.DevOTP == "" || len(res.DevOTP) != 5 {
		t.Fatalf("expected 5-digit dev OTP, got %q", res.DevOTP)
	}
	if q.activeOTP == nil || q.activeOTP.OtpHash == "" {
		t.Fatal("OTP was not saved in querier")
	}

	// Verify with correct OTP
	resetToken, err := svc.VerifyOTP(context.Background(), VerifyOTPRequest{
		Email: "ibu@example.com",
		OTP:   res.DevOTP,
	})
	if err != nil {
		t.Fatalf("VerifyOTP failed: %v", err)
	}
	if resetToken == "" {
		t.Fatal("expected non-empty reset token")
	}
	if !q.otpUsed {
		t.Fatal("OTP should be marked as used after successful verification")
	}

	// Verify using reset token to set new password
	newPass := "Kucing-Melompat-Tinggi-2026!#"
	err = svc.ResetPasswordWithOTP(context.Background(), ResetPasswordWithOTPRequest{
		ResetToken: resetToken,
		Password:   newPass,
	})
	if err != nil {
		t.Fatalf("ResetPasswordWithOTP failed: %v", err)
	}
	if q.passwordSet == nil || *q.passwordSet == "" {
		t.Fatal("password was not updated")
	}
}

func TestVerifyOTP_WrongCodeAndLockout(t *testing.T) {
	userID := uuid.New()
	q := &fakeQuerier{
		user: &sqlc.GetUserByEmailRow{ID: userID, Email: "ibu@example.com", DisplayName: "Ibu Rina"},
		activeOTP: &sqlc.PasswordResetOtp{
			ID:        uuid.New(),
			UserID:    userID,
			OtpHash:   hashOTP("12345"),
			ExpiresAt: pgtype.Timestamptz{Time: time.Now().Add(10 * time.Minute), Valid: true},
			Attempts:  0,
		},
	}
	svc := NewService(q, Options{JWTSecret: "test-secret-long-enough-32bytes-min"})

	// Attempt 1: wrong OTP
	_, err := svc.VerifyOTP(context.Background(), VerifyOTPRequest{Email: "ibu@example.com", OTP: "00000"})
	if !errors.Is(err, ErrInvalidOTP) {
		t.Fatalf("expected ErrInvalidOTP, got %v", err)
	}
	if q.otpAttempts != 1 {
		t.Fatalf("expected attempts = 1, got %d", q.otpAttempts)
	}

	// Attempt 2: wrong OTP
	_, err = svc.VerifyOTP(context.Background(), VerifyOTPRequest{Email: "ibu@example.com", OTP: "00000"})
	if !errors.Is(err, ErrInvalidOTP) {
		t.Fatalf("expected ErrInvalidOTP, got %v", err)
	}
	if q.otpAttempts != 2 {
		t.Fatalf("expected attempts = 2, got %d", q.otpAttempts)
	}

	// Attempt 3: wrong OTP
	_, err = svc.VerifyOTP(context.Background(), VerifyOTPRequest{Email: "ibu@example.com", OTP: "00000"})
	if !errors.Is(err, ErrInvalidOTP) {
		t.Fatalf("expected ErrInvalidOTP, got %v", err)
	}
	if q.otpAttempts != 3 {
		t.Fatalf("expected attempts = 3, got %d", q.otpAttempts)
	}

	// Attempt 4: lockout reached
	_, err = svc.VerifyOTP(context.Background(), VerifyOTPRequest{Email: "ibu@example.com", OTP: "12345"})
	if !errors.Is(err, ErrOTPLocked) {
		t.Fatalf("expected ErrOTPLocked, got %v", err)
	}
}

func TestChangePassword(t *testing.T) {
	userID := uuid.New()
	oldPass := "PasswordLama2026!#"
	oldHash, _ := authutil.HashPassword(oldPass)

	q := &fakeQuerier{
		user: &sqlc.GetUserByEmailRow{
			ID:           userID,
			Email:        "ibu@example.com",
			DisplayName:  "Ibu Rina",
			PasswordHash: oldHash,
		},
	}
	svc := NewService(q, Options{})

	// 1. Wrong old password
	err := svc.ChangePassword(context.Background(), userID, ChangePasswordRequest{
		OldPassword: "SalahPassword123!",
		NewPassword: "PasswordBaru2026!#",
	})
	if !errors.Is(err, ErrWrongPassword) {
		t.Fatalf("expected ErrWrongPassword, got %v", err)
	}

	// 2. Same new password
	err = svc.ChangePassword(context.Background(), userID, ChangePasswordRequest{
		OldPassword: oldPass,
		NewPassword: oldPass,
	})
	if !errors.Is(err, ErrPasswordUnchanged) {
		t.Fatalf("expected ErrPasswordUnchanged, got %v", err)
	}

	// 3. Weak new password (< 10 chars)
	err = svc.ChangePassword(context.Background(), userID, ChangePasswordRequest{
		OldPassword: oldPass,
		NewPassword: "short",
	})
	if !errors.Is(err, ErrWeakPassword) {
		t.Fatalf("expected ErrWeakPassword, got %v", err)
	}

	// 4. Valid change password
	newPass := "PasswordBaruKuat2026!#"
	err = svc.ChangePassword(context.Background(), userID, ChangePasswordRequest{
		OldPassword: oldPass,
		NewPassword: newPass,
	})
	if err != nil {
		t.Fatalf("ChangePassword failed: %v", err)
	}
	if q.passwordSet == nil || *q.passwordSet == oldHash {
		t.Fatal("password hash was not updated to new password")
	}
	if !q.revokedAll {
		t.Fatal("refresh tokens should be revoked on password change")
	}
}

func TestLogin_EmailNotVerified(t *testing.T) {
	pass := "PasswordKuat2026!#"
	hash, _ := authutil.HashPassword(pass)
	userID := uuid.New()
	q := &fakeQuerier{
		user: &sqlc.GetUserByEmailRow{
			ID:            userID,
			Email:         "unverified@example.com",
			PasswordHash:  hash,
			EmailVerified: false,
			Role:          "parent",
		},
	}
	svc := NewService(q, Options{})

	// Should reject login and return ErrEmailNotVerified
	_, err := svc.Login(context.Background(), LoginRequest{
		Email:    "unverified@example.com",
		Password: pass,
	}, ClientMeta{IP: "127.0.0.1"})

	if !errors.Is(err, ErrEmailNotVerified) {
		t.Fatalf("expected ErrEmailNotVerified, got %v", err)
	}
}

func TestVerifyEmail_Flow(t *testing.T) {
	pass := "PasswordKuat2026!#"
	hash, _ := authutil.HashPassword(pass)
	userID := uuid.New()
	q := &fakeQuerier{
		user: &sqlc.GetUserByEmailRow{
			ID:            userID,
			Email:         "verify@example.com",
			PasswordHash:  hash,
			EmailVerified: false,
			Role:          "parent",
		},
	}
	svc := NewService(q, Options{})

	// 1. Generate verification OTP
	otp, err := svc.sendVerificationEmailOTP(context.Background(), userID, "verify@example.com", "Ibu Budi", ClientMeta{IP: "127.0.0.1"})
	if err != nil {
		t.Fatalf("sendVerificationEmailOTP failed: %v", err)
	}
	if len(otp) != 5 {
		t.Fatalf("expected 5-digit OTP, got %s", otp)
	}

	// 2. Wrong OTP -> ErrInvalidOTP
	_, err = svc.VerifyEmail(context.Background(), VerifyEmailRequest{
		Email: "verify@example.com",
		OTP:   "00000",
	}, ClientMeta{IP: "127.0.0.1"})
	if !errors.Is(err, ErrInvalidOTP) {
		t.Fatalf("expected ErrInvalidOTP on wrong code, got %v", err)
	}

	// 3. Valid OTP -> Success
	session, err := svc.VerifyEmail(context.Background(), VerifyEmailRequest{
		Email: "verify@example.com",
		OTP:   otp,
	}, ClientMeta{IP: "127.0.0.1"})
	if err != nil {
		t.Fatalf("VerifyEmail failed: %v", err)
	}
	if session == nil || session.AccessToken == "" {
		t.Fatal("expected active session with access token")
	}
	if !q.markVerified {
		t.Fatal("user should be marked verified in db")
	}

	// 4. OTP should be single-use (cannot verify twice with same code)
	_, err = svc.VerifyEmail(context.Background(), VerifyEmailRequest{
		Email: "verify@example.com",
		OTP:   otp,
	}, ClientMeta{IP: "127.0.0.1"})
	if !errors.Is(err, ErrInvalidOTP) {
		t.Fatalf("expected ErrInvalidOTP on replay, got %v", err)
	}
}

func TestResendVerification(t *testing.T) {
	userID := uuid.New()
	q := &fakeQuerier{
		user: &sqlc.GetUserByEmailRow{
			ID:            userID,
			Email:         "resend@example.com",
			EmailVerified: false,
			Role:          "parent",
		},
	}
	svc := NewService(q, Options{AppEnv: "development"})

	res, err := svc.ResendVerification(context.Background(), ResendVerificationRequest{
		Email: "resend@example.com",
	}, ClientMeta{IP: "127.0.0.1"})
	if err != nil {
		t.Fatalf("ResendVerification failed: %v", err)
	}
	if res.DevOTP == "" || len(res.DevOTP) != 5 {
		t.Fatalf("expected 5-digit DevOTP in development mode, got %s", res.DevOTP)
	}
}

func TestRedisTokenBlacklistAndSessions(t *testing.T) {
	rdb := redis.NewClient(&redis.Options{Addr: "localhost:6379"})
	ctx := context.Background()
	if err := rdb.Ping(ctx).Err(); err != nil {
		t.Skip("local redis not reachable, skipping redis test")
	}
	defer rdb.Close()

	userID := uuid.New()
	q := &fakeQuerier{
		user: &sqlc.GetUserByEmailRow{
			ID:            userID,
			Email:         "redis@example.com",
			EmailVerified: true,
			Role:          "parent",
		},
	}
	jwtSecret := "test-secret-long-enough-32bytes-min"
	svc := NewService(q, Options{
		JWTSecret: jwtSecret,
		Redis:     rdb,
	})

	session, err := svc.issueSession(ctx, sessionUser{
		ID:          userID,
		Email:       "redis@example.com",
		Role:        "parent",
		DisplayName: "Redis User",
	}, ClientMeta{IP: "127.0.0.1", UserAgent: "TestAgent"}, uuid.Nil, uuid.Nil)
	if err != nil {
		t.Fatalf("issueSession failed: %v", err)
	}

	tokenStr := session.AccessToken
	tokenHash := authutil.HashToken(tokenStr)
	blacklistKey := "blacklist:token:" + tokenHash

	defer func() {
		_ = rdb.Del(ctx, blacklistKey).Err()
		_ = rdb.Del(ctx, "user:sessions:"+userID.String()).Err()
	}()

	// 1. Token should not be blacklisted initially
	val, err := rdb.Exists(ctx, blacklistKey).Result()
	if err != nil || val != 0 {
		t.Fatalf("expected token not blacklisted initially, got val=%d, err=%v", val, err)
	}

	// 2. Set up Gin router with AuthRequired middleware
	gin.SetMode(gin.TestMode)
	router := gin.New()
	router.Use(middleware.AuthRequired(jwtSecret, "", "", rdb))
	router.GET("/protected", func(c *gin.Context) {
		c.String(http.StatusOK, "ok")
	})

	// 3. Request with valid token -> 200 OK
	w := httptest.NewRecorder()
	req, _ := http.NewRequest(http.MethodGet, "/protected", nil)
	req.Header.Set("Authorization", "Bearer "+tokenStr)
	router.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("expected 200 OK with valid token, got %d: %s", w.Code, w.Body.String())
	}

	// 4. Logout (blacklists the token in Redis)
	svc.Logout(ctx, "", tokenStr)

	// 5. Verify token is now in Redis blacklist
	val, err = rdb.Exists(ctx, blacklistKey).Result()
	if err != nil || val != 1 {
		t.Fatalf("expected token blacklisted in redis, got val=%d, err=%v", val, err)
	}

	// 6. Request with revoked token -> 401 Unauthorized
	w2 := httptest.NewRecorder()
	req2, _ := http.NewRequest(http.MethodGet, "/protected", nil)
	req2.Header.Set("Authorization", "Bearer "+tokenStr)
	router.ServeHTTP(w2, req2)
	if w2.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 Unauthorized for revoked token, got %d: %s", w2.Code, w2.Body.String())
	}
}

func TestRequestOTP_Cooldown(t *testing.T) {
	userID := uuid.New()
	q := &fakeQuerier{
		user: &sqlc.GetUserByEmailRow{
			ID:          userID,
			Email:       "cooldown@example.com",
			DisplayName: "Ibu Siti",
		},
	}
	svc := NewService(q, Options{AppEnv: "development"})

	// 1. First request should succeed and return CooldownSeconds = 60
	res1, err := svc.RequestOTP(context.Background(), ForgotPasswordRequest{Email: "cooldown@example.com"}, ClientMeta{IP: "127.0.0.1"})
	if err != nil {
		t.Fatalf("first RequestOTP failed: %v", err)
	}
	if res1.CooldownSeconds != 60 {
		t.Fatalf("expected CooldownSeconds = 60, got %d", res1.CooldownSeconds)
	}

	// 2. Immediate second request should return ErrCooldownActive
	_, err = svc.RequestOTP(context.Background(), ForgotPasswordRequest{Email: "cooldown@example.com"}, ClientMeta{IP: "127.0.0.1"})
	if err == nil {
		t.Fatal("expected error on immediate second RequestOTP, got nil")
	}
	var cooldownErr *ErrCooldownActive
	if !errors.As(err, &cooldownErr) {
		t.Fatalf("expected ErrCooldownActive, got %T: %v", err, err)
	}
	if cooldownErr.RemainingSeconds <= 0 || cooldownErr.RemainingSeconds > 60 {
		t.Fatalf("unexpected remaining seconds: %d", cooldownErr.RemainingSeconds)
	}
}

func TestResendVerification_Cooldown(t *testing.T) {
	userID := uuid.New()
	q := &fakeQuerier{
		user: &sqlc.GetUserByEmailRow{
			ID:            userID,
			Email:         "cooldown-verif@example.com",
			EmailVerified: false,
			DisplayName:   "Ibu Siti",
			Role:          "parent",
		},
	}
	svc := NewService(q, Options{AppEnv: "development"})

	// 1. First resend should succeed
	res1, err := svc.ResendVerification(context.Background(), ResendVerificationRequest{Email: "cooldown-verif@example.com"}, ClientMeta{IP: "127.0.0.1"})
	if err != nil {
		t.Fatalf("first ResendVerification failed: %v", err)
	}
	if res1.CooldownSeconds != 60 {
		t.Fatalf("expected CooldownSeconds = 60, got %d", res1.CooldownSeconds)
	}

	// 2. Immediate second resend should return ErrCooldownActive
	_, err = svc.ResendVerification(context.Background(), ResendVerificationRequest{Email: "cooldown-verif@example.com"}, ClientMeta{IP: "127.0.0.1"})
	if err == nil {
		t.Fatal("expected error on immediate second ResendVerification, got nil")
	}
	var cooldownErr *ErrCooldownActive
	if !errors.As(err, &cooldownErr) {
		t.Fatalf("expected ErrCooldownActive, got %T: %v", err, err)
	}
}

func TestResendOTP_HandlerFlow(t *testing.T) {
	gin.SetMode(gin.TestMode)
	userID := uuid.New()
	q := &fakeQuerier{
		user: &sqlc.GetUserByEmailRow{
			ID:          userID,
			Email:       "handler-cooldown@example.com",
			DisplayName: "Ibu Rina",
		},
	}
	svc := NewService(q, Options{AppEnv: "development"})
	h := NewHandler(svc, HandlerOptions{})

	router := gin.New()
	router.POST("/api/v1/auth/forgot-password", h.ForgotPassword)
	router.POST("/api/v1/auth/resend-otp", h.ResendOTP)

	// 1. First forgot-password request -> 200 OK
	w1 := httptest.NewRecorder()
	req1, _ := http.NewRequest(http.MethodPost, "/api/v1/auth/forgot-password", strings.NewReader(`{"email":"handler-cooldown@example.com"}`))
	req1.Header.Set("Content-Type", "application/json")
	router.ServeHTTP(w1, req1)
	if w1.Code != http.StatusOK {
		t.Fatalf("expected 200 OK, got %d: %s", w1.Code, w1.Body.String())
	}

	// 2. Immediate resend-otp request -> 429 Too Many Requests with COOLDOWN_ACTIVE and Retry-After
	w2 := httptest.NewRecorder()
	req2, _ := http.NewRequest(http.MethodPost, "/api/v1/auth/resend-otp", strings.NewReader(`{"email":"handler-cooldown@example.com"}`))
	req2.Header.Set("Content-Type", "application/json")
	router.ServeHTTP(w2, req2)
	if w2.Code != http.StatusTooManyRequests {
		t.Fatalf("expected 429 Too Many Requests, got %d: %s", w2.Code, w2.Body.String())
	}
	if !strings.Contains(w2.Body.String(), "COOLDOWN_ACTIVE") {
		t.Fatalf("expected COOLDOWN_ACTIVE code in body, got: %s", w2.Body.String())
	}
	retryAfter := w2.Header().Get("Retry-After")
	if retryAfter == "" {
		t.Fatal("expected Retry-After header on 429 response")
	}
}

func TestStagingDoesNotExposeDevOTP(t *testing.T) {
	userID := uuid.New()
	q := &fakeQuerier{
		user: &sqlc.GetUserByEmailRow{
			ID:            userID,
			Email:         "staging-check@example.com",
			DisplayName:   "Ibu Siti",
			EmailVerified: false,
		},
	}
	svc := NewService(q, Options{AppEnv: "staging"})

	resVerif, err := svc.ResendVerification(context.Background(), ResendVerificationRequest{
		Email: "staging-check@example.com",
	}, ClientMeta{IP: "127.0.0.1"})
	if err != nil {
		t.Fatalf("ResendVerification failed: %v", err)
	}
	if resVerif.DevOTP != "" {
		t.Fatalf("expected DevOTP to be empty in staging mode, got %q", resVerif.DevOTP)
	}

	resOTP, err := svc.RequestOTP(context.Background(), ForgotPasswordRequest{
		Email: "staging-check@example.com",
	}, ClientMeta{IP: "127.0.0.1"})
	if err != nil {
		t.Fatalf("RequestOTP failed: %v", err)
	}
	if resOTP.DevOTP != "" {
		t.Fatalf("expected DevOTP to be empty in staging mode, got %q", resOTP.DevOTP)
	}
}

func TestRegister_HandlerDoesNotIssueSession(t *testing.T) {
	gin.SetMode(gin.TestMode)
	q := &fakeQuerier{}
	svc := NewService(q, Options{AppEnv: "staging"})
	h := NewHandler(svc, HandlerOptions{})

	router := gin.New()
	router.POST("/api/v1/auth/register", h.Register)

	w := httptest.NewRecorder()
	body := `{"email":"newparent@example.com","password":"PasswordKuat2026!#","display_name":"Ibu Baru"}`
	req, _ := http.NewRequest(http.MethodPost, "/api/v1/auth/register", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	router.ServeHTTP(w, req)

	if w.Code != http.StatusCreated {
		t.Fatalf("expected 201 Created, got %d: %s", w.Code, w.Body.String())
	}
	if strings.Contains(w.Body.String(), "access_token") {
		t.Fatalf("register must not issue access_token before email verification: %s", w.Body.String())
	}
	if cookies := w.Result().Cookies(); len(cookies) > 0 {
		t.Fatalf("register must not set refresh cookie before email verification, got %v", cookies)
	}
}

func TestVerifyEmail_InMemoryLockout(t *testing.T) {
	userID := uuid.New()
	q := &fakeQuerier{
		user: &sqlc.GetUserByEmailRow{
			ID:            userID,
			Email:         "memlock@example.com",
			EmailVerified: false,
			Role:          "parent",
		},
	}
	svc := NewService(q, Options{})
	otp, err := svc.sendVerificationEmailOTP(context.Background(), userID, "memlock@example.com", "Ibu Lock", ClientMeta{IP: "127.0.0.1"})
	if err != nil {
		t.Fatalf("sendVerificationEmailOTP failed: %v", err)
	}

	for i := 0; i < otpMaxAttempts; i++ {
		_, err = svc.VerifyEmail(context.Background(), VerifyEmailRequest{
			Email: "memlock@example.com",
			OTP:   "00000",
		}, ClientMeta{IP: "127.0.0.1"})
		if !errors.Is(err, ErrInvalidOTP) {
			t.Fatalf("attempt %d: expected ErrInvalidOTP, got %v", i+1, err)
		}
	}

	_, err = svc.VerifyEmail(context.Background(), VerifyEmailRequest{
		Email: "memlock@example.com",
		OTP:   otp,
	}, ClientMeta{IP: "127.0.0.1"})
	if !errors.Is(err, ErrOTPLocked) {
		t.Fatalf("expected ErrOTPLocked after max attempts, got %v", err)
	}
}
