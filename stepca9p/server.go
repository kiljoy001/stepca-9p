package stepca9p

import (
	"fmt"
	"log"
	"net"
	"sync"

	dp9ikauth "github.com/kiljoy001/go-dp9ik/p9auth"
	"github.com/knusbaum/go9p"
	"github.com/knusbaum/go9p/fs"
	"github.com/knusbaum/go9p/proto"
)

type Namespace struct {
	fsys        *fs.FS
	root        *fs.StaticDir
	control     *UserSession
	sessionsDir *fs.StaticDir
	sessions    map[string]*UserSession
	config      namespaceConfig
	mu          sync.RWMutex
}

type UserSession struct {
	ID        string
	Name      string
	Ctl       *CommandFile
	Data      *DataFile
	Status    *StatusFile
	Namespace *Namespace
	state     *sessionState
}

func (s *UserSession) GetData() string   { return s.Data.GetData() }
func (s *UserSession) GetStatus() string { return s.Status.GetStatus() }
func (s *UserSession) SetStatus(st string) { s.Status.SetStatus(st) }

func newNamespace(withSessions bool, config namespaceConfig) *Namespace {
	fsOpts := make([]fs.Option, 0, 1)
	if config.auth != nil {
		fsOpts = append(fsOpts, fs.WithAuth(dp9ikauth.AuthFunc(dp9ikauth.Config{
			Domain:   config.auth.Domain,
			User:     config.auth.User,
			Password: config.auth.Password,
		})))
	}
	fsys, root := fs.NewFS("stepca", "stepca", 0755, fsOpts...)
	ns := &Namespace{
		fsys:     fsys,
		root:     root,
		sessions: make(map[string]*UserSession),
		config:   config,
	}
	if withSessions {
		controlState := newSessionState(config)
		ctl, data, status, _ := addSessionFiles(fsys, root, "stepca", controlState)
		ns.control = &UserSession{ID: "root", Name: "/", Ctl: ctl, Data: data, Status: status, Namespace: ns, state: controlState}
		sessionsDir := fs.NewStaticDir(fsys.NewStat("sessions", "stepca", "stepca", 0755|proto.DMDIR))
		if err := root.AddChild(sessionsDir); err != nil { panic(err) }
		ns.sessionsDir = sessionsDir
	}
	return ns
}

func NewNs(opts ...NamespaceOption) *Namespace { return newNamespace(true, makeNamespaceConfig(opts)) }

func (ns *Namespace) FS() *fs.FS         { return ns.fsys }
func (ns *Namespace) Root() *fs.StaticDir { return ns.root }
func (ns *Namespace) Control() *UserSession { return ns.control }
func (ns *Namespace) Server() go9p.Srv    { return ns.fsys.Server() }

func (ns *Namespace) CreateSession(id, name string) (*UserSession, error) {
	ns.mu.Lock(); defer ns.mu.Unlock()
	return ns.createSessionLocked(id, name, newSessionState(ns.config))
}

func (ns *Namespace) createSessionLocked(id, name string, state *sessionState) (*UserSession, error) {
	if ns.sessionsDir == nil { return nil, fmt.Errorf("session management unavailable") }
	if _, exists := ns.sessions[id]; exists { return nil, fmt.Errorf("session exists: %s", id) }
	if _, exists := ns.sessionsDir.Children()[name]; exists { return nil, fmt.Errorf("session dir exists: %s", name) }

	sessionNS := newNamespace(false, ns.config)
	if _, _, _, err := addSessionFiles(ns.fsys, sessionNS.Root(), name, state); err != nil { return nil, err }

	sessionDir := fs.NewStaticDir(ns.fsys.NewStat(name, name, name, 0755|proto.DMDIR))
	ctl, data, status, err := addSessionFiles(ns.fsys, sessionDir, name, state)
	if err != nil { return nil, err }
	if err := ns.sessionsDir.AddChild(sessionDir); err != nil { return nil, err }

	session := &UserSession{ID: id, Name: name, Ctl: ctl, Data: data, Status: status, Namespace: sessionNS, state: state}
	ns.sessions[id] = session
	return session, nil
}

func addSessionFiles(fileFS *fs.FS, parent *fs.StaticDir, owner string, state *sessionState) (*CommandFile, *DataFile, *StatusFile, error) {
	ctl := NewCommandFile(fileFS.NewStat("ctl", owner, owner, 0666), state)
	data := NewDataFile(fileFS.NewStat("data", owner, owner, 0444), state)
	status := NewStatusFile(fileFS.NewStat("status", owner, owner, 0444), state)
	for _, node := range []fs.FSNode{ctl, data, status} {
		if err := parent.AddChild(node); err != nil { return nil, nil, nil, err }
	}
	return ctl, data, status, nil
}

// Listener
type RunningServer struct {
	namespace *Namespace
	listener  net.Listener
	done      chan error
	closeOnce sync.Once
}

func Listen(ns *Namespace, addr string) (*RunningServer, error) {
	if addr == "" { addr = "127.0.0.1:0" }
	listener, err := net.Listen("tcp", addr)
	if err != nil { return nil, err }
	if ns.config.serverInfo != nil { ns.config.serverInfo.SetListener(listener.Addr()) }
	running := &RunningServer{namespace: ns, listener: listener, done: make(chan error, 1)}
	go running.serve()
	return running, nil
}

func (s *RunningServer) serve() {
	for {
		conn, err := s.listener.Accept()
		if err != nil {
			s.done <- err; close(s.done); return
		}
		go func(nc net.Conn) {
			defer nc.Close()
			if err := go9p.ServeReadWriter(nc, nc, s.namespace.Server()); err != nil {
				log.Printf("stepca9p conn error: %v", err)
			}
		}(conn)
	}
}

func (s *RunningServer) Addr() string { return s.listener.Addr().String() }
func (s *RunningServer) Port() int    { if a, ok := s.listener.Addr().(*net.TCPAddr); ok { return a.Port }; return 0 }
func (s *RunningServer) Close() error { var err error; s.closeOnce.Do(func() { err = s.listener.Close() }); return err }
func (s *RunningServer) Wait() error  { return <-s.done }
