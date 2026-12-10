package service

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/tourecheickaw-dev/Mali-crowdfunding-app/internal/models"
)

var (
	// ErrPhoneNotAllowed: the phone number of the account is not in a supported country.
	ErrPhoneNotAllowed = errors.New("phone number not allowed")
	// ErrPhoneTaken: another organizer profile already uses this phone number.
	ErrPhoneTaken = errors.New("phone number already used by another account")
	// ErrInvalidProfile: the submitted name or bio is not valid.
	ErrInvalidProfile = errors.New("invalid profile data")
)

// allowTestPhones lets a foreign number (e.g. +49 for tests from Germany)
// create a profile. Never active in production.
func allowTestPhones() bool {
	return os.Getenv("ALLOW_TEST_PHONES") == "true" && os.Getenv("APP_ENV") != "production"
}

// EnsureOrganizer returns the organizer profile of a logged-in user and
// creates it on first login. userID is the Cognito "sub" and becomes the
// organizer ID. The user never fills a "register" form: the profile is
// created in the background.
func (s *OrganiserService) EnsureOrganizer(ctx context.Context, userID, rawPhone string) (*models.Organizer, error) {
	if userID == "" {
		return nil, errors.New("user ID is required")
	}

	existing, err := s.organiserRepo.GetOrganizerByID(ctx, userID)
	if err != nil {
		return nil, fmt.Errorf("failed to load organizer: %w", err)
	}
	if existing != nil {
		return existing, nil
	}

	phone, err := normalizePhone(rawPhone)
	if err != nil {
		if !allowTestPhones() {
			return nil, fmt.Errorf("%w: %v", ErrPhoneNotAllowed, err)
		}
		phone = rawPhone
	}
	if !isUEMOAPhone(phone) && !allowTestPhones() {
		return nil, ErrPhoneNotAllowed
	}

	other, err := s.organiserRepo.GetOrganizerByPhone(ctx, phone)
	if err != nil {
		return nil, fmt.Errorf("failed to check existing organizer: %w", err)
	}
	if other != nil && other.ID != userID {
		return nil, ErrPhoneTaken
	}

	now := time.Now()
	organizer := models.Organizer{
		ID:                 userID,
		DisplayName:        "Organisateur",
		Phone:              phone,
		Country:            countryFromPhone(phone),
		VerificationStatus: models.OrganizerUnverified,
		CreatedAt:          now,
		UpdatedAt:          now,
	}
	if err := s.organiserRepo.SaveOrganizer(ctx, &organizer); err != nil {
		return nil, fmt.Errorf("failed to save organizer: %w", err)
	}
	return &organizer, nil
}

// UpdateProfile changes the public name and bio of an organizer.
func (s *OrganiserService) UpdateProfile(ctx context.Context, id, displayName, bio string) (*models.Organizer, error) {
	displayName = strings.TrimSpace(displayName)
	bio = strings.TrimSpace(bio)
	if n := utf8.RuneCountInString(displayName); n < 2 || n > 100 {
		return nil, fmt.Errorf("%w: name must have 2 to 100 characters", ErrInvalidProfile)
	}
	if utf8.RuneCountInString(bio) > 500 {
		return nil, fmt.Errorf("%w: bio is limited to 500 characters", ErrInvalidProfile)
	}

	organizer, err := s.organiserRepo.GetOrganizerByID(ctx, id)
	if err != nil {
		return nil, fmt.Errorf("failed to load organizer: %w", err)
	}
	if organizer == nil {
		return nil, errors.New("organizer not found")
	}

	organizer.DisplayName = displayName
	organizer.Bio = bio
	organizer.UpdatedAt = time.Now()
	if err := s.organiserRepo.SaveOrganizer(ctx, organizer); err != nil {
		return nil, fmt.Errorf("failed to save organizer: %w", err)
	}
	return organizer, nil
}
