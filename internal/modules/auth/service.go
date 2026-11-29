package auth

import (
	"context"
	crand "crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/Geazyz/geazy-backend/internal/authutil"
	"github.com/Geazyz/geazy-backend/internal/clients/google"
	"github.com/Geazyz/geazy-backend/internal/database"
	"github.com/Geazyz/geazy-backend/internal/db/sqlc"
	"github.com/Geazyz/geazy-backend/internal/mailer"
	"github.com/Geazyz/geazy-backend/internal/middleware"
	"github.com/Geazyz/geazy-backend/internal/ratelimit"
	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"
)

var (
	ErrEmailExists          = errors.New("email already registered")
	ErrInvalidCredentials   = errors.New("invalid email or password")
	ErrInvalidRefresh       = errors.New("invalid or expired refresh token")
	ErrWeakPassword         = authutil.ErrWeakPassword
	ErrInvalidResetToken    = errors.New("invalid or expired password reset token")
	ErrTooManyRequests      = errors.New("too many requests")
	ErrOAuthUnavailable     = errors.New("google sign-in is not configured")
	ErrOAuthEmailUnverified = errors.New("google account email is not verified")
	ErrOAuthAccountConflict = errors.New("this email is already linked to another sign-in method")
	ErrEmailNotVerified     = errors.New("email belum diverifikasi, silakan verifikasi dengan kode OTP yang dikirim ke email Anda")
)

type Options struct {
	AppEnv             string
	FrontendURL        string
	JWTSecret          string
	JWTExpiry          time.Duration
	RefreshTokenExpiry time.Duration
	ResetTokenExpiry   time.Duration
	JWTIssuer          string
	JWTAudience        string
	Mailer             mailer.Sender
	Limiter            *ratelimit.Limiter
	Logger             *slog.Logger
	Google             *google.Client
	Pool               *pgxpool.Pool
	Redis              *redis.Client
}

type Service struct {
	q             sqlc.Querier
	pool          *pgxpool.Pool
	jwtSecret     string
	jwtExpiry     time.Duration
	refreshExpiry time.Duration
	resetExpiry   time.Duration
	issuer        string
	audience      string
	appEnv        string
	frontendURL   string
	mailer        mailer.Sender
	limiter       *ratelimit.Limiter
	logger        *slog.Logger
	google        *google.Client
	dummyHash     string
	redis         *redis.Client
	memVerifyOTP      sync.Map
	memVerifyAttempts sync.Map
	memCooldown       sync.Map
}

func NewService(q sqlc.Querier, opts Options) *Service {
	if opts.Limiter == nil {
		opts.Limiter = ratelimit.New(nil)
	}
	if opts.Logger == nil {
		opts.Logger = slog.Default()
	}
	if opts.JWTExpiry <= 0 {
		opts.JWTExpiry = 15 * time.Minute
	}
	if opts.RefreshTokenExpiry <= 0 {
		opts.RefreshTokenExpiry = 30 * 24 * time.Hour
	}
	if opts.ResetTokenExpiry <= 0 {
		opts.ResetTokenExpiry = 10 * time.Minute
	}
	dummyHash, _ := authutil.HashPassword("geazy-dummy-password-for-timing-equalisation")
	return &Service{
		q:             q,
		pool:          opts.Pool,
		jwtSecret:     opts.JWTSecret,
		jwtExpiry:     opts.JWTExpiry,
		refreshExpiry: opts.RefreshTokenExpiry,
		resetExpiry:   opts.ResetTokenExpiry,
		issuer:        opts.JWTIssuer,
		audience:      opts.JWTAudience,
		appEnv:        opts.AppEnv,
		frontendURL:   strings.TrimRight(opts.FrontendURL, "/"),
		mailer:        opts.Mailer,
		limiter:       opts.Limiter,
		logger:        opts.Logger,
		google:        opts.Google,
		dummyHash:     dummyHash,
		redis:         opts.Redis,
	}
}

func (s *Service) Register(ctx context.Context, req RegisterRequest, meta ClientMeta) (*UserDTO, error) {
	email := normalizeEmail(req.Email)
	displayName := strings.TrimSpace(req.DisplayName)
	if displayName == "" || utf8.RuneCountInString(displayName) > 80 {
		return nil, ErrInvalidRequest
	}
	if err := authutil.ValidatePassword(req.Password, email, displayName); err != nil {
		return nil, ErrWeakPassword
	}

	allowed, _ := s.limiter.Allow(ctx, "register:"+clientKey(meta.IP), 10, time.Hour)
	if !allowed {
		return nil, ErrTooManyRequests
	}

	hash, err := authutil.HashPassword(req.Password)
	if err != nil {
		return nil, fmt.Errorf("hash password: %w", err)
	}

	// Role is never accepted from the client: everyone starts as a parent.
	user, err := s.q.CreateUser(ctx, sqlc.CreateUserParams{
		Email:        email,
		PasswordHash: hash,
		DisplayName:  displayName,
		Role:         "parent",
	})
	if err != nil {
		if isUniqueViolation(err) {
			return nil, ErrEmailExists
		}
		return nil, fmt.Errorf("create user: %w", err)
	}

	// Dispatch email verification OTP and initiate cooldown without issuing a session
	// until the user proves ownership of the email address.
	_, _ = s.sendVerificationEmailOTP(ctx, user.ID, user.Email, user.DisplayName, meta)
	_ = s.checkAndSetCooldown(ctx, "verify_email", authutil.HashToken(email), 60*time.Second)

	dto := snapshotFromCreateUser(user).dto()
	return &dto, nil
}

