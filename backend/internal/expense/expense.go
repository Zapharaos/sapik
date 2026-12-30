package expense

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/Zapharaos/sapik-backend/internal/money"
	"github.com/Zapharaos/sapik-backend/internal/rates"
	"github.com/Zapharaos/sapik-backend/internal/trip"
	"github.com/google/uuid"
)

// ErrNotFound is returned when an expense or an image does not exist.
var ErrNotFound = errors.New("not found")

// Type distinguishes regular expenses from money handed between participants.
type Type string

const (
	TypeExpense  Type = "expense"
	TypeTransfer Type = "transfer"
)

// SplitMode tells how the amount of an expense is divided between participants.
type SplitMode string

const (
	// SplitEqual divides the amount equally between the selected participants.
	SplitEqual SplitMode = "equal"
	// SplitShares divides the amount proportionally to a number of parts.
	SplitShares SplitMode = "shares"
	// SplitPercent divides the amount by percentages summing to 100.
	SplitPercent SplitMode = "percent"
	// SplitAmounts assigns an exact amount to each participant.
	SplitAmounts SplitMode = "amounts"
)

// PaymentMethod is how an expense was paid (optional).
type PaymentMethod string

const (
	PaymentNone         PaymentMethod = ""
	PaymentCard         PaymentMethod = "card"
	PaymentCash         PaymentMethod = "cash"
	PaymentApplePay     PaymentMethod = "apple_pay"
	PaymentGooglePay    PaymentMethod = "google_pay"
	PaymentBankTransfer PaymentMethod = "bank_transfer"
	PaymentMobileApp    PaymentMethod = "mobile_app"
	PaymentOther        PaymentMethod = "other"
)

// paymentMethods lists the accepted payment methods.
var paymentMethods = map[PaymentMethod]bool{
	PaymentNone: true, PaymentCard: true, PaymentCash: true, PaymentApplePay: true, PaymentGooglePay: true,
	PaymentBankTransfer: true, PaymentMobileApp: true, PaymentOther: true,
}

// ValidPaymentMethod reports whether a payment method is known.
func ValidPaymentMethod(m PaymentMethod) bool {
	return paymentMethods[m]
}

// Expense is a payment made by one participant for some participants.
type Expense struct {
	ID     uuid.UUID `json:"id"`
	TripID uuid.UUID `json:"tripId"`
	Type   Type      `json:"type"`
	Title  string    `json:"title"`
	Notes  string    `json:"notes"`
	// Brand is the key of the merchant (built-in like "airbnb", or custom), shown with its logo.
	Brand string `json:"brand"`
	// Date keeps the offset it was entered with, so the local time of the
	// expense stays what it was on the spot. It is a date alone
	// ("2006-01-02") when the time of the expense is unknown.
	Date   string    `json:"date"`
	PaidBy uuid.UUID `json:"paidBy"`
	// PaymentMethod is how it was paid: card, cash, Apple Pay... (empty when not said).
	PaymentMethod PaymentMethod `json:"paymentMethod"`

	// Currency and Amount are what was actually paid.
	Currency string  `json:"currency"`
	Amount   float64 `json:"amount"`
	// AltCurrency and AltAmount are the same expense in a second currency.
	AltCurrency string  `json:"altCurrency"`
	AltAmount   float64 `json:"altAmount"`
	// Rate is the value of 1 Currency in AltCurrency.
	Rate       float64      `json:"rate"`
	RateSource rates.Source `json:"rateSource"`
	RateDate   string       `json:"rateDate"`

	// BaseAmount is the amount in the trip currency, used for balances.
	BaseAmount float64 `json:"baseAmount"`
	BaseRate   float64 `json:"baseRate"`

	SplitMode SplitMode `json:"splitMode"`
	// Personal is set on an expense paid by its only beneficiary: it is
	// visible to that participant only and left out of the shared figures.
	Personal bool    `json:"personal"`
	Shares   []Share `json:"shares"`
	// CategoryIDs holds the category of the expense: one at most, the whole
	// amount counts in it.
	CategoryIDs []uuid.UUID `json:"categoryIds"`
	// TagIDs are the tags of the trip the expense has (a city, an
	// occasion): it counts in full in each of them.
	TagIDs    []uuid.UUID `json:"tagIds"`
	Images    []Image   `json:"images"`
	CreatedAt time.Time `json:"createdAt"`
	UpdatedAt time.Time `json:"updatedAt"`
}

// Share is the part of an expense owed by a participant.
type Share struct {
	ParticipantID uuid.UUID `json:"participantId"`
	// Value is what was entered for the split mode (1, parts, percent or amount).
	Value float64 `json:"value"`
	// Owed is the resulting amount, in the expense currency.
	Owed float64 `json:"owed"`
}

// AttachmentKind labels an attachment (optional).
type AttachmentKind string

