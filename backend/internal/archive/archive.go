// Package archive saves a whole trip to a file, and describes a trip to
// create back: from Sapik's own backups (a zip holding sapik.json and,
// optionally, the attachments) or from a shared Tricount.
package archive

import (
	"archive/zip"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"path"
	"strings"
	"time"

	"github.com/Zapharaos/sapik-backend/internal/expense"
	"github.com/Zapharaos/sapik-backend/internal/money"
	"github.com/Zapharaos/sapik-backend/internal/rates"
	"github.com/Zapharaos/sapik-backend/internal/trip"
	"github.com/google/uuid"
)

const (
	// Version is the version of the backup format written.
	Version = 1
	// ManifestName is the file of a backup holding the trip and its expenses.
	ManifestName = "sapik.json"
	// maxManifest bounds the size of sapik.json when reading a backup.
	maxManifest = 50 << 20
)

// Archive is a trip and its expenses, independent of any database: what a
// backup holds, and what an import creates. Participants and categories are
// referenced by Ref, unique within the archive.
type Archive struct {
	App        string    `json:"app"`
	Version    int       `json:"version"`
	ExportedAt time.Time `json:"exportedAt"`
	Trip       Trip      `json:"trip"`
	Expenses   []Expense `json:"expenses"`
}

// Trip holds the settings, participants and categories of a trip.
type Trip struct {
	Name         string        `json:"name"`
	Description  string        `json:"description"`
	Emoji        string        `json:"emoji"`
	Currency     string        `json:"currency"`
	AltCurrency  string        `json:"altCurrency"`
	StartDate    string        `json:"startDate"`
	EndDate      string        `json:"endDate"`
	Participants []Participant `json:"participants"`
	Categories   []Category    `json:"categories"`
	Tags         []Tag         `json:"tags,omitempty"`
	// Me is the ref of the participant who made the backup (empty when none):
	// whoever imports it becomes that participant.
	Me string `json:"me,omitempty"`
}

type Participant struct {
	Ref   string `json:"ref"`
	Name  string `json:"name"`
	Color string `json:"color"`
}

type Tag struct {
	Ref   string `json:"ref"`
	Name  string `json:"name"`
	Icon  string `json:"icon,omitempty"`
	Color string `json:"color,omitempty"`
}

type Category struct {
	Ref   string `json:"ref"`
	Name  string `json:"name"`
	Icon  string `json:"icon"`
	Color string `json:"color"`
}

// Expense is an expense with its amounts as they were saved, so that
// restoring it keeps its rate; the owed parts are computed again.
type Expense struct {
	Type          expense.Type          `json:"type"`
	Title         string                `json:"title"`
	Notes         string                `json:"notes"`
	Brand         string                `json:"brand"`
	Date          string                `json:"date"`
	PaidBy        string                `json:"paidBy"`
	PaymentMethod expense.PaymentMethod `json:"paymentMethod"`
	Currency      string                `json:"currency"`
	Amount        float64               `json:"amount"`
	AltCurrency   string                `json:"altCurrency"`
	AltAmount     float64               `json:"altAmount"`
	Rate          float64               `json:"rate"`
	RateSource    rates.Source          `json:"rateSource"`
	RateDate      string                `json:"rateDate"`
	// BaseAmount is only read when neither currency is the trip's.
	BaseAmount  float64           `json:"baseAmount"`
	SplitMode   expense.SplitMode `json:"splitMode"`
	Shares      []Share           `json:"shares"`
	Categories  []string          `json:"categories"`
	// Tags are refs of tags of the trip.
	Tags        []string          `json:"tags,omitempty"`
	Attachments []Attachment      `json:"attachments"`
}

type Share struct {
	Participant string  `json:"participant"`
	Value       float64 `json:"value"`
}

// Attachment is a file of an expense. File is its path in the backup, or its
// URL for a Tricount; it is empty when the backup was made without files.
type Attachment struct {
	File     string                 `json:"file,omitempty"`
	Filename string                 `json:"filename"`
	Kind     expense.AttachmentKind `json:"kind"`
}