func (s *Service) Login(ctx context.Context, req LoginRequest, meta ClientMeta) (*Session, error) {
	email := normalizeEmail(req.Email)
	limitKey := "login:" + clientKey(meta.IP) + ":" + authutil.HashToken(email)
	allowed, _ := s.limiter.Allow(ctx, limitKey, 10, 15*time.Minute)
	if !allowed {
		return nil, ErrTooManyRequests
	}

	user, err := s.q.GetUserByEmail(ctx, email)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			// Perform a real hash verification so missing and existing accounts
			// take comparable time (limits user enumeration).
			_, _, _ = authutil.VerifyPassword(req.Password, s.dummyHash)
			return nil, ErrInvalidCredentials
		}
		return nil, fmt.Errorf("get user: %w", err)
	}
	if user.PasswordHash == "" {
		_, _, _ = authutil.VerifyPassword(req.Password, s.dummyHash)
		return nil, ErrInvalidCredentials
	}

	ok, needsRehash, err := authutil.VerifyPassword(req.Password, user.PasswordHash)
	if err != nil || !ok {
		return nil, ErrInvalidCredentials
	}
	if needsRehash {
		newHash, hashErr := authutil.HashPassword(req.Password)
		if hashErr == nil {
			_ = s.q.UpdateUserPassword(ctx, sqlc.UpdateUserPasswordParams{ID: user.ID, PasswordHash: newHash})
		}
	}

	if !user.EmailVerified {
		emailHash := authutil.HashToken(user.Email)
		if err := s.checkAndSetCooldown(ctx, "verify_email", emailHash, 60*time.Second); err == nil {
			_, _ = s.sendVerificationEmailOTP(ctx, user.ID, user.Email, user.DisplayName, meta)
		}
		return nil, ErrEmailNotVerified
	}

	s.limiter.Reset(ctx, limitKey)
	_ = s.q.UpdateUserLastLogin(ctx, user.ID)
	return s.issueSession(ctx, snapshotFromGetUserByEmail(user), meta, uuid.Nil, uuid.Nil)
}

func (s *Service) Refresh(ctx context.Context, rawToken string, meta ClientMeta) (*Session, error) {
	if strings.TrimSpace(rawToken) == "" {
		return nil, ErrInvalidRefresh
	}
	hash := authutil.HashToken(rawToken)
	row, err := s.q.GetRefreshTokenByHash(ctx, hash)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrInvalidRefresh
		}
		return nil, fmt.Errorf("get refresh token: %w", err)
	}

	if row.ExpiresAt.Time.Before(time.Now()) {
		_ = s.q.RevokeRefreshTokenFamily(ctx, row.FamilyID)
		return nil, ErrInvalidRefresh
	}

	// A revoked token being presented again is a replay. Revoke every token in
	// the family so a stolen token cannot outlive detection.
	if row.RevokedAt.Valid {
		_ = s.q.RevokeRefreshTokenFamily(ctx, row.FamilyID)
		s.logger.Warn("refresh_token_reuse_detected", "user_id", row.UserID, "family_id", row.FamilyID)
		return nil, ErrInvalidRefresh
	}

	revoked, err := s.q.RevokeRefreshTokenIfActive(ctx, row.ID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			_ = s.q.RevokeRefreshTokenFamily(ctx, row.FamilyID)
			return nil, ErrInvalidRefresh
		}
		return nil, fmt.Errorf("revoke refresh token: %w", err)
	}

	user, err := s.q.GetUserByID(ctx, revoked.UserID)
	if err != nil {
		return nil, fmt.Errorf("get refresh token user: %w", err)
	}
	if !user.EmailVerified {
		_ = s.q.RevokeRefreshTokenFamily(ctx, row.FamilyID)
		return nil, ErrInvalidRefresh
	}

	return s.issueSession(ctx, snapshotFromGetUserByID(user), meta, row.FamilyID, row.ID)
}

func (s *Service) Logout(ctx context.Context, rawRefreshToken, rawAccessToken string) {
	if strings.TrimSpace(rawRefreshToken) != "" {
		row, err := s.q.GetRefreshTokenByHash(ctx, authutil.HashToken(rawRefreshToken))
		if err == nil {
			_, _ = s.q.RevokeRefreshTokenIfActive(ctx, row.ID)
			if s.redis != nil {
				sessionKey := fmt.Sprintf("session:user:%s:%s", row.UserID, row.FamilyID)
				_ = s.redis.Del(ctx, sessionKey).Err()
				userSessionsKey := fmt.Sprintf("user:sessions:%s", row.UserID)
				_ = s.redis.SRem(ctx, userSessionsKey, row.FamilyID.String()).Err()
			}
		}
	}
	if strings.TrimSpace(rawAccessToken) != "" && s.redis != nil {
		s.BlacklistAccessToken(ctx, rawAccessToken)
	}
}

func (s *Service) revokeAllUserSessionsRedis(ctx context.Context, userID uuid.UUID) {
	if s.redis == nil {
		return
	}
	userSessionsKey := fmt.Sprintf("user:sessions:%s", userID)
	familyIDs, err := s.redis.SMembers(ctx, userSessionsKey).Result()
	if err == nil {
		for _, fid := range familyIDs {
			sessionKey := fmt.Sprintf("session:user:%s:%s", userID, fid)
			_ = s.redis.Del(ctx, sessionKey).Err()
		}
	}
	_ = s.redis.Del(ctx, userSessionsKey).Err()
}

