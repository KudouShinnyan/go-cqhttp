package server

import (
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/RomiChan/websocket"
	log "github.com/sirupsen/logrus"
	"github.com/tidwall/gjson"
	"gopkg.in/yaml.v3"

	"github.com/KudouShinnyan/go-cqhttp/coolq"
	"github.com/KudouShinnyan/go-cqhttp/internal/satori"
	"github.com/KudouShinnyan/go-cqhttp/modules/config"
	"github.com/KudouShinnyan/go-cqhttp/modules/servers"
)

const satoriDefault = `  # Satori 协议通信（可选）
  - satori:
      disabled: true
      address: 0.0.0.0:5140
      token: ''
`

type SatoriServer struct {
	Disabled bool   `yaml:"disabled"`
	Address  string `yaml:"address"`
	Token    string `yaml:"token"`
}

func init() {
	config.AddServer(&config.Server{Brief: "Satori 协议通信", Default: satoriDefault})
	servers.Register("satori", runSatori)
}

type satoriConn struct {
	mu sync.Mutex
	c  *websocket.Conn
}

func (sc *satoriConn) send(sig satori.Signal) error {
	b, err := json.Marshal(sig)
	if err != nil {
		return err
	}
	sc.mu.Lock()
	defer sc.mu.Unlock()
	_ = sc.c.SetWriteDeadline(time.Now().Add(15 * time.Second))
	return sc.c.WriteMessage(websocket.TextMessage, b)
}

type satoriHub struct {
	adapter *satori.Adapter
	token   string
	mu      sync.Mutex
	clients map[*satoriConn]struct{}
	sn      int64
}

func (h *satoriHub) nextSN() int64 {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.sn++
	return h.sn
}

func (h *satoriHub) broadcast(sig satori.Signal) {
	h.mu.Lock()
	clients := make([]*satoriConn, 0, len(h.clients))
	for c := range h.clients {
		clients = append(clients, c)
	}
	h.mu.Unlock()
	for _, c := range clients {
		if err := c.send(sig); err != nil {
			h.mu.Lock()
			delete(h.clients, c)
			h.mu.Unlock()
			_ = c.c.Close()
		}
	}
}

func (h *satoriHub) pushEvent(e *coolq.Event) {
	ev, err := h.adapter.ConvertEvent(e.JSONBytes(), h.nextSN())
	if err == nil {
		h.broadcast(satori.Signal{Op: satori.OpEvent, Body: ev})
	}
}

func (h *satoriHub) authHTTP(r *http.Request) bool {
	return h.token == "" || r.Header.Get("Authorization") == "Bearer "+h.token
}

func (h *satoriHub) serveAPI(w http.ResponseWriter, r *http.Request) {
	if !h.authHTTP(r) {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	method := strings.TrimPrefix(r.URL.Path, "/v1/")
	if method == "" || strings.Contains(method, "/") || r.Method != http.MethodPost {
		w.WriteHeader(http.StatusNotFound)
		return
	}
	body, err := io.ReadAll(r.Body)
	if err != nil || !gjson.ValidBytes(body) {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	status, resp := h.adapter.Call(method, gjson.ParseBytes(body))
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Satori-Platform", "qq")
	w.Header().Set("Satori-User-ID", fmt.Sprint(h.adapter.Bot.Client.Uin))
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(resp)
}

func (h *satoriHub) serveEvents(w http.ResponseWriter, r *http.Request) {
	c, err := upgrader.Upgrade(w, r, nil)
	if err != nil {
		log.Warnf("Satori WebSocket 握手失败: %v", err)
		return
	}
	defer c.Close()
	_ = c.SetReadDeadline(time.Now().Add(10 * time.Second))
	_, payload, err := c.ReadMessage()
	if err != nil {
		return
	}
	var first struct {
		Op   int `json:"op"`
		Body struct {
			Token string `json:"token"`
		} `json:"body"`
	}
	if json.Unmarshal(payload, &first) != nil || first.Op != satori.OpIdentify {
		return
	}
	// 本实现不缓存事件，IDENTIFY 的 sn 仅兼容接收，不做断线补发。
	if h.token != "" && first.Body.Token != h.token {
		b, _ := json.Marshal(satori.Signal{Op: satori.OpReady, Body: map[string]any{"error": "unauthorized"}})
		_ = c.WriteMessage(websocket.TextMessage, b)
		return
	}
	sc := &satoriConn{c: c}
	h.mu.Lock()
	h.clients[sc] = struct{}{}
	h.mu.Unlock()
	defer func() {
		h.mu.Lock()
		delete(h.clients, sc)
		h.mu.Unlock()
	}()
	if err = sc.send(satori.Signal{Op: satori.OpReady, Body: map[string]any{
		"logins": []any{h.adapter.LoginInfo()}, "proxy_urls": []string{},
	}}); err != nil {
		return
	}
	_ = c.SetReadDeadline(time.Time{})
	for {
		_, payload, err = c.ReadMessage()
		if err != nil {
			return
		}
		var sig satori.Signal
		if json.Unmarshal(payload, &sig) == nil && sig.Op == satori.OpPing {
			if err = sc.send(satori.Signal{Op: satori.OpPong, Body: sig.Body}); err != nil {
				return
			}
		}
	}
}

func runSatori(bot *coolq.CQBot, node yaml.Node) {
	var conf SatoriServer
	switch err := node.Decode(&conf); {
	case err != nil:
		log.Warn("读取 satori 配置失败:", err)
		return
	case conf.Disabled:
		return
	}
	if conf.Address == "" {
		conf.Address = "0.0.0.0:5140"
	}
	h := &satoriHub{
		adapter: satori.NewAdapter(bot), token: conf.Token,
		clients: make(map[*satoriConn]struct{}),
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/v1/events", h.serveEvents)
	mux.HandleFunc("/v1/", h.serveAPI)
	bot.OnEventPush(h.pushEvent)
	listener, err := net.Listen("tcp", conf.Address)
	if err != nil {
		log.Warnf("Satori 服务启动失败: %v", err)
		return
	}
	log.Infof("Satori 服务已启动: %v", listener.Addr())
	if err = http.Serve(listener, mux); err != nil {
		log.Warnf("Satori 服务已停止: %v", err)
	}
}
