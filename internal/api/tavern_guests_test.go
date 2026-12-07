package api

import (
	"net/http"
	"testing"
)

// TestTavernGuests: the access modes (docs/tavern.md, Access). Nelly is a
// root admin; the fan has no league player. Closed refuses the fan;
// approval seats them once Nelly approves; open seats a newcomer at once.
func TestTavernGuests(t *testing.T) {
	h := newAccountsHarness(t, false, nellyID)
	h.discord.user = map[string]any{"id": "80351110224678914", "username": "fan", "global_name": "Fan", "avatar": nil}
	fan := h.signIn()
	tavern := func(session *http.Cookie) map[string]any {
		t.Helper()
		_, body := h.me(session)
		tv, _ := body["tavern"].(map[string]any)
		return tv
	}

	// Closed: the fan asks and is refused; only a root admin sets the mode.
	if status, body := h.send(http.MethodPost, "/api/tavern/access", "", fan); status != http.StatusConflict || body["error"] != "tavern_closed" {
		t.Fatalf("closed request = %d %v", status, body)
	}
	if status, _ := h.send(http.MethodPut, "/api/admin/tavern/access", `{"mode": "open"}`, fan); status != http.StatusForbidden {
		t.Fatalf("fan sets the mode = %d", status)
	}
	if status, _ := h.send(http.MethodPut, "/api/admin/tavern/access", `{"mode": "sideways"}`, h.nelly); status != http.StatusBadRequest {
		t.Fatalf("bad mode = %d", status)
	}

	// Approval: pending, listed for the admins, then seated with a wallet.
	if status, _ := h.send(http.MethodPut, "/api/admin/tavern/access", `{"mode": "approval"}`, h.nelly); status != http.StatusNoContent {
		t.Fatalf("set approval = %d", status)
	}
	if status, _ := h.send(http.MethodGet, "/api/tavern", "", fan); status != http.StatusForbidden {
		t.Fatalf("table before asking = %d", status)
	}
	if status, body := h.send(http.MethodPost, "/api/tavern/access", "", fan); status != http.StatusOK || body["status"] != "pending" || body["mode"] != "approval" {
		t.Fatalf("approval request = %d %v", status, body)
	}
	if tv := tavern(fan); tv["status"] != "pending" {
		t.Errorf("me.tavern = %v, want pending", tv)
	}
	_, board := h.send(http.MethodGet, "/api/admin/tavern/access", "", h.nelly)
	guests, _ := board["guests"].([]any)
	if board["mode"] != "approval" || len(guests) != 1 || guests[0].(map[string]any)["nickname"] != "Fan" {
		t.Fatalf("admin board = %v", board)
	}
	id := itoa(int64(guests[0].(map[string]any)["playerId"].(float64)))
	if status, _ := h.send(http.MethodPut, "/api/admin/tavern/guests/"+id, `{"approved": true}`, h.nelly); status != http.StatusNoContent {
		t.Fatalf("approve = %d", status)
	}
	status, table := h.send(http.MethodGet, "/api/tavern", "", fan)
	if wallet, _ := table["wallet"].(map[string]any); status != http.StatusOK || wallet["balance"] != 300.0 {
		t.Fatalf("the guest's table = %d %v", status, table)
	}
	if tv := tavern(fan); tv["status"] != "guest" {
		t.Errorf("me.tavern = %v, want guest", tv)
	}
	if status, _ := h.send(http.MethodPut, "/api/admin/tavern/guests/"+id, `{"approved": false}`, h.nelly); status != http.StatusNoContent {
		t.Fatalf("reject = %d", status)
	}
	if status, _ := h.send(http.MethodGet, "/api/tavern", "", fan); status != http.StatusForbidden {
		t.Errorf("rejected guest's table = %d, want 403", status)
	}

	// Open: a newcomer's first table seats them.
	if status, _ := h.send(http.MethodPut, "/api/admin/tavern/access", `{"mode": "open"}`, h.nelly); status != http.StatusNoContent {
		t.Fatalf("set open = %d", status)
	}
	h.discord.user = map[string]any{"id": "80351110224678915", "username": "newbie", "global_name": "Newbie", "avatar": nil}
	newbie := h.signIn()
	if tv := tavern(newbie); tv["mode"] != "open" || tv["status"] != "none" {
		t.Errorf("newbie's me.tavern = %v", tv)
	}
	status, table = h.send(http.MethodGet, "/api/tavern", "", newbie)
	if wallet, _ := table["wallet"].(map[string]any); status != http.StatusOK || wallet["balance"] != 300.0 {
		t.Fatalf("the newcomer's table = %d %v", status, table)
	}
	if tv := tavern(newbie); tv["status"] != "guest" {
		t.Errorf("newbie's me.tavern = %v, want guest", tv)
	}
}