func (s *Service) BlacklistAccessToken(ctx context.Context, tokenStr string) {
	if s.redis == nil || strings.TrimSpace(tokenStr) == "" {
		return
	}
	tokenHash := authutil.HashToken(tokenStr)

	claims := &middleware.AuthClaims{}
	parser := jwt.NewParser()
	token, _, err := parser.ParseUnverified(tokenStr, claims)
	if err != nil || token == nil || claims.ExpiresAt == nil {
		_ = s.redis.Set(ctx, "blacklist:token:"+tokenHash, "revoked", 15*time.Minute).Err()
		return
	}

	remaining := time.Until(claims.ExpiresAt.Time)
	if remaining > 0 {
		_ = s.redis.Set(ctx, "blacklist:token:"+tokenHash, "revoked", remaining).Err()
	}
}

func (s *Service) Me(ctx context.Context, userID uuid.UUID) (*UserDTO, error) {
	u, err := s.q.GetUserByID(ctx, userID)
	if err != nil {
		return nil, err
	}
	dto := snapshotFromGetUserByID(u).dto()
	return &dto, nil
}

func (s *Service) ForgotPassword(ctx context.Context, req ForgotPasswordRequest, meta ClientMeta) (*MessageResponse, error) {
	return s.RequestOTP(ctx, req, meta)
}

func (s *Service) ResetPassword(ctx context.Context, req ResetPasswordRequest) error {
	token := strings.TrimSpace(req.Token)
	if token == "" {
		token = strings.TrimSpace(req.ResetToken)
	}
	if token == "" {
		return ErrInvalidResetToken
	}

	// If token is a JWT issued by VerifyOTP, process via OTP reset flow.
	if strings.HasPrefix(token, "eyJ") || strings.Count(token, ".") == 2 {
		return s.ResetPasswordWithOTP(ctx, ResetPasswordWithOTPRequest{
			ResetToken: token,
			Password:   req.Password,
		})
	}

	row, err := s.q.GetPasswordResetTokenByHash(ctx, authutil.HashToken(token))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrInvalidResetToken
		}
		return fmt.Errorf("get reset token: %w", err)
	}
	if row.UsedAt.Valid || !row.ExpiresAt.Valid || row.ExpiresAt.Time.Before(time.Now()) {
		return ErrInvalidResetToken
	}
	if err := authutil.ValidatePassword(req.Password, row.Email, row.DisplayName); err != nil {
		return ErrWeakPassword
	}

	// Consume the token atomically before changing the password. Only one
	// concurrent request can succeed.
	if _, err := s.q.UsePasswordResetToken(ctx, row.ID); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrInvalidResetToken
		}
		return fmt.Errorf("consume reset token: %w", err)
	}

	hash, err := authutil.HashPassword(req.Password)
	if err != nil {
		return fmt.Errorf("hash password: %w", err)
	}
	if err := s.q.UpdateUserPassword(ctx, sqlc.UpdateUserPasswordParams{ID: row.UserID, PasswordHash: hash}); err != nil {
		return fmt.Errorf("update password: %w", err)
	}
	_ = s.q.MarkUserEmailVerified(ctx, row.UserID)
	_ = s.q.RevokeAllUserRefreshTokens(ctx, row.UserID)
	_ = s.q.InvalidateUserPasswordResetTokens(ctx, row.UserID)
	_ = s.q.InvalidateUserOTPs(ctx, row.UserID)
	return nil
}

func (s *Service) GoogleEnabled() bool {
	return s.google != nil && s.google.Enabled()
}

func (s *Service) GoogleAuthURL(state, codeChallenge string) (string, error) {
	if !s.GoogleEnabled() {
		return "", ErrOAuthUnavailable
	}
	return s.google.AuthCodeURL(state, codeChallenge), nil
}

func (s *Service) GoogleCallback(ctx context.Context, code, codeVerifier string, meta ClientMeta) (*Session, error) {
	if !s.GoogleEnabled() {
		return nil, ErrOAuthUnavailable
	}
	accessToken, err := s.google.Exchange(ctx, code, codeVerifier)
	if err != nil {
		return nil, fmt.Errorf("google token exchange: %w", err)
	}
	info, err := s.google.UserInfo(ctx, accessToken)
	if err != nil {
		return nil, fmt.Errorf("google user info: %w", err)
	}
	email := normalizeEmail(info.Email)
	if email == "" || !info.EmailVerified {
		return nil, ErrOAuthEmailUnverified
	}

	account, err := s.q.GetOAuthAccountByProvider(ctx, sqlc.GetOAuthAccountByProviderParams{
		Provider:       "google",
		ProviderUserID: info.Sub,
	})
	if err == nil {
		user, err := s.q.GetUserByID(ctx, account.UserID)
		if err != nil {
			return nil, fmt.Errorf("get linked user: %w", err)
		}
		_ = s.q.UpdateOAuthAccountEmail(ctx, sqlc.UpdateOAuthAccountEmailParams{
			Provider:       "google",
			ProviderUserID: info.Sub,
			Email:          email,
			EmailVerified:  info.EmailVerified,
		})
		_ = s.q.UpdateUserOAuthProfile(ctx, sqlc.UpdateUserOAuthProfileParams{
			ID:            user.ID,
			DisplayName:   safeDisplayName(info.Name, email),
			AvatarUrl:     truncate(info.Picture, 500),
			EmailVerified: info.EmailVerified,
		})
		user.EmailVerified = true
		if user.AvatarUrl == "" {
			user.AvatarUrl = truncate(info.Picture, 500)
		}
		_ = s.q.UpdateUserLastLogin(ctx, user.ID)
		return s.issueSession(ctx, snapshotFromGetUserByID(user), meta, uuid.Nil, uuid.Nil)
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return nil, fmt.Errorf("get oauth account: %w", err)
	}

	user, err := s.findOrCreateGoogleUser(ctx, info, email)
	if err != nil {
		return nil, err
	}
	_ = s.q.UpdateUserLastLogin(ctx, user.ID)
	return s.issueSession(ctx, user, meta, uuid.Nil, uuid.Nil)
}

