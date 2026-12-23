package monitor

import (
	"fmt"
	"io"
	"net"
	"sync"
	"sync/atomic"
	"time"
)

// proxy listens on a public port and relays every connection to the ssh forward on
// internalPort. Relaying in-process is what lets the app count traffic per forward.
type proxy struct {
	listeners []net.Listener
	upstream  string
	in        atomic.Int64 // client -> remote bytes (uploads from the client)
	out       atomic.Int64 // remote -> client bytes (downloads to the client)
	conns     atomic.Int32 // connections currently open

	mu     sync.Mutex
	open   map[net.Conn]struct{}
	closed bool
}

// listenProxy binds 127.0.0.1 (and ::1 when available, matching ssh -L's localhost default).
func listenProxy(publicPort, internalPort int) (*proxy, error) {
	ln4, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", publicPort))
	if err != nil {
		return nil, err
	}
	p := &proxy{
		listeners: []net.Listener{ln4},
		upstream:  fmt.Sprintf("127.0.0.1:%d", internalPort),
		open:      map[net.Conn]struct{}{},
	}
	if ln6, err := net.Listen("tcp", fmt.Sprintf("[::1]:%d", publicPort)); err == nil {
		p.listeners = append(p.listeners, ln6)
	}
	for _, ln := range p.listeners {
		go p.serve(ln)
	}
	return p, nil
}

func (p *proxy) serve(ln net.Listener) {
	for {
		c, err := ln.Accept()
		if err != nil {
			return
		}
		go p.handle(c)
	}
}

func (p *proxy) track(c net.Conn) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.closed {
		return false
	}
	p.open[c] = struct{}{}
	return true
}

func (p *proxy) untrack(c net.Conn) {
	p.mu.Lock()
	delete(p.open, c)
	p.mu.Unlock()
}

func (p *proxy) handle(client net.Conn) {
	if !p.track(client) {
		client.Close()
		return
	}
	defer p.untrack(client)
	defer client.Close()

	remote, err := net.DialTimeout("tcp", p.upstream, 5*time.Second)
	if err != nil {
		return // the ssh forward is not listening yet, or the tunnel is down
	}
	if !p.track(remote) {
		remote.Close()
		return
	}
	defer p.untrack(remote)
	defer remote.Close()

	p.conns.Add(1)
	defer p.conns.Add(-1)

	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		_, _ = io.Copy(countWriter{remote, &p.in}, client)
		closeWrite(remote)
	}()
	go func() {
		defer wg.Done()
		_, _ = io.Copy(countWriter{client, &p.out}, remote)
		closeWrite(client)
	}()
	wg.Wait()
}

// close stops listening and drops every open connection.
func (p *proxy) close() {
	p.mu.Lock()
	p.closed = true
	for c := range p.open {
		c.Close()
	}
	p.mu.Unlock()
	for _, ln := range p.listeners {
		ln.Close()
	}
}

type countWriter struct {
	w io.Writer
	n *atomic.Int64
}

func (c countWriter) Write(b []byte) (int, error) {
	n, err := c.w.Write(b)
	c.n.Add(int64(n))
	return n, err
}

func closeWrite(c net.Conn) {
	if tc, ok := c.(*net.TCPConn); ok {
		_ = tc.CloseWrite()
	}
}
