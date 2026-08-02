package stepca9p

import (
	"context"
	"fmt"
	"sync"
	"time"
)

// CommandResult holds the result of a command execution.
type CommandResult struct {
	Command string
	Result  string
	Error   error
}

// CommandExecutor defines the interface for executing commands from the ctl file.
type CommandExecutor interface {
	Execute(ctx context.Context, command string) (string, error)
}

// sessionState holds the per-session state for ctl, data, and status files.
type sessionState struct {
	mu      sync.RWMutex
	ctl     []byte
	data    []byte
	status  string
	results chan CommandResult
	executor CommandExecutor
	server  *serverInfo
}

func newSessionState(config namespaceConfig) *sessionState {
	return &sessionState{
		status:   "Ready",
		results:  make(chan CommandResult, 16),
		executor: config.executor,
		server:   config.serverInfo,
	}
}

func (s *sessionState) clone() *sessionState {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return &sessionState{
		ctl:      append([]byte(nil), s.ctl...),
		data:     append([]byte(nil), s.data...),
		status:   s.status,
		results:  make(chan CommandResult, 16),
		executor: s.executor,
		server:   s.server,
	}
}

func (s *sessionState) setCtl(data []byte)    { s.mu.Lock(); defer s.mu.Unlock(); s.ctl = append(s.ctl[:0], data...) }
func (s *sessionState) ctlSnapshot() []byte   { s.mu.RLock(); defer s.mu.RUnlock(); return append([]byte(nil), s.ctl...) }
func (s *sessionState) readCtl(offset, count uint64) []byte { s.mu.RLock(); defer s.mu.RUnlock(); return readWindow(s.ctl, offset, count) }
func (s *sessionState) setData(data string)   { s.mu.Lock(); defer s.mu.Unlock(); s.data = []byte(data) }
func (s *sessionState) getData() string       { s.mu.RLock(); defer s.mu.RUnlock(); return string(s.data) }
func (s *sessionState) readData(offset, count uint64) []byte { s.mu.RLock(); defer s.mu.RUnlock(); return readWindow(s.data, offset, count) }
func (s *sessionState) setStatus(status string) { s.mu.Lock(); defer s.mu.Unlock(); s.status = status }
func (s *sessionState) getStatus() string      { s.mu.RLock(); defer s.mu.RUnlock(); return s.status }
func (s *sessionState) readStatus(offset, count uint64) []byte { s.mu.RLock(); defer s.mu.RUnlock(); return readWindow([]byte(s.status), offset, count) }
func (s *sessionState) publishResult(result CommandResult) {
	select { case s.results <- result: default: }
}

func readWindow(src []byte, offset uint64, count uint64) []byte {
	if offset >= uint64(len(src)) { return []byte{} }
	start := int(offset)
	end := start + int(count)
	if end > len(src) { end = len(src) }
	out := make([]byte, end-start)
	copy(out, src[start:end])
	return out
}

func writeWindow(dst []byte, offset uint64, data []byte) []byte {
	start := int(offset)
	end := start + len(data)
	if end > len(dst) {
		dst = append(dst, make([]byte, end-len(dst))...)
	}
	copy(dst[start:end], data)
	return dst
}

// serverInfo holds bound address info for the "port" command.
type serverInfo struct {
	mu   sync.RWMutex
	addr string
	port int
}

func newServerInfo() *serverInfo { return &serverInfo{} }
func (s *serverInfo) SetListener(addr fmt.Stringer) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.addr = addr.String()
	if tcpAddr, ok := addr.(interface{ Port() int }); ok {
		s.port = tcpAddr.Port()
	}
}
func (s *serverInfo) SetPort(port int) { s.mu.Lock(); defer s.mu.Unlock(); s.port = port }
func (s *serverInfo) Port() int        { s.mu.RLock(); defer s.mu.RUnlock(); return s.port }
func (s *serverInfo) Addr() string     { s.mu.RLock(); defer s.mu.RUnlock(); return s.addr }

// Config
type namespaceConfig struct {
	executor       CommandExecutor
	commandTimeout time.Duration
	serverInfo     *serverInfo
	auth           *nineFrontAuthConfig
}

const defaultCommandTimeout = 5 * time.Second

type nineFrontAuthConfig struct {
	Domain   string
	User     string
	Password string
}

// NamespaceOption configures a namespace.
type NamespaceOption func(*namespaceConfig)

func WithExecutor(exec CommandExecutor) NamespaceOption {
	return func(cfg *namespaceConfig) { cfg.executor = exec }
}
func WithCommandTimeout(timeout time.Duration) NamespaceOption {
	return func(cfg *namespaceConfig) { if timeout > 0 { cfg.commandTimeout = timeout } }
}
func With9FrontAuth(domain, user, password string) NamespaceOption {
	return func(cfg *namespaceConfig) {
		if domain == "" || user == "" || password == "" { cfg.auth = nil; return }
		cfg.auth = &nineFrontAuthConfig{Domain: domain, User: user, Password: password}
	}
}

func defaultNamespaceConfig() namespaceConfig {
	return namespaceConfig{commandTimeout: defaultCommandTimeout, serverInfo: newServerInfo()}
}

func makeNamespaceConfig(opts []NamespaceOption) namespaceConfig {
	cfg := defaultNamespaceConfig()
	for _, opt := range opts { opt(&cfg) }
	return cfg
}
