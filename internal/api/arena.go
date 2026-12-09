package api

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/coder/websocket"

	"github.com/ThiVasconcelos/rakuzan_league/internal/arena"
)

// Gnar Fu's socket (docs/arena.md, Architecture): one WebSocket per
// client at GET /api/arena/ws, the session cookie as identity, the Origin
// checked against the public URL. A signed-in user with a linked player
// gets a seat; one without may only watch. The hub does the rest.

const (
	arenaReadLimit = 64 << 10 // bytes per message: an input is a few dozen, the WebRTC answer (an SDP) a few thousand
	arenaWriteWait = 5 * time.Second
)

func (s *server) arenaRoutes(mux *http.ServeMux) {
	if s.arena == nil {
		return
	}
	mux.HandleFunc("GET /api/arena/ws", s.arenaSocket)
}

func (s *server) arenaSocket(w http.ResponseWriter, r *http.Request) {
	u, ok := s.signedIn(w, r)
	if !ok {
		return
	}
	seat := arena.Seat{}
	// The linked player or the guest seat (docs/tavern.md, Access).
	if player, _, err := s.accounts.TavernPlayer(r.Context(), u.ID, u.Name, true); err != nil {
		s.fail(w, "load tavern player", err)
		return
	} else if player != nil {
		// No nickname: the Discord name, as on the ranking (bets.arenaName).
		name := player.Nickname
		if strings.TrimSpace(name) == "" {
			name = u.Name
		}
		seat = arena.Seat{ID: player.ID, Nickname: name}
	}
	var patterns []string
	if host := publicHost(s.publicURL); host != "" {
		patterns = []string{host}
	}
	conn, err := websocket.Accept(w, r, &websocket.AcceptOptions{OriginPatterns: patterns})
	if err != nil {
		s.log.Warn("arena socket refused", "err", err)
		return
	}
	conn.SetReadLimit(arenaReadLimit)
	client := s.arena.Connect(seat)
	ctx, cancel := context.WithCancel(r.Context())
	defer cancel()

	// The writer drains the client's queue; a stalled socket is closed.
	go func() {
		defer cancel()
		for {
			select {
			case <-ctx.Done():
				return
			case <-client.Done(): // kicked: another device took the seat
				return
			case raw := <-client.Out():
				wctx, done := context.WithTimeout(ctx, arenaWriteWait)
				err := conn.Write(wctx, websocket.MessageText, raw)
				done()
				if err != nil {
					return
				}
			}
		}
	}()

	var peer *rtcPeer // the fast lane, once asked for
	defer func() { peer.close() }()
	for {
		_, raw, err := conn.Read(ctx)
		if err != nil {
			break
		}
		var m arena.ClientMsg
		if json.Unmarshal(raw, &m) != nil {
			continue // a bad frame is ignored, not fatal
		}
		if m.Type == "rtc" {
			// Signalling (arena_rtc.go): without an SDP the client asks for
			// the lane and gets the offer; with one, it is the answer.
			switch {
			case s.rtc == nil:
			case m.SDP == "" && peer == nil:
				p, sdp, err := s.rtc.offer(ctx, s.arena, client)
				if err != nil {
					s.log.Warn("arena rtc offer", "err", err)
					continue
				}
				peer = p
				client.Send(arena.RTCMsg{Type: "rtc", SDP: sdp})
			case m.SDP != "" && peer != nil:
				if err := peer.answer(m.SDP); err != nil {
					s.log.Warn("arena rtc answer", "err", err)
				}
			}
			continue
		}
		s.arena.Handle(client, m)
	}
	s.arena.Disconnect(client)
	_ = conn.Close(websocket.StatusNormalClosure, "")
}

// publicHost is the host of PUBLIC_URL, which the socket's Origin must match.
func publicHost(publicURL string) string {
	u, err := url.Parse(publicURL)
	if err != nil {
		return ""
	}
	return u.Host
}