func (s *Service) findOrCreateGoogleUser(ctx context.Context, info google.UserInfo, email string) (sessionUser, error) {
	// Never create or link an account from an email the provider has not verified.
	if !info.EmailVerified {
		return sessionUser{}, ErrOAuthEmailUnverified
	}
	var created sessionUser
	linkExisting := func(q sqlc.Querier) error {
		user, err := q.GetUserByEmail(ctx, email)
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return errNoUser
			}
			return err
		}
		if !info.EmailVerified {
			return ErrOAuthEmailUnverified
		}
		if _, err := q.CreateOAuthAccount(ctx, sqlc.CreateOAuthAccountParams{
			UserID:         user.ID,
			Provider:       "google",
			ProviderUserID: info.Sub,
			Email:          email,
			EmailVerified:  info.EmailVerified,
		}); err != nil {
			if isUniqueViolation(err) {
				return ErrOAuthAccountConflict
			}
			return err
		}
		// Pre-hijacking defence (OWASP "Account Pre-hijacking", Microsoft
		// MSRC 2022): a manual account whose email was never verified may have
		// been registered by someone who does not own the mailbox. Google has
		// just proven ownership, so the password set earlier is untrusted:
		// drop it and every session issued with it. The real owner can set a
		// new password through the forgot-password link.
		if !user.EmailVerified && user.PasswordHash != "" {
			if err := q.UpdateUserPassword(ctx, sqlc.UpdateUserPasswordParams{ID: user.ID, PasswordHash: ""}); err != nil {
				return err
			}
			if err := q.RevokeAllUserRefreshTokens(ctx, user.ID); err != nil {
				return err
			}
			s.revokeAllUserSessionsRedis(ctx, user.ID)
			user.PasswordHash = ""
		}
		_ = q.MarkUserEmailVerified(ctx, user.ID)
		_ = q.UpdateUserOAuthProfile(ctx, sqlc.UpdateUserOAuthProfileParams{
			ID:            user.ID,
			DisplayName:   safeDisplayName(info.Name, email),
			AvatarUrl:     truncate(info.Picture, 500),
			EmailVerified: info.EmailVerified,
		})
		user.EmailVerified = true
		if user.AvatarUrl == "" {
			user.AvatarUrl = truncate(info.Picture, 500)
		}
		created = snapshotFromGetUserByEmail(user)
		return nil
	}

	createNew := func(q sqlc.Querier) error {
		user, err := q.CreateUser(ctx, sqlc.CreateUserParams{
			Email:        email,
			PasswordHash: "",
			DisplayName:  safeDisplayName(info.Name, email),
			Role:         "parent",
		})
		if err != nil {
			if isUniqueViolation(err) {
				return ErrOAuthAccountConflict
			}
			return err
		}
		if _, err := q.CreateOAuthAccount(ctx, sqlc.CreateOAuthAccountParams{
			UserID:         user.ID,
			Provider:       "google",
			ProviderUserID: info.Sub,
			Email:          email,
			EmailVerified:  true,
		}); err != nil {
			if isUniqueViolation(err) {
				return ErrOAuthAccountConflict
			}
			return err
		}
		_ = q.MarkUserEmailVerified(ctx, user.ID)
		_ = q.UpdateUserOAuthProfile(ctx, sqlc.UpdateUserOAuthProfileParams{
			ID:            user.ID,
			DisplayName:   safeDisplayName(info.Name, email),
			AvatarUrl:     truncate(info.Picture, 500),
			EmailVerified: true,
		})
		user.EmailVerified = true
		user.AvatarUrl = truncate(info.Picture, 500)
		created = snapshotFromCreateUser(user)
		return nil
	}

	run := func(q sqlc.Querier) error {
		linkErr := linkExisting(q)
		if linkErr == nil {
			return nil
		}
		if linkErr != errNoUser {
			return linkErr
		}
		return createNew(q)
	}

	var err error
	if s.pool != nil {
		err = database.RunInTx(ctx, s.pool, func(q *sqlc.Queries) error { return run(q) })
	} else {
		err = run(s.q)
	}
	if err != nil {
		return sessionUser{}, err
	}
	return created, nil
}

func (s *Service) issueSession(ctx context.Context, user sessionUser, meta ClientMeta, familyID, replaces uuid.UUID) (*Session, error) {
	accessToken, err := s.signAccessToken(user)
	if err != nil {
		return nil, err
	}

	rawToken, err := authutil.NewOpaqueToken()
	if err != nil {
		return nil, fmt.Errorf("generate refresh token: %w", err)
	}
	if familyID == uuid.Nil {
		familyID = uuid.New()
	}
	expiresAt := time.Now().Add(s.refreshExpiry)
	row, err := s.q.CreateRefreshToken(ctx, sqlc.CreateRefreshTokenParams{
		UserID:    user.ID,
		TokenHash: authutil.HashToken(rawToken),
		FamilyID:  familyID,
		ExpiresAt: pgtype.Timestamptz{Time: expiresAt, Valid: true},
		UserAgent: truncate(meta.UserAgent, 500),
		Ip:        truncate(meta.IP, 100),
	})
	if err != nil {
		return nil, fmt.Errorf("store refresh token: %w", err)
	}
	if replaces != uuid.Nil {
		_ = s.q.SetRefreshTokenReplacement(ctx, sqlc.SetRefreshTokenReplacementParams{
			ID:         replaces,
			ReplacedBy: pgtype.UUID{Bytes: row.ID, Valid: true},
		})
	}

	if s.redis != nil {
		sessionKey := fmt.Sprintf("session:user:%s:%s", user.ID, familyID)
		_ = s.redis.Set(ctx, sessionKey, meta.IP+"|"+meta.UserAgent, s.refreshExpiry).Err()
		userSessionsKey := fmt.Sprintf("user:sessions:%s", user.ID)
		_ = s.redis.SAdd(ctx, userSessionsKey, familyID.String()).Err()
		_ = s.redis.Expire(ctx, userSessionsKey, s.refreshExpiry).Err()
	}

	return &Session{
		AuthResponse: AuthResponse{
			AccessToken: accessToken,
			ExpiresIn:   int64(s.jwtExpiry.Seconds()),
			User:        user.dto(),
		},
		RefreshToken:  rawToken,
		RefreshExpiry: expiresAt,
	}, nil
}

