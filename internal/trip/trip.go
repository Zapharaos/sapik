package trip

import (
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/Zapharaos/sapik-backend/internal/money"
	"github.com/google/uuid"
)

var (
	// ErrNotFound is returned when a trip, participant or category does not exist.
	ErrNotFound = errors.New("not found")
	// ErrInUse is returned when deleting a participant still referenced by expenses.
	ErrInUse = errors.New("still used by expenses")
	// ErrClaimed is returned when a participant is already someone else's account.
	ErrClaimed = errors.New("participant already linked to another account")
	// ErrTagExists is returned when a trip already has a tag of that name.
	ErrTagExists = errors.New("a tag of that name exists")
)

// Trip is a group of expenses shared between participants.
type Trip struct {
	ID          uuid.UUID `json:"id"`
	Name        string    `json:"name"`
	Description string    `json:"description"`
	Emoji       string    `json:"emoji"`
	// Currency is the base currency in which balances are settled.
	Currency string `json:"currency"`
	// AltCurrency is the second currency shown next to every amount (optional).
	AltCurrency  string        `json:"altCurrency"`
	StartDate    string        `json:"startDate"`
	EndDate      string        `json:"endDate"`
	Participants []Participant `json:"participants"`
	Categories   []Category    `json:"categories"`
	Tags         []Tag         `json:"tags"`
	// ArchivedAt is set when the trip was archived (RFC 3339), empty while active.
	ArchivedAt string    `json:"archivedAt"`
	CreatedAt  time.Time `json:"createdAt"`
	UpdatedAt  time.Time `json:"updatedAt"`
	// OwnerID is the account managing the trip (nil for a trip from before accounts).
	OwnerID *uuid.UUID `json:"ownerId"`

	// For whoever asks: "owner" or "member", and the participant they are (nil when none).
	Role string     `json:"role,omitempty"`
	Me   *uuid.UUID `json:"me"`

	// Summary of the shared expenses (personal ones excluded), computed on reads.
	ExpenseCount int     `json:"expenseCount"`
	Total        float64 `json:"total"`
}

// Participant is a person taking part in a trip.
type Participant struct {
	ID       uuid.UUID `json:"id"`
	TripID   uuid.UUID `json:"tripId"`
	Name     string    `json:"name"`
	Color    string    `json:"color"`
	Position int       `json:"position"`
	// UserID is the account this participant is (nil when none), named UserName.
	UserID   *uuid.UUID `json:"userId"`
	UserName string     `json:"userName"`
	// HasLink is set while the participant has a secret link to the trip.
	HasLink bool `json:"hasLink"`
}

// Category labels expenses (an expense can have several).
type Category struct {
	ID       uuid.UUID `json:"id"`
	TripID   uuid.UUID `json:"tripId"`
	Name     string    `json:"name"`
	Icon     string    `json:"icon"`
	Color    string    `json:"color"`
	Position int       `json:"position"`
}

// Input is the editable part of a trip.
type Input struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	Emoji       string `json:"emoji"`
	Currency    string `json:"currency"`
	AltCurrency string `json:"altCurrency"`
	StartDate   string `json:"startDate"`
	EndDate     string `json:"endDate"`
	// Participants is only read on creation: names of the first participants.
	Participants []string `json:"participants,omitempty"`
}

// Normalize trims the input and upper-cases its currencies.
func (in *Input) Normalize() {
	in.Name = strings.TrimSpace(in.Name)
	in.Description = strings.TrimSpace(in.Description)
	in.Emoji = strings.TrimSpace(in.Emoji)
	in.Currency = money.Normalize(in.Currency)
	in.AltCurrency = money.Normalize(in.AltCurrency)
	if in.AltCurrency == in.Currency {
		in.AltCurrency = ""
	}
}