// FromTrip describes a trip and its expenses. With withFiles, every attachment
// points to its file in the backup (see Write).
func FromTrip(t trip.Trip, expenses []expense.Expense, withFiles bool) Archive {
	a := Archive{App: "sapik", Version: Version, ExportedAt: time.Now().UTC(), Trip: Trip{
		Name: t.Name, Description: t.Description, Emoji: t.Emoji, Currency: t.Currency, AltCurrency: t.AltCurrency,
		StartDate: t.StartDate, EndDate: t.EndDate, Participants: []Participant{}, Categories: []Category{},
	}, Expenses: []Expense{}}
	for _, p := range t.Participants {
		a.Trip.Participants = append(a.Trip.Participants, Participant{Ref: p.ID.String(), Name: p.Name, Color: p.Color})
	}
	for _, c := range t.Categories {
		a.Trip.Categories = append(a.Trip.Categories, Category{Ref: c.ID.String(), Name: c.Name, Icon: c.Icon, Color: c.Color})
	}
	for _, tag := range t.Tags {
		a.Trip.Tags = append(a.Trip.Tags, Tag{Ref: tag.ID.String(), Name: tag.Name, Icon: tag.Icon, Color: tag.Color})
	}
	// Oldest first, so that a restored trip lists them in the same order.
	for i := len(expenses) - 1; i >= 0; i-- {
		e := expenses[i]
		x := Expense{
			Type: e.Type, Title: e.Title, Notes: e.Notes, Brand: e.Brand, Date: e.Date, PaidBy: e.PaidBy.String(),
			PaymentMethod: e.PaymentMethod, Currency: e.Currency, Amount: e.Amount, AltCurrency: e.AltCurrency,
			AltAmount: e.AltAmount, Rate: e.Rate, RateSource: e.RateSource, RateDate: e.RateDate, BaseAmount: e.BaseAmount,
			SplitMode: e.SplitMode, Shares: []Share{}, Categories: []string{}, Attachments: []Attachment{},
		}
		for _, s := range e.Shares {
			x.Shares = append(x.Shares, Share{Participant: s.ParticipantID.String(), Value: s.Value})
		}
		for _, id := range e.CategoryIDs {
			x.Categories = append(x.Categories, id.String())
		}
		for _, id := range e.TagIDs {
			x.Tags = append(x.Tags, id.String())
		}
		for _, img := range e.Images {
			att := Attachment{Filename: img.Filename, Kind: img.Kind}
			if withFiles {
				att.File = filePath(img.ID)
			}
			x.Attachments = append(x.Attachments, att)
		}
		a.Expenses = append(a.Expenses, x)
	}
	return a
}

func filePath(id uuid.UUID) string {
	return "files/" + id.String()
}

// Write writes a backup: sapik.json, and the attachments it points to, read
// with open.
func Write(w io.Writer, a Archive, open func(id uuid.UUID) (io.ReadCloser, error)) error {
	zw := zip.NewWriter(w)
	manifest, err := zw.Create(ManifestName)
	if err != nil {
		return err
	}
	enc := json.NewEncoder(manifest)
	enc.SetIndent("", "  ")
	if err := enc.Encode(a); err != nil {
		return err
	}

	for _, e := range a.Expenses {
		for _, att := range e.Attachments {
			if att.File == "" {
				continue
			}
			id, err := uuid.Parse(path.Base(att.File))
			if err != nil {
				return err
			}
			if err := copyFile(zw, att.File, id, open); err != nil {
				return err
			}
		}
	}
	return zw.Close()
}

func copyFile(zw *zip.Writer, name string, id uuid.UUID, open func(uuid.UUID) (io.ReadCloser, error)) error {
	src, err := open(id)
	if err != nil {
		return fmt.Errorf("attachment %s: %w", id, err)
	}
	defer src.Close()
	// Pictures and PDFs are already compressed.
	dst, err := zw.CreateHeader(&zip.FileHeader{Name: name, Method: zip.Store, Modified: time.Now()})
	if err != nil {
		return err
	}
	_, err = io.Copy(dst, src)
	return err
}

// ErrNotBackup is returned when a file is not a Sapik backup.
var ErrNotBackup = errors.New("this file is not a Sapik backup")

// Read reads a backup. Its attachments are then opened by their File, at most
// maxFile bytes each.
func Read(r io.ReaderAt, size int64, maxFile int64) (Archive, func(name string) (io.ReadCloser, error), error) {
	zr, err := zip.NewReader(r, size)
	if err != nil {
		return Archive{}, nil, ErrNotBackup
	}
	f, err := zr.Open(ManifestName)
	if err != nil {
		return Archive{}, nil, ErrNotBackup
	}
	defer f.Close()
	var a Archive
	if err := json.NewDecoder(io.LimitReader(f, maxManifest)).Decode(&a); err != nil || a.App != "sapik" {
		return Archive{}, nil, ErrNotBackup
	}
	if a.Version > Version {
		return Archive{}, nil, errors.New("this backup comes from a newer version of Sapik")
	}

	open := func(name string) (io.ReadCloser, error) {
		file, err := zr.Open(name)
		if err != nil {
			return nil, err
		}
		if info, err := file.Stat(); err == nil && info.Size() > maxFile {
			file.Close()
			return nil, fmt.Errorf("larger than %d MB", maxFile>>20)
		}
		return limitedFile{file, io.LimitReader(file, maxFile)}, nil
	}
	return a, open, nil
}