func (s *Service) signAccessToken(user sessionUser) (string, error) {
	now := time.Now()
	claims := middleware.AuthClaims{
		UserID: user.ID,
		Role:   user.Role,
		RegisteredClaims: jwt.RegisteredClaims{
			Issuer:    s.issuer,
			Subject:   user.ID.String(),
			Audience:  jwt.ClaimStrings{s.audience},
			ExpiresAt: jwt.NewNumericDate(now.Add(s.jwtExpiry)),
			NotBefore: jwt.NewNumericDate(now.Add(-30 * time.Second)),
			IssuedAt:  jwt.NewNumericDate(now),
			ID:        uuid.NewString(),
		},
	}
	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	signed, err := token.SignedString([]byte(s.jwtSecret))
	if err != nil {
		return "", fmt.Errorf("sign jwt: %w", err)
	}
	return signed, nil
}

type sessionUser struct {
	ID            uuid.UUID
	Email         string
	PasswordHash  string
	DisplayName   string
	Role          string
	EmailVerified bool
	AvatarURL     string
	CreatedAt     time.Time
}

func (u sessionUser) dto() UserDTO {
	return UserDTO{
		ID:            u.ID,
		Email:         u.Email,
		DisplayName:   u.DisplayName,
		Role:          u.Role,
		EmailVerified: u.EmailVerified,
		AvatarURL:     u.AvatarURL,
		CreatedAt:     u.CreatedAt,
	}
}

func snapshotFromCreateUser(u sqlc.CreateUserRow) sessionUser {
	return sessionUser{
		ID: u.ID, Email: u.Email, PasswordHash: u.PasswordHash, DisplayName: u.DisplayName,
		Role: u.Role, EmailVerified: u.EmailVerified, AvatarURL: u.AvatarUrl, CreatedAt: u.CreatedAt.Time,
	}
}

func snapshotFromGetUserByEmail(u sqlc.GetUserByEmailRow) sessionUser {
	return sessionUser{
		ID: u.ID, Email: u.Email, PasswordHash: u.PasswordHash, DisplayName: u.DisplayName,
		Role: u.Role, EmailVerified: u.EmailVerified, AvatarURL: u.AvatarUrl, CreatedAt: u.CreatedAt.Time,
	}
}

func snapshotFromGetUserByID(u sqlc.GetUserByIDRow) sessionUser {
	return sessionUser{
		ID: u.ID, Email: u.Email, PasswordHash: u.PasswordHash, DisplayName: u.DisplayName,
		Role: u.Role, EmailVerified: u.EmailVerified, AvatarURL: u.AvatarUrl, CreatedAt: u.CreatedAt.Time,
	}
}

func normalizeEmail(email string) string {
	return strings.ToLower(strings.TrimSpace(email))
}

func clientKey(ip string) string {
	if strings.TrimSpace(ip) == "" {
		return "unknown"
	}
	return ip
}

func isUniqueViolation(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23505"
}

func safeDisplayName(name, email string) string {
	name = strings.TrimSpace(name)
	if name == "" {
		name = strings.SplitN(email, "@", 2)[0]
	}
	if utf8.RuneCountInString(name) > 80 {
		runes := []rune(name)
		name = string(runes[:80])
	}
	return name
}

func truncate(value string, max int) string {
	if len(value) <= max {
		return value
	}
	return value[:max]
}

func formatDurationID(d time.Duration) string {
	if d%time.Hour == 0 {
		return fmt.Sprintf("%d jam", int(d.Hours()))
	}
	return fmt.Sprintf("%d menit", int(d.Minutes()))
}

var (
	ErrInvalidRequest   = errors.New("invalid request")
	ErrInvalidOTP       = errors.New("invalid or expired OTP")
	ErrOTPLocked        = errors.New("too many wrong attempts, please request a new code")
	ErrWrongPassword    = errors.New("current password is incorrect")
	ErrPasswordUnchanged = errors.New("new password must be different from the current one")
	errNoUser           = errors.New("no user")
)

const otpMaxAttempts = 3
const otpLength = 6

// ErrCooldownActive is returned when an OTP request is made before the cooldown period has elapsed.
type ErrCooldownActive struct {
	RemainingSeconds int
}

func (e *ErrCooldownActive) Error() string {
	return fmt.Sprintf("Harap tunggu %d detik sebelum meminta kode baru", e.RemainingSeconds)
}

