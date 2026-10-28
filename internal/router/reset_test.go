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
	"github.com/spf13/viper"
)

func TestPasswordReset(t *testing.T) {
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
	first, err := store.CreateInvite(ctx, nil, "", true, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	h, err := handlers.NewHandler(db)
	if err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(New(h).Router)
	defer server.Close()

	admin := newClient(t, server.URL)
	admin.expect(201, "POST", "/api/v1/auth/signup", auth.SignupInput{Token: first.Token, Email: "admin@example.com", Name: "Admin", Password: "correct horse"}, nil)
	var invite auth.Invite
	admin.expect(201, "POST", "/api/v1/admin/invites", nil, &invite)

	// Bea signs up on two devices, then forgets her password.
	bea, beaPhone := newClient(t, server.URL), newClient(t, server.URL)
	var me handlers.MeResponse
	bea.expect(201, "POST", "/api/v1/auth/signup", auth.SignupInput{Token: invite.Token, Email: "bea@example.com", Name: "Bea", Password: "first password"}, &me)
	beaPhone.expect(200, "POST", "/api/v1/auth/login", map[string]string{"email": "bea@example.com", "password": "first password"}, nil)

	// Only an administrator makes a link.
	bea.expect(403, "POST", "/api/v1/admin/users/"+me.User.ID.String()+"/reset", nil, nil)
	var old, reset auth.Reset
	admin.expect(201, "POST", "/api/v1/admin/users/"+me.User.ID.String()+"/reset", nil, &old)
	admin.expect(201, "POST", "/api/v1/admin/users/"+me.User.ID.String()+"/reset", nil, &reset)
	if reset.Token == "" || reset.User.Email != "bea@example.com" {
		t.Fatalf("no link: %+v", reset)
	}
	// A new link replaces the previous one.
	admin.expect(404, "GET", "/api/v1/auth/reset/"+old.Token, nil, nil)

	stranger := newClient(t, server.URL)
	var checked auth.Reset
	stranger.expect(200, "GET", "/api/v1/auth/reset/"+reset.Token, nil, &checked)
	if checked.User.Name != "Bea" || checked.Token != "" {
		t.Fatalf("check: %+v", checked)
	}
	stranger.expect(400, "POST", "/api/v1/auth/reset", handlers.ResetInput{Token: reset.Token, Password: "short"}, nil)
	stranger.expect(200, "POST", "/api/v1/auth/reset", handlers.ResetInput{Token: reset.Token, Password: "new password"}, &me)
	if me.User == nil || me.User.Email != "bea@example.com" {
		t.Fatalf("not signed in after the reset: %+v", me)
	}

	// Used once; her other devices are signed out; the new password works, the old one not.
	stranger.expect(400, "POST", "/api/v1/auth/reset", handlers.ResetInput{Token: reset.Token, Password: "another password"}, nil)
	beaPhone.expect(200, "GET", "/api/v1/auth/me", nil, &me)
	if me.User != nil {
		t.Fatal("the other devices should be signed out")
	}
	beaPhone.expect(401, "POST", "/api/v1/auth/login", map[string]string{"email": "bea@example.com", "password": "first password"}, nil)
	beaPhone.expect(200, "POST", "/api/v1/auth/login", map[string]string{"email": "BEA@example.com", "password": "new password"}, nil)

	// The command line link, for an administrator who forgot.
	link, err := h.PasswordLink(ctx, "Admin@Example.com")
	if err != nil || len(link) < 20 {
		t.Fatalf("command line link: %q %v", link, err)
	}
	if _, err := h.PasswordLink(ctx, "nobody@example.com"); err == nil {
		t.Fatal("no link for an unknown email")
	}
}