// Validate checks an input.
func (in *Input) Validate() error {
	if in.Name == "" {
		return errors.New("name is required")
	}
	if !money.Valid(in.Currency) {
		return errors.New("currency must be an ISO 4217 code")
	}
	if in.AltCurrency != "" && !money.Valid(in.AltCurrency) {
		return errors.New("altCurrency must be an ISO 4217 code")
	}
	for _, d := range []string{in.StartDate, in.EndDate} {
		if d == "" {
			continue
		}
		if _, err := time.Parse(time.DateOnly, d); err != nil {
			return errors.New("dates must use the YYYY-MM-DD format")
		}
	}
	if in.StartDate != "" && in.EndDate != "" && in.EndDate < in.StartDate {
		return errors.New("endDate must be after startDate")
	}
	return nil
}

// DuplicateInput names the copy of a trip.
type DuplicateInput struct {
	Name string `json:"name"`
}

// ArchiveInput archives or restores a trip.
type ArchiveInput struct {
	Archived bool `json:"archived"`
}

// ParticipantInput is the editable part of a participant.
type ParticipantInput struct {
	Name     string `json:"name"`
	Color    string `json:"color"`
	Position *int   `json:"position,omitempty"`
}

// Tag groups expenses across categories (a city of a road trip, an
// occasion): an expense has several, and counts in full in each.
type Tag struct {
	ID       uuid.UUID `json:"id"`
	TripID   uuid.UUID `json:"tripId"`
	Name     string    `json:"name"`
	Icon     string    `json:"icon"`
	Color    string    `json:"color"`
	Position int       `json:"position"`
}

// TagInput is the editable part of a tag.
type TagInput struct {
	Name     string `json:"name"`
	Icon     string `json:"icon"`
	Color    string `json:"color"`
	Position *int   `json:"position,omitempty"`
}

// MaxTagLength is the length of a tag name, in characters.
const MaxTagLength = 40

// Normalize collapses the spaces of the name and trims the icon and color.
func (in *TagInput) Normalize() {
	in.Name = strings.Join(strings.Fields(in.Name), " ")
	in.Icon = strings.TrimSpace(in.Icon)
	in.Color = strings.TrimSpace(in.Color)
}

// Validate checks the name.
func (in TagInput) Validate() error {
	if in.Name == "" {
		return errors.New("name is required")
	}
	if utf8.RuneCountInString(in.Name) > MaxTagLength {
		return errors.New("a tag is 40 characters at most")
	}
	return nil
}

// CategoryInput is the editable part of a category.
type CategoryInput struct {
	Name     string `json:"name"`
	Icon     string `json:"icon"`
	Color    string `json:"color"`
	Position *int   `json:"position,omitempty"`
}

// DefaultCategories returns the categories created with every trip.
func DefaultCategories() []CategoryInput {
	return append([]CategoryInput(nil), defaultCategories...)
}

// defaultCategories are created with every trip.
var defaultCategories = []CategoryInput{
	{Name: "Restaurant", Icon: "🍽️", Color: "#f97316"},
	{Name: "Courses", Icon: "🛒", Color: "#22c55e"},
	{Name: "Transport", Icon: "🚕", Color: "#3b82f6"},
	{Name: "Hébergement", Icon: "🏨", Color: "#8b5cf6"},
	{Name: "Activités", Icon: "🎟️", Color: "#ec4899"},
	{Name: "Bar & sorties", Icon: "🍻", Color: "#eab308"},
	{Name: "Shopping", Icon: "🛍️", Color: "#14b8a6"},
	{Name: "Tourisme", Icon: "⛩️", Color: "#0ea5e9"},
	{Name: "Souvenirs", Icon: "🎗️", Color: "#d946ef"},
	{Name: "Cadeaux", Icon: "🎁", Color: "#e11d48"},
	{Name: "Autre", Icon: "📦", Color: "#64748b"},
}

// participantColors are assigned in turn to new participants without a color.
var participantColors = []string{
	"#f43f5e", "#3b82f6", "#22c55e", "#f59e0b", "#8b5cf6", "#06b6d4", "#ec4899", "#84cc16", "#f97316", "#6366f1",
}