// checkAndSetCooldown ensures a cooldown window between OTP requests.
// Uses Redis SetNX when available, falling back to sync.Map in memory.
func (s *Service) checkAndSetCooldown(ctx context.Context, prefix, key string, duration time.Duration) error {
	cooldownKey := fmt.Sprintf("cooldown:%s:%s", prefix, key)
	if s.redis != nil {
		set, err := s.redis.SetNX(ctx, cooldownKey, "1", duration).Result()
		if err != nil {
			return nil
		}
		if !set {
			ttl, err := s.redis.TTL(ctx, cooldownKey).Result()
			rem := int(duration.Seconds())
			if err == nil && ttl > 0 {
				rem = int(math.Ceil(ttl.Seconds()))
			}
			if rem < 1 {
				rem = 1
			}
			return &ErrCooldownActive{RemainingSeconds: rem}
		}
		return nil
	}

	now := time.Now()
	if v, ok := s.memCooldown.Load(cooldownKey); ok {
		if exp, ok := v.(time.Time); ok && now.Before(exp) {
			rem := int(math.Ceil(exp.Sub(now).Seconds()))
			if rem < 1 {
				rem = 1
			}
			return &ErrCooldownActive{RemainingSeconds: rem}
		}
	}
	s.memCooldown.Store(cooldownKey, now.Add(duration))
	return nil
}

// sendVerificationEmailOTP generates, stores, and sends an account verification OTP.
func (s *Service) sendVerificationEmailOTP(ctx context.Context, userID uuid.UUID, email, displayName string, meta ClientMeta) (string, error) {
	otp, err := generateOTP()
	if err != nil {
		return "", fmt.Errorf("generate verification otp: %w", err)
	}
	emailHash := authutil.HashToken(normalizeEmail(email))
	otpHash := hashOTP(otp)

	if s.redis != nil {
		otpKey := "verify_email:otp:" + emailHash
		attemptsKey := "verify_email:attempts:" + emailHash
		_ = s.redis.Set(ctx, otpKey, otpHash, 10*time.Minute).Err()
		_ = s.redis.Set(ctx, attemptsKey, 0, 10*time.Minute).Err()
	} else {
		s.memVerifyOTP.Store(emailHash, otpHash)
		s.memVerifyAttempts.Store(emailHash, 0)
	}

	body := fmt.Sprintf(
		"Halo %s,\n\nTerima kasih telah mendaftar di Geazy. Kode verifikasi akun Anda: %s\n\n"+
			"Kode ini berlaku selama 10 menit. Masukkan kode ini pada aplikasi untuk mengaktifkan akun Anda.\n\n"+
			"Jika Anda tidak merasa mendaftar di Geazy, abaikan email ini.\n\nSalam,\nTim Geazy",
		displayName, otp)

	if s.mailer != nil && s.mailer.Enabled() {
		if err := s.mailer.Send(ctx, mailer.Message{
			To:      email,
			Subject: "Kode Verifikasi Akun Geazy",
			Text:    body,
		}); err != nil {
			s.logger.Error("verification_email_failed", "user_id", userID, "error", err)
		}
	} else if s.appEnv == "development" {
		s.logger.Warn("verification_otp_dev_plaintext", "email", email, "otp", otp)
	}

	return otp, nil
}

// VerifyEmail verifies user email with the 5-digit OTP and issues a session upon success.
func (s *Service) VerifyEmail(ctx context.Context, req VerifyEmailRequest, meta ClientMeta) (*Session, error) {
	email := normalizeEmail(req.Email)
	emailHash := authutil.HashToken(email)

	limitKey := "verify_email_attempt:" + clientKey(meta.IP) + ":" + emailHash
	allowed, _ := s.limiter.Allow(ctx, limitKey, 10, 15*time.Minute)
	if !allowed {
		return nil, ErrTooManyRequests
	}

	user, err := s.q.GetUserByEmail(ctx, email)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrInvalidOTP
		}
		return nil, fmt.Errorf("get user for verification: %w", err)
	}

	var expectedHash string
	if s.redis != nil {
		otpKey := "verify_email:otp:" + emailHash
		attemptsKey := "verify_email:attempts:" + emailHash

		attempts, _ := s.redis.Get(ctx, attemptsKey).Int()
		if attempts >= 3 {
			_ = s.redis.Del(ctx, otpKey)
			return nil, ErrOTPLocked
		}

		val, err := s.redis.Get(ctx, otpKey).Result()
		if err != nil || val == "" {
			return nil, ErrInvalidOTP
		}
		expectedHash = val

		if subtle.ConstantTimeCompare([]byte(hashOTP(req.OTP)), []byte(expectedHash)) != 1 {
			_ = s.redis.Incr(ctx, attemptsKey)
			return nil, ErrInvalidOTP
		}

		_ = s.redis.Del(ctx, otpKey, attemptsKey)
	} else {
		attemptsRaw, _ := s.memVerifyAttempts.Load(emailHash)
		attempts, _ := attemptsRaw.(int)
		if attempts >= otpMaxAttempts {
			s.memVerifyOTP.Delete(emailHash)
			s.memVerifyAttempts.Delete(emailHash)
			return nil, ErrOTPLocked
		}
		val, ok := s.memVerifyOTP.Load(emailHash)
		if !ok {
			return nil, ErrInvalidOTP
		}
		expectedHash = val.(string)
		if subtle.ConstantTimeCompare([]byte(hashOTP(req.OTP)), []byte(expectedHash)) != 1 {
			s.memVerifyAttempts.Store(emailHash, attempts+1)
			return nil, ErrInvalidOTP
		}
		s.memVerifyOTP.Delete(emailHash)
		s.memVerifyAttempts.Delete(emailHash)
	}

	if err := s.q.MarkUserEmailVerified(ctx, user.ID); err != nil {
		return nil, fmt.Errorf("mark email verified: %w", err)
	}

	user.EmailVerified = true
	_ = s.q.UpdateUserLastLogin(ctx, user.ID)
	return s.issueSession(ctx, snapshotFromGetUserByEmail(user), meta, uuid.Nil, uuid.Nil)
}