type limitedFile struct {
	fs.File
	r io.Reader
}

func (f limitedFile) Read(p []byte) (int, error) { return f.r.Read(p) }

// TripInput returns the settings of the trip to create, checked.
func (a Archive) TripInput() (trip.Input, []trip.ParticipantInput, []trip.CategoryInput, error) {
	in := trip.Input{Name: a.Trip.Name, Description: a.Trip.Description, Emoji: a.Trip.Emoji, Currency: a.Trip.Currency,
		AltCurrency: a.Trip.AltCurrency, StartDate: a.Trip.StartDate, EndDate: a.Trip.EndDate}
	in.Normalize()
	if err := in.Validate(); err != nil {
		return trip.Input{}, nil, nil, err
	}
	participants := []trip.ParticipantInput{}
	refs := map[string]bool{}
	for _, p := range a.Trip.Participants {
		if strings.TrimSpace(p.Name) == "" || p.Ref == "" || refs[p.Ref] {
			return trip.Input{}, nil, nil, errors.New("participants need a name and a unique ref")
		}
		refs[p.Ref] = true
		participants = append(participants, trip.ParticipantInput{Name: p.Name, Color: p.Color})
	}
	categories := []trip.CategoryInput{}
	refs = map[string]bool{}
	for _, c := range a.Trip.Categories {
		if strings.TrimSpace(c.Name) == "" || c.Ref == "" || refs[c.Ref] {
			return trip.Input{}, nil, nil, errors.New("categories need a name and a unique ref")
		}
		refs[c.Ref] = true
		categories = append(categories, trip.CategoryInput{Name: c.Name, Icon: c.Icon, Color: c.Color})
	}
	return in, participants, categories, nil
}

// TagInputs returns the tags of the trip to create: those of the archive, and
// for older backups whose expenses have several categories, one per category
// that is not the first of an expense (it becomes a tag of the same name).
func (a Archive) TagInputs() []trip.TagInput {
	tags := []trip.TagInput{}
	seen := map[string]bool{}
	add := func(name, icon, color string) {
		in := trip.TagInput{Name: name, Icon: icon, Color: color}
		in.Normalize()
		if in.Validate() != nil || seen[strings.ToLower(in.Name)] {
			return
		}
		seen[strings.ToLower(in.Name)] = true
		tags = append(tags, in)
	}
	for _, tag := range a.Trip.Tags {
		add(tag.Name, tag.Icon, tag.Color)
	}
	categories := map[string]Category{}
	for _, c := range a.Trip.Categories {
		categories[c.Ref] = c
	}
	for _, x := range a.Expenses {
		for i, ref := range x.Categories {
			if c := categories[ref]; i > 0 && ref != x.Categories[0] {
				add(c.Name, c.Icon, c.Color)
			}
		}
	}
	return tags
}

// TagRefs maps the refs of the archive's tags to the tags of the trip created
// from it, by name; "category:<ref>" maps a category to the tag it became.
func (a Archive) TagRefs(t trip.Trip) map[string]uuid.UUID {
	byName := map[string]uuid.UUID{}
	for _, tag := range t.Tags {
		byName[strings.ToLower(tag.Name)] = tag.ID
	}
	find := func(name string) (uuid.UUID, bool) {
		in := trip.TagInput{Name: name}
		in.Normalize()
		id, ok := byName[strings.ToLower(in.Name)]
		return id, ok
	}
	refs := map[string]uuid.UUID{}
	for _, tag := range a.Trip.Tags {
		if id, ok := find(tag.Name); ok {
			refs[tag.Ref] = id
		}
	}
	for _, c := range a.Trip.Categories {
		if id, ok := find(c.Name); ok {
			refs["category:"+c.Ref] = id
		}
	}
	return refs
}

// MeIn returns the participant of a trip created from the archive that made the backup.
func (a Archive) MeIn(participants map[string]uuid.UUID) (uuid.UUID, bool) {
	id, ok := participants[a.Trip.Me]
	return id, ok && a.Trip.Me != ""
}

// Refs maps the refs of an archive to the participants and categories of the
// trip created from it (created in the same order).
func (a Archive) Refs(t trip.Trip) (participants, categories map[string]uuid.UUID) {
	participants, categories = map[string]uuid.UUID{}, map[string]uuid.UUID{}
	for i, p := range a.Trip.Participants {
		if i < len(t.Participants) {
			participants[p.Ref] = t.Participants[i].ID
		}
	}
	for i, c := range a.Trip.Categories {
		if i < len(t.Categories) {
			categories[c.Ref] = t.Categories[i].ID
		}
	}
	return participants, categories
}

