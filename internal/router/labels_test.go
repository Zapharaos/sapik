package router

import (
	"context"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	"github.com/Zapharaos/sapik-backend/internal/auth"
	"github.com/Zapharaos/sapik-backend/internal/database"
	"github.com/Zapharaos/sapik-backend/internal/handlers"
	"github.com/Zapharaos/sapik-backend/internal/trip"
	"github.com/google/uuid"
	"github.com/spf13/viper"
)

// Categories and tags are copied from another trip the user can see, with
// their icon and color; the names the trip already has are skipped.
func TestImportLabels(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	viper.Set("storage.uploads", filepath.Join(dir, "uploads"))
	viper.Set("brands.cache_dir", filepath.Join(dir, "brands"))
	db, err := database.Open(filepath.Join(dir, "sapik.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	store := auth.NewStore(db, time.Hour)
	h, err := handlers.NewHandler(db)
	if err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(New(h).Router)
	defer server.Close()

	signup := func(email string) *client {
		invite, err := store.CreateInvite(ctx, nil, "", false, time.Hour)
		if err != nil {
			t.Fatal(err)
		}
		c := newClient(t, server.URL)
		c.expect(201, "POST", "/api/v1/auth/signup", auth.SignupInput{Token: invite.Token, Email: email, Name: email, Password: "correct horse"}, nil)
		return c
	}
	ana, carl := signup("ana@example.com"), signup("carl@example.com")

	var japan, iceland, carls trip.Trip
	ana.expect(201, "POST", "/api/v1/trips", trip.Input{Name: "Japan", Currency: "JPY", Participants: []string{"Ana"}}, &japan)
	ana.expect(201, "POST", "/api/v1/trips", trip.Input{Name: "Iceland", Currency: "ISK", Participants: []string{"Ana"}}, &iceland)
	carl.expect(201, "POST", "/api/v1/trips", trip.Input{Name: "Carl's", Currency: "EUR", Participants: []string{"Carl"}}, &carls)
	japanURL, icelandURL := "/api/v1/trips/"+japan.ID.String(), "/api/v1/trips/"+iceland.ID.String()

	var onsen, restaurant trip.Category
	ana.expect(201, "POST", japanURL+"/categories", trip.CategoryInput{Name: "Onsen", Icon: "♨️", Color: "#f97316"}, &onsen)
	var tokyo trip.Tag
	ana.expect(201, "POST", japanURL+"/tags", trip.TagInput{Name: "Tokyo", Icon: "🗼", Color: "#ec4899"}, &tokyo)
	ana.expect(201, "POST", japanURL+"/tags", trip.TagInput{Name: "Kyoto"}, nil)
	restaurant = japan.Categories[0]
	var icelandTag trip.Tag
	ana.expect(201, "POST", icelandURL+"/tags", trip.TagInput{Name: "tokyo"}, &icelandTag)

	// Onsen is copied; Iceland already has Restaurant, and Tokyo as "tokyo".
	var res handlers.ImportLabelsResult
	ana.expect(200, "POST", icelandURL+"/labels/import", handlers.ImportLabelsInput{SourceTripID: japan.ID,
		CategoryIDs: []uuid.UUID{onsen.ID, restaurant.ID}, TagIDs: []uuid.UUID{tokyo.ID}}, &res)
	if res.Categories != 1 || res.Tags != 0 || res.Skipped != 2 {
		t.Fatalf("result: %+v", res)
	}
	var got trip.Trip
	ana.expect(200, "GET", icelandURL, nil, &got)
	last := got.Categories[len(got.Categories)-1]
	if last.Name != "Onsen" || last.Icon != "♨️" || last.Color != "#f97316" || len(got.Tags) != 1 {
		t.Fatalf("Iceland after import: %+v %+v", last, got.Tags)
	}

	// A tag keeps its icon and color.
	ana.expect(204, "DELETE", icelandURL+"/tags/"+icelandTag.ID.String(), nil, nil)
	ana.expect(200, "POST", icelandURL+"/labels/import", handlers.ImportLabelsInput{SourceTripID: japan.ID, TagIDs: []uuid.UUID{tokyo.ID}}, &res)
	ana.expect(200, "GET", icelandURL, nil, &got)
	if res.Tags != 1 || len(got.Tags) != 1 || got.Tags[0].Icon != "🗼" || got.Tags[0].Color != "#ec4899" {
		t.Fatalf("tag import: %+v %+v", res, got.Tags)
	}

	// Not from a trip out of reach, nor into a trip one does not own.
	ana.expect(404, "POST", icelandURL+"/labels/import", handlers.ImportLabelsInput{SourceTripID: carls.ID}, nil)
	carl.expect(404, "POST", icelandURL+"/labels/import", handlers.ImportLabelsInput{SourceTripID: carls.ID}, nil)
}
