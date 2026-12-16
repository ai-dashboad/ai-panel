package service

import (
	"encoding/json"
	"log"
	"net/http"
	"sync"
	"time"

	"github.com/ai-dashboad/ai-panel/backend/pkg/demo"
	"github.com/gorilla/websocket"
)

// discordGateway is a best-effort Bot Gateway client for DM intake (Message Content intent).
// Disabled in demo mode. Failures are logged; the process keeps serving HTTP.
type discordGateway struct {
	svc     *SupportService
	mu      sync.Mutex
	stopCh  chan struct{}
	running bool
}

func (s *SupportService) ensureDiscordGateway() {
	if demo.Enabled() {
		return
	}
	st := loadSettings(s.DB)
	if !st.Enabled || !st.Discord.Enabled || !st.Discord.GatewayEnabled || st.Discord.BotToken == "" {
		s.stopDiscordGateway()
		return
	}
	s.gwMu.Lock()
	defer s.gwMu.Unlock()
	if s.discordGW != nil && s.discordGW.running {
		return
	}
	gw := &discordGateway{svc: s, stopCh: make(chan struct{})}
	s.discordGW = gw
	go gw.loop()
}

func (s *SupportService) stopDiscordGateway() {
	s.gwMu.Lock()
	defer s.gwMu.Unlock()
	if s.discordGW == nil {
		return
	}
	select {
	case <-s.discordGW.stopCh:
	default:
		close(s.discordGW.stopCh)
	}
	s.discordGW = nil
}

func (g *discordGateway) loop() {
	g.mu.Lock()
	g.running = true
	g.mu.Unlock()
	defer func() {
		g.mu.Lock()
		g.running = false
		g.mu.Unlock()
	}()
	for {
		select {
		case <-g.stopCh:
			return
		default:
		}
		if err := g.session(); err != nil {
			log.Printf("support discord gateway: %v", err)
		}
		select {
		case <-g.stopCh:
			return
		case <-time.After(5 * time.Second):
		}
	}
}

func (g *discordGateway) session() error {
	st := loadSettings(g.svc.DB)
	token := st.Discord.BotToken
	if token == "" {
		return nil
	}
	dialer := websocket.Dialer{HandshakeTimeout: 15 * time.Second}
	conn, _, err := dialer.Dial("wss://gateway.discord.gg/?v=10&encoding=json", http.Header{})
	if err != nil {
		return err
	}
	defer conn.Close()

	var seq *int
	heartbeat := time.Duration(41250) * time.Millisecond
	stopHB := make(chan struct{})
	defer close(stopHB)

	readDeadline := func() { _ = conn.SetReadDeadline(time.Now().Add(90 * time.Second)) }
	readDeadline()

	for {
		select {
		case <-g.stopCh:
			return nil
		default:
		}
		_, raw, err := conn.ReadMessage()
		if err != nil {
			return err
		}
		readDeadline()
		var pkt struct {
			Op int             `json:"op"`
			D  json.RawMessage `json:"d"`
			S  *int            `json:"s"`
			T  string          `json:"t"`
		}
		if err := json.Unmarshal(raw, &pkt); err != nil {
			continue
		}
		if pkt.S != nil {
			seq = pkt.S
		}
		switch pkt.Op {
		case 10: // Hello
			var hello struct {
				HeartbeatInterval int `json:"heartbeat_interval"`
			}
			_ = json.Unmarshal(pkt.D, &hello)
			if hello.HeartbeatInterval > 0 {
				heartbeat = time.Duration(hello.HeartbeatInterval) * time.Millisecond
			}
			go g.heartbeat(conn, &seq, heartbeat, stopHB)
			identify, _ := json.Marshal(map[string]any{
				"op": 2,
				"d": map[string]any{
					"token":   token,
					"intents": 513, // GUILDS (1) + DIRECT_MESSAGES (512); message content may need 32768
					"properties": map[string]string{
						"os": "linux", "browser": "ai-panel", "device": "ai-panel",
					},
				},
			})
			// Include MESSAGE_CONTENT (1<<15) when available for DM text.
			identify2, _ := json.Marshal(map[string]any{
				"op": 2,
				"d": map[string]any{
					"token":   token,
					"intents": 513 | 32768,
					"properties": map[string]string{
						"os": "linux", "browser": "ai-panel", "device": "ai-panel",
					},
				},
			})
			_ = identify
			if err := conn.WriteMessage(websocket.TextMessage, identify2); err != nil {
				return err
			}
		case 0: // Dispatch
			if pkt.T == "MESSAGE_CREATE" {
				g.onMessage(st, pkt.D)
			}
		case 1: // Heartbeat request
			_ = g.sendHeartbeat(conn, seq)
		case 7, 9: // Reconnect / Invalid session
			return nil
		}
	}
}

func (g *discordGateway) heartbeat(conn *websocket.Conn, seq **int, every time.Duration, stop <-chan struct{}) {
	t := time.NewTicker(every)
	defer t.Stop()
	for {
		select {
		case <-stop:
			return
		case <-g.stopCh:
			return
		case <-t.C:
			if err := g.sendHeartbeat(conn, *seq); err != nil {
				return
			}
		}
	}
}

func (g *discordGateway) sendHeartbeat(conn *websocket.Conn, seq *int) error {
	var d any
	if seq != nil {
		d = *seq
	}
	b, _ := json.Marshal(map[string]any{"op": 1, "d": d})
	return conn.WriteMessage(websocket.TextMessage, b)
}

func (g *discordGateway) onMessage(st Settings, raw json.RawMessage) {
	var m struct {
		ID      string `json:"id"`
		Content string `json:"content"`
		Author  *struct {
			ID       string `json:"id"`
			Username string `json:"username"`
			Bot      bool   `json:"bot"`
		} `json:"author"`
		ChannelID string `json:"channel_id"`
		GuildID   string `json:"guild_id"`
	}
	if json.Unmarshal(raw, &m) != nil || m.Author == nil || m.Author.Bot || m.Content == "" {
		return
	}
	// DMs have empty guild_id
	if m.GuildID != "" {
		// Optionally accept support channel messages later; for now only DMs.
		return
	}
	g.svc.handleDiscordDM(st, m.Author.ID, m.Author.Username, "", m.Content)
}