const (
	AttachmentNone    AttachmentKind = ""
	AttachmentReceipt AttachmentKind = "receipt"
	AttachmentTicket  AttachmentKind = "ticket"
	AttachmentPhoto   AttachmentKind = "photo"
	AttachmentOther   AttachmentKind = "other"
)

// ValidAttachmentKind reports whether a label is known.
func ValidAttachmentKind(k AttachmentKind) bool {
	switch k {
	case AttachmentNone, AttachmentReceipt, AttachmentTicket, AttachmentPhoto, AttachmentOther:
		return true
	}
	return false
}

// Image is a file attached to an expense: a picture (receipt, photo...) or a
// PDF document (ticket, booking...).
type Image struct {
	ID          uuid.UUID      `json:"id"`
	ExpenseID   uuid.UUID      `json:"expenseId"`
	Filename    string         `json:"filename"`
	ContentType string         `json:"contentType"`
	Size        int64          `json:"size"`
	Kind        AttachmentKind `json:"kind"`
	CreatedAt   time.Time      `json:"createdAt"`
}

// ShareInput is a participant and the value entered for the split mode.
type ShareInput struct {
	ParticipantID uuid.UUID `json:"participantId"`
	Value         float64   `json:"value"`
}

// Input is the editable part of an expense.
//
// At least one of Amount and AltAmount is required. With both, the rate is
// derived from them; with one, the other is converted at the rate of the date.
type Input struct {
	Type  Type   `json:"type"`
	Title string `json:"title"`
	Notes string `json:"notes"`
	// Brand is the key of the merchant (built-in like "airbnb", or custom), shown with its logo.
	Brand         string        `json:"brand"`
	Date          string        `json:"date"`
	PaidBy        uuid.UUID     `json:"paidBy"`
	PaymentMethod PaymentMethod `json:"paymentMethod"`
	Currency      string        `json:"currency"`
	Amount        *float64      `json:"amount"`
	AltCurrency   string        `json:"altCurrency"`
	AltAmount     *float64      `json:"altAmount"`
	SplitMode     SplitMode     `json:"splitMode"`
	Shares        []ShareInput  `json:"shares"`
	CategoryIDs   []uuid.UUID   `json:"categoryIds"`
	TagIDs        []uuid.UUID   `json:"tagIds"`
}

// RateProvider resolves exchange rates.
type RateProvider interface {
	Get(ctx context.Context, base, quote string, at time.Time) (rates.Rate, error)
}

// Build validates an input against its trip and turns it into an expense,
// resolving the converted amounts and the split.
func Build(ctx context.Context, in Input, t trip.Trip, rp RateProvider) (Expense, error) {
	in.Title = strings.TrimSpace(in.Title)
	in.Notes = strings.TrimSpace(in.Notes)
	in.Brand = strings.TrimSpace(in.Brand)
	in.Currency = money.Normalize(in.Currency)
	in.AltCurrency = money.Normalize(in.AltCurrency)
	if in.Type == "" {
		in.Type = TypeExpense
	}
	if in.SplitMode == "" {
		in.SplitMode = SplitEqual
	}

	if in.Type != TypeExpense && in.Type != TypeTransfer {
		return Expense{}, fmt.Errorf("unknown type %q", in.Type)
	}
	if in.Title == "" {
		return Expense{}, errors.New("title is required")
	}
	if !paymentMethods[in.PaymentMethod] {
		return Expense{}, fmt.Errorf("unknown payment method %q", in.PaymentMethod)
	}
	date, at, err := ParseDate(in.Date, time.Now())
	if err != nil {
		return Expense{}, err
	}
	if in.Currency == "" {
		in.Currency = t.Currency
	}
	if !money.Valid(in.Currency) || (in.AltCurrency != "" && !money.Valid(in.AltCurrency)) {
		return Expense{}, errors.New("currencies must be ISO 4217 codes")
	}

	members := map[uuid.UUID]bool{}
	for _, p := range t.Participants {
		members[p.ID] = true
	}
	if !members[in.PaidBy] {
		return Expense{}, errors.New("paidBy must be a participant of the trip")
	}
	for _, s := range in.Shares {
		if !members[s.ParticipantID] {
			return Expense{}, errors.New("shares must reference participants of the trip")
		}
	}
	known := map[uuid.UUID]bool{}
	for _, c := range t.Categories {
		known[c.ID] = true
	}
	categoryIDs := []uuid.UUID{}
	seen := map[uuid.UUID]bool{}
	for _, id := range in.CategoryIDs {
		if !known[id] {
			return Expense{}, errors.New("categoryIds must reference categories of the trip")
		}
		if !seen[id] {
			seen[id] = true
			categoryIDs = append(categoryIDs, id)
		}
	}
	if len(categoryIDs) > 1 {
		return Expense{}, errors.New("an expense has one category at most")
	}
	tags := map[uuid.UUID]bool{}
	for _, tag := range t.Tags {
		tags[tag.ID] = true
	}
	tagIDs := []uuid.UUID{}
	for _, id := range in.TagIDs {
		if !tags[id] {
			return Expense{}, errors.New("tagIds must reference tags of the trip")
		}
		if !seen[id] {
			seen[id] = true
			tagIDs = append(tagIDs, id)
		}
	}

	e := Expense{
		TripID:        t.ID,
		Type:          in.Type,
		Title:         in.Title,
		Notes:         in.Notes,
		Brand:         in.Brand,
		Date:          date,
		PaidBy:        in.PaidBy,
		PaymentMethod: in.PaymentMethod,
		Currency:      in.Currency,
		SplitMode:     in.SplitMode,
		CategoryIDs:   categoryIDs,
		TagIDs:        tagIDs,
		Images:        []Image{},
	}

	if err := resolveAmounts(ctx, &e, in, t, at, rp); err != nil {
		return Expense{}, err
	}

	e.Shares, err = ComputeShares(in.SplitMode, e.Amount, e.Currency, in.Shares)
	if err != nil {
		return Expense{}, err
	}
	e.Personal = e.Type == TypeExpense && len(e.Shares) == 1 && e.Shares[0].ParticipantID == e.PaidBy
	return e, nil
}

