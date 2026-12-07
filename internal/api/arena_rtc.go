package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"time"

	"github.com/pion/webrtc/v4"

	"github.com/ThiVasconcelos/rakuzan_league/internal/arena"
)

// Gnar Fu's fast lane (docs/arena.md, Architecture; the user, 2026-12-07:
// "dentro do game tem que ser outro protocolo"): the lobby, the queue and
// the match's start and end stay on the WebSocket; once a client asks,
// the match's state frames and inputs go over a WebRTC data channel —
// unordered, no retransmits, so a lost packet never holds the next ones
// back the way TCP does. The WebSocket carries the signalling (one offer,
// one answer, candidates gathered first) and stays the fallback: without
// the channel, or when it closes, everything flows as before.

// ArenaRTC owns the UDP port every peer connection shares and the public
// address it is reached at.
type ArenaRTC struct {
	api *webrtc.API
	log *slog.Logger
}

// NewArenaRTC listens on udpPort for every peer connection (one port to
// open on the firewall) and announces publicIP as the host candidate (the
// VM sits behind the cloud's NAT; empty: the interfaces' own addresses,
// enough on a LAN or in tests).
func NewArenaRTC(udpPort int, publicIP string, log *slog.Logger) (*ArenaRTC, error) {
	conn, err := net.ListenUDP("udp4", &net.UDPAddr{Port: udpPort})
	if err != nil {
		return nil, fmt.Errorf("arena udp port %d: %w", udpPort, err)
	}
	se := webrtc.SettingEngine{}
	se.SetICEUDPMux(webrtc.NewICEUDPMux(nil, conn))
	se.SetNetworkTypes([]webrtc.NetworkType{webrtc.NetworkTypeUDP4})
	if publicIP != "" {
		se.SetNAT1To1IPs([]string{publicIP}, webrtc.ICECandidateTypeHost)
	}
	return &ArenaRTC{api: webrtc.NewAPI(webrtc.WithSettingEngine(se)), log: log}, nil
}

// rtcPeer is one client's connection: closed with the socket.
type rtcPeer struct {
	pc *webrtc.PeerConnection
}

// fastChannel sends state frames over the data channel; a full channel
// drops the frame (the next one is 33 ms away).
type fastChannel struct {
	dc *webrtc.DataChannel
}

const fastBuffer = 64 << 10 // bytes queued before frames are dropped

func (f fastChannel) SendFast(raw []byte) bool {
	if f.dc.ReadyState() != webrtc.DataChannelStateOpen || f.dc.BufferedAmount() > fastBuffer {
		return false
	}
	return f.dc.Send(raw) == nil
}

// offer opens a peer connection for the client and returns the offer SDP
// with every candidate gathered. The data channel "game" is the server's:
// its frames are the match's state, its messages the client's inputs.
func (r *ArenaRTC) offer(ctx context.Context, hub *arena.Hub, client *arena.Client) (*rtcPeer, string, error) {
	pc, err := r.api.NewPeerConnection(webrtc.Configuration{})
	if err != nil {
		return nil, "", err
	}
	peer := &rtcPeer{pc: pc}
	ordered := false
	var retransmits uint16 = 0
	dc, err := pc.CreateDataChannel("game", &webrtc.DataChannelInit{Ordered: &ordered, MaxRetransmits: &retransmits})
	if err != nil {
		pc.Close()
		return nil, "", err
	}
	dc.OnOpen(func() { client.SetFast(fastChannel{dc}) })
	dc.OnClose(func() { client.SetFast(nil) })
	dc.OnMessage(func(msg webrtc.DataChannelMessage) {
		var m arena.ClientMsg
		if json.Unmarshal(msg.Data, &m) != nil || m.Type != "input" {
			return // the channel carries inputs only
		}
		hub.Handle(client, m)
	})
	pc.OnConnectionStateChange(func(s webrtc.PeerConnectionState) {
		if s == webrtc.PeerConnectionStateFailed || s == webrtc.PeerConnectionStateClosed {
			client.SetFast(nil)
		}
	})
	offer, err := pc.CreateOffer(nil)
	if err != nil {
		pc.Close()
		return nil, "", err
	}
	gathered := webrtc.GatheringCompletePromise(pc)
	if err := pc.SetLocalDescription(offer); err != nil {
		pc.Close()
		return nil, "", err
	}
	select {
	case <-gathered:
	case <-ctx.Done():
		pc.Close()
		return nil, "", ctx.Err()
	case <-time.After(3 * time.Second):
		pc.Close()
		return nil, "", errors.New("arena rtc: candidates took too long")
	}
	return peer, pc.LocalDescription().SDP, nil
}

// answer takes the client's answer SDP.
func (p *rtcPeer) answer(sdp string) error {
	return p.pc.SetRemoteDescription(webrtc.SessionDescription{Type: webrtc.SDPTypeAnswer, SDP: sdp})
}

func (p *rtcPeer) close() {
	if p != nil && p.pc != nil {
		p.pc.Close()
	}
}
