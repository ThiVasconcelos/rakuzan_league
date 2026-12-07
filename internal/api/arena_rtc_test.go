package api

import (
	"context"
	"encoding/json"
	"log/slog"
	"testing"
	"time"

	"github.com/pion/webrtc/v4"

	"github.com/ThiVasconcelos/rakuzan_league/internal/arena"
	"github.com/ThiVasconcelos/rakuzan_league/internal/bets"
)

type noBank struct{}

func (noBank) Charge(context.Context, []bets.Entrant, time.Time) error { return nil }
func (noBank) Settle(context.Context, []bets.Entrant, int64, map[int64]int, time.Time, time.Time) (int64, error) {
	return 0, nil
}
func (noBank) ArenaRanking(context.Context) ([]bets.ArenaRank, error) { return nil, nil }
func (noBank) Balance(context.Context, int64) (int64, error)          { return 0, nil }

// TestArenaRTC: the fast lane end to end on this machine — the server's
// offer, a browser-like pion client answering, the channel opening, a
// state frame crossing it, and an input coming back to the hub; an input
// with an older seq is dropped.
func TestArenaRTC(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	log := slog.New(slog.DiscardHandler)
	rtc, err := NewArenaRTC(0, "", log) // any free UDP port, the interfaces' own addresses
	if err != nil {
		t.Fatal(err)
	}
	hub := arena.NewHub(ctx, noBank{}, bets.DefaultRules().Arena, 2, log)
	client := hub.Connect(arena.Seat{ID: 1, Nickname: "Koba"})
	if err := hub.Train(client); err != nil {
		t.Fatal(err)
	}

	peer, offer, err := rtc.offer(ctx, hub, client)
	if err != nil {
		t.Fatal(err)
	}
	defer peer.close()

	// The browser's side: a plain pion peer answering the offer.
	pc, err := webrtc.NewPeerConnection(webrtc.Configuration{})
	if err != nil {
		t.Fatal(err)
	}
	defer pc.Close()
	frames := make(chan []byte, 64)
	opened := make(chan *webrtc.DataChannel, 1)
	pc.OnDataChannel(func(dc *webrtc.DataChannel) {
		dc.OnOpen(func() { opened <- dc })
		dc.OnMessage(func(m webrtc.DataChannelMessage) {
			select {
			case frames <- m.Data:
			default:
			}
		})
	})
	if err := pc.SetRemoteDescription(webrtc.SessionDescription{Type: webrtc.SDPTypeOffer, SDP: offer}); err != nil {
		t.Fatal(err)
	}
	answer, err := pc.CreateAnswer(nil)
	if err != nil {
		t.Fatal(err)
	}
	gathered := webrtc.GatheringCompletePromise(pc)
	if err := pc.SetLocalDescription(answer); err != nil {
		t.Fatal(err)
	}
	<-gathered
	if err := peer.answer(pc.LocalDescription().SDP); err != nil {
		t.Fatal(err)
	}

	var dc *webrtc.DataChannel
	select {
	case dc = <-opened:
	case <-time.After(10 * time.Second):
		t.Fatal("the data channel never opened")
	}
	// State frames now take the lane: the training room ticks at 30 Hz.
	deadline := time.After(5 * time.Second)
	var state map[string]any
	for state == nil {
		select {
		case raw := <-frames:
			var m map[string]any
			if json.Unmarshal(raw, &m) == nil && m["type"] == "state" {
				state = m
			}
		case <-deadline:
			t.Fatal("no state frame on the lane")
		}
	}
	// Inputs on the lane reach the room: a move, then a stale seq that is dropped.
	send := func(seq int, moveX float64) {
		raw, _ := json.Marshal(arena.ClientMsg{Type: "input", Seq: seq, Move: [2]float64{moveX, 0}})
		if err := dc.Send(raw); err != nil {
			t.Fatal(err)
		}
	}
	send(2, 1)
	send(1, -1) // older: ignored
	moved := false
	deadline = time.After(5 * time.Second)
	for !moved {
		select {
		case raw := <-frames:
			var m struct {
				Type    string `json:"type"`
				Players []struct {
					ID int64   `json:"id"`
					X  float64 `json:"x"`
				} `json:"players"`
			}
			if json.Unmarshal(raw, &m) == nil && m.Type == "state" {
				for _, p := range m.Players {
					if p.ID == 1 && p.X > -6.5 { // the spawn is -7; moving right
						moved = true
					}
				}
			}
		case <-deadline:
			t.Fatal("the input on the lane never moved the player")
		}
	}
	// The socket's queue stays quiet while the lane carries the frames.
	select {
	case raw := <-client.Out():
		var m map[string]any
		_ = json.Unmarshal(raw, &m)
		if m["type"] == "state" {
			t.Errorf("a state frame went to the socket while the lane was open")
		}
	default:
	}
}