// ResendVerification resends an email verification OTP to unverified accounts.
func (s *Service) ResendVerification(ctx context.Context, req ResendVerificationRequest, meta ClientMeta) (*MessageResponse, error) {
	email := normalizeEmail(req.Email)
	emailHash := authutil.HashToken(email)

	// Enforce 60-second cooldown per email
	if err := s.checkAndSetCooldown(ctx, "verify_email", emailHash, 60*time.Second); err != nil {
		return nil, err
	}

	ipAllowed, _ := s.limiter.Allow(ctx, "resend-verify-ip:"+clientKey(meta.IP), 5, 15*time.Minute)
	emailAllowed, _ := s.limiter.Allow(ctx, "resend-verify-email:"+emailHash, 3, time.Hour)
	if !ipAllowed || !emailAllowed {
		return nil, ErrTooManyRequests
	}

	result := &MessageResponse{
		Message:         "Jika email terdaftar dan belum diverifikasi, kode verifikasi baru telah dikirimkan.",
		CooldownSeconds: 60,
	}
	user, err := s.q.GetUserByEmail(ctx, email)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return result, nil
		}
		return nil, fmt.Errorf("get user for resend verification: %w", err)
	}
	if user.EmailVerified {
		return &MessageResponse{Message: "Akun ini sudah diverifikasi sebelumnya. Silakan login."}, nil
	}

	otp, err := s.sendVerificationEmailOTP(ctx, user.ID, user.Email, user.DisplayName, meta)
	if err != nil {
		return nil, err
	}
	if s.appEnv == "development" && (s.mailer == nil || !s.mailer.Enabled()) {
		result.DevOTP = otp
	}
	return result, nil
}

// RequestOTP sends a 5-digit OTP to the user's email for the pre-login
// forgot-password flow. Rate limited: 5/15min per IP, 3/hour per email, 60s cooldown.
func (s *Service) RequestOTP(ctx context.Context, req ForgotPasswordRequest, meta ClientMeta) (*MessageResponse, error) {
	email := normalizeEmail(req.Email)
	emailHash := authutil.HashToken(email)

	// Enforce 60-second cooldown per email
	if err := s.checkAndSetCooldown(ctx, "forgot_password", emailHash, 60*time.Second); err != nil {
		return nil, err
	}

	ipAllowed, _ := s.limiter.Allow(ctx, "otp-ip:"+clientKey(meta.IP), 5, 15*time.Minute)
	emailAllowed, _ := s.limiter.Allow(ctx, "otp-email:"+emailHash, 3, time.Hour)
	if !ipAllowed || !emailAllowed {
		return nil, ErrTooManyRequests
	}

	// Always return success to prevent user enumeration.
	result := &MessageResponse{
		Message:         "Jika email terdaftar, kode OTP akan dikirimkan ke inbox Anda. Berlaku 10 menit.",
		CooldownSeconds: 60,
	}
	user, err := s.q.GetUserByEmail(ctx, email)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return result, nil
		}
		return nil, fmt.Errorf("get user for otp: %w", err)
	}

	// Invalidate any pending OTPs before issuing a new one.
	_ = s.q.InvalidateUserOTPs(ctx, user.ID)

	// Generate a 5-digit OTP.
	otp, err := generateOTP()
	if err != nil {
		return nil, fmt.Errorf("generate otp: %w", err)
	}
	otpHash := hashOTP(otp)
	if _, err := s.q.CreatePasswordOTP(ctx, sqlc.CreatePasswordOTPParams{
		UserID:      user.ID,
		OtpHash:     otpHash,
		ExpiresAt:   pgtype.Timestamptz{Time: time.Now().Add(10 * time.Minute), Valid: true},
		RequestedIp: meta.IP,
	}); err != nil {
		return nil, fmt.Errorf("store otp: %w", err)
	}

	body := fmt.Sprintf(
		"Halo %s,\n\nKode OTP Geazy Anda: %s\n\nMasukkan kode ini di halaman lupa password. "+
			"Kode berlaku 10 menit dan hanya dapat digunakan sekali.\n\n"+
			"Jika Anda tidak meminta kode ini, abaikan email ini.\n\nSalam,\nTim Geazy",
		user.DisplayName, otp)

	if s.mailer != nil && s.mailer.Enabled() {
		if err := s.mailer.Send(ctx, mailer.Message{
			To:      user.Email,
			Subject: "Kode OTP Reset Password Geazy",
			Text:    body,
		}); err != nil {
			s.logger.Error("otp_email_failed", "user_id", user.ID, "error", err)
		}
	} else if s.appEnv == "development" {
		result.DevOTP = otp
		s.logger.Warn("otp_dev_plaintext", "user_id", user.ID, "otp", otp)
	} else {
		s.logger.Error("otp_mailer_not_configured", "user_id", user.ID)
	}

	return result, nil
}

// ResendOTP handles explicit resending of forgot-password OTP with cooldown enforcement.
func (s *Service) ResendOTP(ctx context.Context, req ResendOTPRequest, meta ClientMeta) (*MessageResponse, error) {
	return s.RequestOTP(ctx, ForgotPasswordRequest{Email: req.Email}, meta)
}

