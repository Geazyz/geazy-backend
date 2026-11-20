package children

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/Geazyz/geazy-backend/internal/db/sqlc"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

var (
	ErrInvalidBirthDate = errors.New("birth_date must be YYYY-MM-DD and not in the future")
	ErrChildNotFound    = errors.New("child not found")
)

type Service struct {
	q sqlc.Querier
}

func NewService(q sqlc.Querier) *Service {
	return &Service{q: q}
}

func (s *Service) Create(ctx context.Context, userID uuid.UUID, req CreateChildRequest) (*ChildDTO, error) {
	bd, err := parseBirthDate(req.BirthDate)
	if err != nil {
		return nil, ErrInvalidBirthDate
	}

	row, err := s.q.CreateChild(ctx, sqlc.CreateChildParams{
		UserID:          userID,
		Nickname:        req.Nickname,
		BirthDate:       pgtype.Date{Time: bd, Valid: true},
		Gender:          req.Gender,
		IsBreastfeeding: req.IsBreastfeeding,
	})
	if err != nil {
		return nil, fmt.Errorf("create child: %w", err)
	}
	dto := toDTO(row)
	return &dto, nil
}

func (s *Service) List(ctx context.Context, userID uuid.UUID) ([]ChildDTO, error) {
	rows, err := s.q.ListChildrenByUser(ctx, userID)
	if err != nil {
		return nil, fmt.Errorf("list children: %w", err)
	}
	out := make([]ChildDTO, len(rows))
	for i, r := range rows {
		out[i] = toDTO(r)
	}
	return out, nil
}

func (s *Service) Get(ctx context.Context, childID, userID uuid.UUID) (*ChildDTO, error) {
	row, err := s.q.GetChildByID(ctx, sqlc.GetChildByIDParams{
		ID:     childID,
		UserID: userID,
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrChildNotFound
		}
		return nil, fmt.Errorf("get child: %w", err)
	}
	dto := toDTO(row)
	return &dto, nil
}

func (s *Service) Update(ctx context.Context, childID, userID uuid.UUID, req UpdateChildRequest) (*ChildDTO, error) {
	bd, err := parseBirthDate(req.BirthDate)
	if err != nil {
		return nil, ErrInvalidBirthDate
	}

	row, err := s.q.UpdateChild(ctx, sqlc.UpdateChildParams{
		ID:              childID,
		UserID:          userID,
		Nickname:        req.Nickname,
		BirthDate:       pgtype.Date{Time: bd, Valid: true},
		Gender:          req.Gender,
		IsBreastfeeding: req.IsBreastfeeding,
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrChildNotFound
		}
		return nil, fmt.Errorf("update child: %w", err)
	}
	dto := toDTO(row)
	return &dto, nil
}

func (s *Service) Delete(ctx context.Context, childID, userID uuid.UUID) error {
	rows, err := s.q.DeleteChild(ctx, sqlc.DeleteChildParams{ID: childID, UserID: userID})
	if err != nil {
		return fmt.Errorf("delete child: %w", err)
	}
	if rows == 0 {
		return ErrChildNotFound
	}
	return nil
}

func CalculateAgeOnDate(birthDate, refDate time.Time) (ageDays int, ageMonths int) {
	b := time.Date(birthDate.Year(), birthDate.Month(), birthDate.Day(), 0, 0, 0, 0, time.UTC)
	r := time.Date(refDate.Year(), refDate.Month(), refDate.Day(), 0, 0, 0, 0, time.UTC)
	if r.Before(b) {
		return 0, 0
	}
	ageDays = int(r.Sub(b).Hours() / 24)
	ageMonths = int(float64(ageDays) / 30.4375)
	return ageDays, ageMonths
}

func parseBirthDate(raw string) (time.Time, error) {
	t, err := time.Parse("2006-01-02", raw)
	if err != nil {
		return time.Time{}, err
	}
	if t.After(time.Now().Add(24 * time.Hour)) {
		return time.Time{}, errors.New("future date")
	}
	return t, nil
}

func toDTO(c sqlc.Child) ChildDTO {
	ageDays, ageMonths := CalculateAgeOnDate(c.BirthDate.Time, time.Now())
	ageGroup := "mpasi_6_24m"
	eligible := true
	if ageMonths < 6 {
		ageGroup = "under_6m"
		eligible = false
	} else if ageMonths > 24 {
		ageGroup = "over_24m"
	}

	return ChildDTO{
		ID:              c.ID,
		UserID:          c.UserID,
		Nickname:        c.Nickname,
		BirthDate:       c.BirthDate.Time.Format("2006-01-02"),
		Gender:          c.Gender,
		IsBreastfeeding: c.IsBreastfeeding,
		AgeDays:         ageDays,
		AgeMonths:       ageMonths,
		AgeGroup:        ageGroup,
		MPASIEligible:   eligible,
		CreatedAt:       c.CreatedAt.Time,
		UpdatedAt:       c.UpdatedAt.Time,
	}
}
