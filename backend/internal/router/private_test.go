package router

import (
	"testing"

	"github.com/Zapharaos/sapik-backend/internal/handlers"
)

// Once a participant is an account, nobody else reads their personal
// expenses: neither with the link, old or new, nor by unlinking them.
func TestClaimedParticipantStaysPrivate(t *testing.T) {
	s := newSecurityTest(t)
	bea, _ := s.signup("bea@example.com")
	tr, url := s.newTrip()
	bob := tr.Participants[1].ID
	bobURL := url + "/participants/" + bob.String()

	var link handlers.LinkResponse
	s.admin.expect(201, "POST", bobURL+"/link", nil, &link)
	token := map[string]string{"token": link.Token}
	stranger := newClient(t, s.url)
	stranger.expect(200, "POST", "/api/v1/auth/join", token, nil)
	stranger.expect(200, "GET", url+"/expenses", nil, nil)

	bea.expect(200, "POST", "/api/v1/auth/join", token, nil)
	bea.expect(201, "POST", url+"/expenses", paid(bob, 10, "EUR", bob), nil)

	stranger.expect(401, "GET", url+"/expenses", nil, nil)
	stranger.expect(403, "POST", "/api/v1/auth/join", token, nil)
	s.admin.expect(403, "POST", "/api/v1/auth/join", token, nil)
	s.admin.expect(409, "POST", bobURL+"/link", nil, nil)
	s.admin.expect(409, "DELETE", bobURL+"/claim", nil, nil)
	// The account keeps using its link.
	bea.expect(200, "POST", "/api/v1/auth/join", token, nil)

	// It may leave; the old link does not come back to life.
	bea.expect(404, "DELETE", bobURL+"/claim", nil, nil)
	stranger.expect(404, "POST", "/api/v1/auth/join", token, nil)
	s.admin.expect(201, "POST", bobURL+"/link", nil, nil)
}

// The owner still unlinks an account without personal expenses.
func TestOwnerUnlinksAccount(t *testing.T) {
	s := newSecurityTest(t)
	bea, _ := s.signup("bea@example.com")
	tr, url := s.newTrip()
	bobURL := url + "/participants/" + tr.Participants[1].ID.String()
	var link handlers.LinkResponse
	s.admin.expect(201, "POST", bobURL+"/link", nil, &link)
	bea.expect(200, "POST", "/api/v1/auth/join", map[string]string{"token": link.Token}, nil)
	s.admin.expect(200, "DELETE", bobURL+"/claim", nil, nil)
	bea.expect(404, "GET", url, nil, nil)
}