// VerifyOTP checks the 5-digit OTP and, if correct, returns a short-lived
// (5-minute) reset JWT so the client can call ResetPasswordWithOTP without
// re-sending the OTP.
func (s *Service) VerifyOTP(ctx context.Context, req VerifyOTPRequest) (string, error) {
	email := normalizeEmail(req.Email)
	user, err := s.q.GetUserByEmail(ctx, email)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return "", ErrInvalidOTP
		}
		return "", fmt.Errorf("get user: %w", err)
	}

	otpRow, err := s.q.GetActiveOTPByUser(ctx, user.ID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return "", ErrInvalidOTP
		}
		return "", fmt.Errorf("get otp: %w", err)
	}

	// Atomically increment attempts before comparing OTP to prevent concurrent brute-force races.
	inc, err := s.q.IncrementOTPAttempts(ctx, otpRow.ID)
	if err != nil {
		return "", fmt.Errorf("increment otp attempts: %w", err)
	}
	if inc.Attempts > otpMaxAttempts {
		_ = s.q.InvalidateUserOTPs(ctx, user.ID)
		return "", ErrOTPLocked
	}

	if subtle.ConstantTimeCompare([]byte(hashOTP(req.OTP)), []byte(otpRow.OtpHash)) != 1 {
		return "", ErrInvalidOTP
	}

	// Mark OTP as used.
	_ = s.q.UseOTP(ctx, otpRow.ID)

	// Issue a short-lived (5-min) reset JWT bound to the user ID.
	now := time.Now()
	claims := jwt.RegisteredClaims{
		Subject:   user.ID.String(),
		Issuer:    s.issuer,
		Audience:  jwt.ClaimStrings{s.audience},
		IssuedAt:  jwt.NewNumericDate(now),
		ExpiresAt: jwt.NewNumericDate(now.Add(5 * time.Minute)),
		ID:        "otp-reset",
	}
	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	signed, err := token.SignedString([]byte(s.jwtSecret))
	if err != nil {
		return "", fmt.Errorf("sign reset jwt: %w", err)
	}
	return signed, nil
}

// ResetPasswordWithOTP sets a new password after the user has successfully
// verified their OTP (the resetJWT from VerifyOTP is required).
func (s *Service) ResetPasswordWithOTP(ctx context.Context, req ResetPasswordWithOTPRequest) error {
	// Validate the short-lived reset JWT.
	options := []jwt.ParserOption{
		jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Alg()}),
		jwt.WithExpirationRequired(),
	}
	if s.issuer != "" {
		options = append(options, jwt.WithIssuer(s.issuer))
	}
	if s.audience != "" {
		options = append(options, jwt.WithAudience(s.audience))
	}
	token, err := jwt.ParseWithClaims(req.ResetToken, &jwt.RegisteredClaims{}, func(t *jwt.Token) (any, error) {
		return []byte(s.jwtSecret), nil
	}, options...)
	if err != nil || !token.Valid {
		return ErrInvalidOTP
	}
	claims, ok := token.Claims.(*jwt.RegisteredClaims)
	if !ok || claims.ID != "otp-reset" {
		return ErrInvalidOTP
	}
	userID, err := uuid.Parse(claims.Subject)
	if err != nil {
		return ErrInvalidOTP
	}

	user, err := s.q.GetUserByID(ctx, userID)
	if err != nil {
		return ErrInvalidOTP
	}
	if err := authutil.ValidatePassword(req.Password, user.Email, user.DisplayName); err != nil {
		return ErrWeakPassword
	}

	hash, err := authutil.HashPassword(req.Password)
	if err != nil {
		return fmt.Errorf("hash password: %w", err)
	}
	if err := s.q.UpdateUserPassword(ctx, sqlc.UpdateUserPasswordParams{ID: userID, PasswordHash: hash}); err != nil {
		return fmt.Errorf("update password: %w", err)
	}
	_ = s.q.MarkUserEmailVerified(ctx, userID)
	_ = s.q.RevokeAllUserRefreshTokens(ctx, userID)
	s.revokeAllUserSessionsRedis(ctx, userID)
	_ = s.q.InvalidateUserPasswordResetTokens(ctx, userID)
	_ = s.q.InvalidateUserOTPs(ctx, userID)
	return nil
}

// ChangePassword updates the password for an already-authenticated user.
// Requires the current password for confirmation.
func (s *Service) ChangePassword(ctx context.Context, userID uuid.UUID, req ChangePasswordRequest) error {
	user, err := s.q.GetUserByID(ctx, userID)
	if err != nil {
		return fmt.Errorf("get user: %w", err)
	}
	if user.PasswordHash == "" {
		// OAuth-only account — no password set yet, treat as "wrong password".
		return ErrWrongPassword
	}
	ok, _, err := authutil.VerifyPassword(req.OldPassword, user.PasswordHash)
	if err != nil || !ok {
		return ErrWrongPassword
	}

	// Reject trivially identical new password (argon2id constant-time compare).
	if same, _, _ := authutil.VerifyPassword(req.NewPassword, user.PasswordHash); same {
		return ErrPasswordUnchanged
	}

	if err := authutil.ValidatePassword(req.NewPassword, user.Email, user.DisplayName); err != nil {
		return ErrWeakPassword
	}
	hash, err := authutil.HashPassword(req.NewPassword)
	if err != nil {
		return fmt.Errorf("hash password: %w", err)
	}
	if err := s.q.UpdateUserPassword(ctx, sqlc.UpdateUserPasswordParams{ID: userID, PasswordHash: hash}); err != nil {
		return fmt.Errorf("update password: %w", err)
	}
	// Revoke all refresh tokens except the current session (caller keeps access token).
	_ = s.q.RevokeAllUserRefreshTokens(ctx, userID)
	s.revokeAllUserSessionsRedis(ctx, userID)
	return nil
}

// generateOTP returns a zero-padded 5-digit OTP string using crypto/rand.
func generateOTP() (string, error) {
	var buf [3]byte
	if _, err := crand.Read(buf[:]); err != nil {
		return "", err
	}
	n := (int(buf[0])<<16 | int(buf[1])<<8 | int(buf[2])) % 100_000
	return fmt.Sprintf("%05d", n), nil
}

// hashOTP returns the hex-encoded SHA-256 of the OTP string.
func hashOTP(otp string) string {
	sum := sha256.Sum256([]byte(otp))
	return fmt.Sprintf("%x", sum)
}