// ParseDate accepts an RFC 3339 date-time, or a date alone when the time of
// the expense is unknown. It returns the date as stored and the moment used to
// look up exchange rates: the date at noon, or now for a date-only expense of today.
func ParseDate(value string, now time.Time) (string, time.Time, error) {
	if at, err := time.Parse(time.RFC3339, value); err == nil {
		return at.Format(time.RFC3339), at, nil
	}
	day, err := time.Parse(time.DateOnly, value)
	if err != nil {
		return "", time.Time{}, errors.New("date must be an RFC 3339 date-time with offset, or a YYYY-MM-DD date")
	}
	if day.Format(time.DateOnly) == now.Format(time.DateOnly) {
		return value, now, nil
	}
	return value, day.Add(12 * time.Hour), nil
}

// resolveAmounts fills the amounts of both currencies, the rate between them
// and the amount in the trip currency.
func resolveAmounts(ctx context.Context, e *Expense, in Input, t trip.Trip, at time.Time, rp RateProvider) error {
	// An empty second currency means none: the expense is shown in its own
	// currency only (and still converted to the trip currency for balances).
	alt := in.AltCurrency
	if alt == in.Currency {
		alt = ""
	}

	has := func(v *float64) bool { return v != nil && *v != 0 }
	for _, v := range []*float64{in.Amount, in.AltAmount} {
		if v != nil && *v < 0 {
			return errors.New("amounts must be positive")
		}
		if v != nil && *v > money.MaxAmount {
			return money.ErrTooLarge
		}
	}

	switch {
	case alt == "" || (has(in.Amount) && has(in.AltAmount)):
		if !has(in.Amount) {
			return errors.New("amount is required")
		}
		e.Amount = money.Round(*in.Amount, in.Currency)
		if alt != "" {
			e.AltCurrency = alt
			e.AltAmount = money.Round(*in.AltAmount, alt)
			e.Rate = e.AltAmount / e.Amount
			e.RateSource = rates.SourceManual
			e.RateDate = at.Format(time.DateOnly)
		}
	case has(in.Amount):
		r, err := rp.Get(ctx, in.Currency, alt, at)
		if err != nil {
			return err
		}
		e.Amount = money.Round(*in.Amount, in.Currency)
		e.AltCurrency = alt
		e.AltAmount = money.Round(e.Amount*r.Rate, alt)
		e.Rate, e.RateSource, e.RateDate = r.Rate, r.Source, r.Date
	case has(in.AltAmount):
		r, err := rp.Get(ctx, in.Currency, alt, at)
		if err != nil {
			return err
		}
		e.AltCurrency = alt
		e.AltAmount = money.Round(*in.AltAmount, alt)
		e.Amount = money.Round(e.AltAmount/r.Rate, in.Currency)
		e.Rate, e.RateSource, e.RateDate = r.Rate, r.Source, r.Date
	default:
		return errors.New("amount or altAmount is required")
	}

	if e.Amount <= 0 {
		return errors.New("amount must be greater than zero")
	}

	switch t.Currency {
	case e.Currency:
		e.BaseAmount, e.BaseRate = e.Amount, 1
	case e.AltCurrency:
		e.BaseAmount, e.BaseRate = e.AltAmount, e.Rate
	default:
		r, err := rp.Get(ctx, e.Currency, t.Currency, at)
		if err != nil {
			return err
		}
		e.BaseAmount, e.BaseRate = money.Round(e.Amount*r.Rate, t.Currency), r.Rate
	}
	return nil
}