// Build checks an archived expense and turns it into an expense of the trip
// created from the archive.
func (x Expense) Build(t trip.Trip, participants, categories, tags map[string]uuid.UUID) (expense.Expense, error) {
	if x.Type == "" {
		x.Type = expense.TypeExpense
	}
	if x.Type != expense.TypeExpense && x.Type != expense.TypeTransfer {
		return expense.Expense{}, fmt.Errorf("unknown type %q", x.Type)
	}
	title := strings.TrimSpace(x.Title)
	if title == "" {
		return expense.Expense{}, errors.New("title is required")
	}
	date, _, err := expense.ParseDate(x.Date, time.Now())
	if err != nil {
		return expense.Expense{}, err
	}
	paidBy, ok := participants[x.PaidBy]
	if !ok {
		return expense.Expense{}, errors.New("paidBy is not a participant")
	}
	if !expense.ValidPaymentMethod(x.PaymentMethod) {
		x.PaymentMethod = expense.PaymentNone
	}

	e := expense.Expense{
		TripID: t.ID, Type: x.Type, Title: title, Notes: strings.TrimSpace(x.Notes), Brand: strings.TrimSpace(x.Brand),
		Date: date, PaidBy: paidBy, PaymentMethod: x.PaymentMethod, Currency: money.Normalize(x.Currency),
		SplitMode: x.SplitMode, CategoryIDs: []uuid.UUID{}, TagIDs: []uuid.UUID{}, Images: []expense.Image{},
	}
	if e.SplitMode == "" {
		e.SplitMode = expense.SplitEqual
	}
	if !money.Valid(e.Currency) || x.Amount <= 0 {
		return expense.Expense{}, errors.New("amount and currency are required")
	}
	if max(x.Amount, x.AltAmount, x.BaseAmount) > money.MaxAmount {
		return expense.Expense{}, money.ErrTooLarge
	}
	e.Amount = money.Round(x.Amount, e.Currency)

	if alt := money.Normalize(x.AltCurrency); alt != "" && alt != e.Currency {
		if !money.Valid(alt) || x.AltAmount <= 0 {
			return expense.Expense{}, errors.New("altAmount and altCurrency must be valid")
		}
		e.AltCurrency, e.AltAmount = alt, money.Round(x.AltAmount, alt)
		e.Rate, e.RateSource, e.RateDate = x.Rate, x.RateSource, x.RateDate
		if e.Rate <= 0 {
			e.Rate = e.AltAmount / e.Amount
		}
		switch e.RateSource {
		case rates.SourceLive, rates.SourceHourly, rates.SourceDaily, rates.SourceManual:
		default:
			e.RateSource = rates.SourceManual
		}
	}

	switch t.Currency {
	case e.Currency:
		e.BaseAmount, e.BaseRate = e.Amount, 1
	case e.AltCurrency:
		e.BaseAmount, e.BaseRate = e.AltAmount, e.Rate
	default:
		if x.BaseAmount <= 0 {
			return expense.Expense{}, fmt.Errorf("no amount in %s", t.Currency)
		}
		e.BaseAmount = money.Round(x.BaseAmount, t.Currency)
		e.BaseRate = e.BaseAmount / e.Amount
	}

	inputs := make([]expense.ShareInput, 0, len(x.Shares))
	for _, s := range x.Shares {
		id, ok := participants[s.Participant]
		if !ok {
			return expense.Expense{}, errors.New("a share is not for a participant")
		}
		inputs = append(inputs, expense.ShareInput{ParticipantID: id, Value: s.Value})
	}
	if e.Shares, err = expense.ComputeShares(e.SplitMode, e.Amount, e.Currency, inputs); err != nil {
		return expense.Expense{}, err
	}
	e.Personal = e.Type == expense.TypeExpense && len(e.Shares) == 1 && e.Shares[0].ParticipantID == e.PaidBy

	// Older backups may give several categories: the first one stays, the
	// others are the tags they became (see TagInputs).
	seen := map[uuid.UUID]bool{}
	addTag := func(id uuid.UUID, ok bool) {
		if ok && !seen[id] {
			seen[id] = true
			e.TagIDs = append(e.TagIDs, id)
		}
	}
	for _, ref := range x.Tags {
		id, ok := tags[ref]
		addTag(id, ok)
	}
	for _, ref := range x.Categories {
		id, ok := categories[ref]
		switch {
		case !ok:
		case len(e.CategoryIDs) == 0:
			e.CategoryIDs = append(e.CategoryIDs, id)
		case id != e.CategoryIDs[0]:
			tagID, ok := tags["category:"+ref]
			addTag(tagID, ok)
		}
	}
	return e, nil
}
