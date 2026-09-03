//go:build !js

package lib

import (
	"crypto/rand"
	"crypto/sha1"
	"encoding/base64"
	"encoding/binary"
	"fmt"
	"html"
	"io"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"

	"contin/interp"
)

type webRT struct {
	mu       sync.Mutex
	h        *interp.Host
	jobs     chan func() interp.Thunk
	sessions map[string]*webSess
	wsRoutes map[string]interp.Value
	wsConns  map[int]*wsConn
	wsNext   int
	app      interp.Value
	ln       net.Listener
	cur      *webReq
	curSess  *webSess
}

type webSess struct {
	id      string
	started bool
	pageK   interp.Value
	actions map[string]webAct
	fields  map[string]string
}

type webAct struct {
	value interp.Value
	fn    interp.Value
}

type webReq struct {
	w    http.ResponseWriter
	r    *http.Request
	done chan struct{}
}

type wsConn struct {
	id      int
	c       net.Conn
	recvK   interp.Value
	pending []interp.Value
	closed  bool
}

var webByVM = map[*interp.VM]*webRT{}
var webMu sync.Mutex

func webOf(h *interp.Host) *webRT {
	webMu.Lock()
	defer webMu.Unlock()
	rt := webByVM[h.VM]
	if rt == nil {
		rt = &webRT{
			h:        h,
			jobs:     make(chan func() interp.Thunk, 64),
			sessions: map[string]*webSess{},
			wsRoutes: map[string]interp.Value{},
			wsConns:  map[int]*wsConn{},
		}
		webByVM[h.VM] = rt
	}
	return rt
}

func (rt *webRT) park() interp.Thunk {
	return func() interp.Thunk {
		j := <-rt.jobs
		return j()
	}
}

func nonce(n int) string {
	b := make([]byte, n)
	_, _ = rand.Read(b)
	return fmt.Sprintf("%x", b)
}

func registerWeb(h *interp.Host) {
	rt := webOf(h)

	h.Def("web_ws", func(args []interp.Value) interp.Thunk {
		if len(args) < 3 {
			return h.Fail(fmt.Errorf("web_ws: path, handler, k"))
		}
		path := interp.AsStr(args[0])
		handler := args[1]
		k := args[len(args)-1]
		rt.mu.Lock()
		rt.wsRoutes[path] = handler
		rt.mu.Unlock()
		return h.Cont(k, interp.Null{})
	})

	h.Def("web_listen", func(args []interp.Value) interp.Thunk {
		if len(args) < 3 {
			return h.Fail(fmt.Errorf("web_listen: port, app, k"))
		}
		port, _ := interp.AsNum(args[0])
		rt.app = args[1]
		addr := fmt.Sprintf(":%d", int(port))
		ln, err := net.Listen("tcp", addr)
		if err != nil {
			return h.Fail(err)
		}
		rt.ln = ln
		h.Print("listening on http://" + ln.Addr().String())
		mux := http.NewServeMux()
		mux.HandleFunc("/", rt.serve)
		go func() {
			_ = http.Serve(ln, mux)
		}()
		h.Defer(func() { _ = ln.Close() })
		return rt.park()
	})

	h.Def("web_page", func(args []interp.Value) interp.Thunk {
		if len(args) < 2 {
			return h.Fail(fmt.Errorf("web_page: builder, k"))
		}
		builder := args[0]
		k := args[len(args)-1]
		sess := rt.curSess
		if sess == nil {
			return h.Fail(fmt.Errorf("web_page: no active session"))
		}
		pg := newPage(h, sess)
		done := h.Fn("web_page_done", func(_ []interp.Value) interp.Thunk {
			sess.pageK = k
			html := pg.flush()
			rt.finishHTML(html)
			return rt.park()
		})
		if cl, ok := builder.(*interp.Closure); ok && len(cl.Params) == 1 {
			h.Enqueue(func() interp.Thunk { return done.Fn(nil) })
			return h.Apply(builder, []interp.Value{pg.obj})
		}
		return h.Apply(builder, []interp.Value{pg.obj, done})
	})

	h.Def("web_html", func(args []interp.Value) interp.Thunk {
		if len(args) < 2 {
			return h.Fail(fmt.Errorf("web_html: body, k"))
		}
		body := interp.AsStr(args[0])
		k := args[len(args)-1]
		status := 200
		if len(args) >= 3 {
			if n, ok := interp.AsNum(args[0]); ok {
				status = int(n)
				body = interp.AsStr(args[1])
				k = args[len(args)-1]
			}
		}
		rt.finishStatus(status, "text/html; charset=utf-8", body)
		return h.Cont(k, interp.Null{})
	})

	h.Def("web_text", func(args []interp.Value) interp.Thunk {
		if len(args) < 2 {
			return h.Fail(fmt.Errorf("web_text: body, k"))
		}
		rt.finishStatus(200, "text/plain; charset=utf-8", interp.AsStr(args[0]))
		return h.Cont(args[len(args)-1], interp.Null{})
	})

	h.Def("web_field", func(args []interp.Value) interp.Thunk {
		if len(args) < 2 {
			return h.Fail(fmt.Errorf("web_field: name, k"))
		}
		name := interp.AsStr(args[0])
		k := args[len(args)-1]
		if rt.curSess == nil || rt.curSess.fields == nil {
			return h.Cont(k, interp.String(""))
		}
		return h.Cont(k, interp.String(rt.curSess.fields[name]))
	})

	h.Def("web_redirect", func(args []interp.Value) interp.Thunk {
		if len(args) < 2 {
			return h.Fail(fmt.Errorf("web_redirect: url, k"))
		}
		if rt.cur != nil {
			http.Redirect(rt.cur.w, rt.cur.r, interp.AsStr(args[0]), http.StatusSeeOther)
			rt.complete()
		}
		return h.Cont(args[len(args)-1], interp.Null{})
	})

	h.Def("ws_send", func(args []interp.Value) interp.Thunk {
		if len(args) < 3 {
			return h.Fail(fmt.Errorf("ws_send: conn, data, k"))
		}
		c := rt.connOf(args[0])
		if c == nil {
			return h.Fail(fmt.Errorf("ws_send: not a websocket"))
		}
		if err := wsWrite(c.c, 1, []byte(interp.AsStr(args[1]))); err != nil {
			return h.Fail(err)
		}
		return h.Cont(args[len(args)-1], interp.Null{})
	})

	h.Def("ws_recv", func(args []interp.Value) interp.Thunk {
		if len(args) < 2 {
			return h.Fail(fmt.Errorf("ws_recv: conn, k"))
		}
		c := rt.connOf(args[0])
		if c == nil {
			return h.Fail(fmt.Errorf("ws_recv: not a websocket"))
		}
		k := args[len(args)-1]
		if c.closed {
			return h.Cont(k, interp.Null{})
		}
		if len(c.pending) > 0 {
			msg := c.pending[0]
			c.pending = c.pending[1:]
			return h.Cont(k, msg)
		}
		c.recvK = k
		return rt.park()
	})

	h.Def("ws_close", func(args []interp.Value) interp.Thunk {
		if len(args) < 2 {
			return h.Fail(fmt.Errorf("ws_close: conn, k"))
		}
		c := rt.connOf(args[0])
		if c != nil && !c.closed {
			c.closed = true
			_ = wsWrite(c.c, 8, nil)
			_ = c.c.Close()
		}
		return h.Cont(args[len(args)-1], interp.Null{})
	})
}

func (rt *webRT) connOf(v interp.Value) *wsConn {
	o := interp.AsObj(v)
	if o == nil {
		return nil
	}
	n, ok := interp.AsNum(o.Get("_wsid"))
	if !ok {
		return nil
	}
	rt.mu.Lock()
	defer rt.mu.Unlock()
	return rt.wsConns[int(n)]
}

func (rt *webRT) complete() {
	if rt.cur != nil {
		close(rt.cur.done)
		rt.cur = nil
	}
}

func (rt *webRT) finishHTML(body string) {
	rt.finishStatus(200, "text/html; charset=utf-8", body)
}

func (rt *webRT) finishStatus(status int, ctype, body string) {
	if rt.cur == nil {
		return
	}
	rt.cur.w.Header().Set("Content-Type", ctype)
	rt.cur.w.WriteHeader(status)
	_, _ = io.WriteString(rt.cur.w, body)
	rt.complete()
}

func (rt *webRT) serve(w http.ResponseWriter, r *http.Request) {
	if r.Header.Get("Upgrade") == "websocket" || strings.EqualFold(r.Header.Get("Upgrade"), "websocket") {
		rt.serveWS(w, r)
		return
	}
	done := make(chan struct{})
	req := &webReq{w: w, r: r, done: done}
	rt.jobs <- func() interp.Thunk {
		return rt.handleHTTP(req)
	}
	select {
	case <-done:
	case <-r.Context().Done():
	}
}

func (rt *webRT) handleHTTP(req *webReq) interp.Thunk {
	h := rt.h
	rt.cur = req
	sid := cookieSID(req.r)
	if sid == "" {
		sid = nonce(8)
	}
	http.SetCookie(req.w, &http.Cookie{Name: "contin_sid", Value: sid, Path: "/", HttpOnly: true})
	rt.mu.Lock()
	sess := rt.sessions[sid]
	if sess == nil {
		sess = &webSess{id: sid, actions: map[string]webAct{}}
		rt.sessions[sid] = sess
	}
	rt.mu.Unlock()
	rt.curSess = sess

	if err := req.r.ParseForm(); err != nil {
		rt.finishStatus(400, "text/plain", err.Error())
		return rt.park()
	}
	act := req.r.FormValue("_act")
	if act == "" {
		act = req.r.URL.Query().Get("_k")
	}
	fields := map[string]string{}
	for k, vs := range req.r.Form {
		if k == "_act" {
			continue
		}
		if len(vs) > 0 {
			fields[k] = vs[0]
		}
	}
	sess.fields = fields

	if act != "" {
		a, ok := sess.actions[act]
		sess.actions = map[string]webAct{}
		if ok {
			if a.fn != nil {
				done := h.Fn("web_cb_done", func(_ []interp.Value) interp.Thunk {
					return rt.park()
				})
				if cl, ok := a.fn.(*interp.Closure); ok && len(cl.Params) == 0 {
					return h.Apply(a.fn, []interp.Value{})
				}
				return h.Apply(a.fn, []interp.Value{done})
			}
			if sess.pageK != nil {
				k := sess.pageK
				sess.pageK = nil
				return h.Cont(k, a.value)
			}
		}
	}

	if !sess.started {
		sess.started = true
		obj := interp.ObjOf(map[string]interp.Value{
			"id":     interp.String(sess.id),
			"path":   interp.String(req.r.URL.Path),
			"method": interp.String(req.r.Method),
		})
		done := h.Fn("web_app_done", func(_ []interp.Value) interp.Thunk {
			if rt.cur != nil {
				rt.finishStatus(204, "text/plain", "")
			}
			return rt.park()
		})
		if cl, ok := rt.app.(*interp.Closure); ok && len(cl.Params) == 1 {
			return h.Apply(rt.app, []interp.Value{obj})
		}
		return h.Apply(rt.app, []interp.Value{obj, done})
	}

	if sess.pageK != nil {
		k := sess.pageK
		sess.pageK = nil
		return h.Cont(k, interp.String("refresh"))
	}

	rt.finishStatus(404, "text/plain", "no continuation")
	return rt.park()
}

func cookieSID(r *http.Request) string {
	c, err := r.Cookie("contin_sid")
	if err != nil {
		return ""
	}
	return c.Value
}

type page struct {
	h      *interp.Host
	sess   *webSess
	title  string
	css    string
	body   strings.Builder
	obj *interp.Object
}

func newPage(h *interp.Host, sess *webSess) *page {
	p := &page{h: h, sess: sess, title: "Contin"}
	meth := func(name string, fn func(args []interp.Value) interp.Thunk) interp.Value {
		return h.Fn("page_"+name, fn)
	}
	p.obj = interp.ObjOf(map[string]interp.Value{
		"title": meth("title", func(args []interp.Value) interp.Thunk {
			if len(args) > 0 {
				p.title = interp.AsStr(args[0])
			}
			return h.Cont(args[len(args)-1], interp.Null{})
		}),
		"css": meth("css", func(args []interp.Value) interp.Thunk {
			if len(args) > 0 {
				p.css += interp.AsStr(args[0])
			}
			return h.Cont(args[len(args)-1], interp.Null{})
		}),
		"html": meth("html", func(args []interp.Value) interp.Thunk {
			if len(args) > 0 {
				p.body.WriteString(interp.AsStr(args[0]))
			}
			return h.Cont(args[len(args)-1], interp.Null{})
		}),
		"text": meth("text", func(args []interp.Value) interp.Thunk {
			if len(args) > 0 {
				p.body.WriteString(html.EscapeString(interp.AsStr(args[0])))
			}
			return h.Cont(args[len(args)-1], interp.Null{})
		}),
		"h1": meth("h1", func(args []interp.Value) interp.Thunk {
			p.tag("h1", interp.AsStr(args[0]))
			return h.Cont(args[len(args)-1], interp.Null{})
		}),
		"h2": meth("h2", func(args []interp.Value) interp.Thunk {
			p.tag("h2", interp.AsStr(args[0]))
			return h.Cont(args[len(args)-1], interp.Null{})
		}),
		"p": meth("p", func(args []interp.Value) interp.Thunk {
			p.tag("p", interp.AsStr(args[0]))
			return h.Cont(args[len(args)-1], interp.Null{})
		}),
		"button": meth("button", func(args []interp.Value) interp.Thunk {
			label := interp.AsStr(args[0])
			val := interp.Value(interp.String(label))
			if len(args) >= 3 {
				val = args[1]
			}
			id := p.reg(val, nil)
			fmt.Fprintf(&p.body, `<button type="submit" name="_act" value="%s">%s</button>`, id, html.EscapeString(label))
			return h.Cont(args[len(args)-1], interp.Null{})
		}),
		"callback": meth("callback", func(args []interp.Value) interp.Thunk {
			label := interp.AsStr(args[0])
			fn := args[1]
			id := p.reg(interp.String(label), fn)
			fmt.Fprintf(&p.body, `<button type="submit" name="_act" value="%s">%s</button>`, id, html.EscapeString(label))
			return h.Cont(args[len(args)-1], interp.Null{})
		}),
		"link": meth("link", func(args []interp.Value) interp.Thunk {
			label := interp.AsStr(args[0])
			val := interp.Value(interp.String(label))
			if len(args) >= 3 {
				val = args[1]
			}
			id := p.reg(val, nil)
			fmt.Fprintf(&p.body, `<a href="?_k=%s">%s</a>`, id, html.EscapeString(label))
			return h.Cont(args[len(args)-1], interp.Null{})
		}),
		"field": meth("field", func(args []interp.Value) interp.Thunk {
			name := interp.AsStr(args[0])
			val := ""
			if len(args) >= 3 {
				val = interp.AsStr(args[1])
			}
			fmt.Fprintf(&p.body, `<label>%s <input name="%s" value="%s"></label>`,
				html.EscapeString(name), html.EscapeString(name), html.EscapeString(val))
			return h.Cont(args[len(args)-1], interp.Null{})
		}),
		"br": meth("br", func(args []interp.Value) interp.Thunk {
			p.body.WriteString("<br>")
			return h.Cont(args[len(args)-1], interp.Null{})
		}),
	})
	return p
}

func (p *page) tag(t, s string) {
	fmt.Fprintf(&p.body, "<%s>%s</%s>", t, html.EscapeString(s), t)
}

func (p *page) reg(val interp.Value, fn interp.Value) string {
	id := nonce(4)
	p.sess.actions[id] = webAct{value: val, fn: fn}
	return id
}

func (p *page) flush() string {
	var b strings.Builder
	b.WriteString("<!DOCTYPE html><html><head><meta charset=\"utf-8\"><title>")
	b.WriteString(html.EscapeString(p.title))
	b.WriteString("</title><style>")
	b.WriteString("body{font-family:system-ui,sans-serif;max-width:40rem;margin:2rem auto;padding:0 1rem;}")
	b.WriteString("button,a{margin-right:.5rem}input{margin:.25rem 0}")
	b.WriteString(p.css)
	b.WriteString("</style></head><body><form method=\"POST\" action=\"\">")
	b.WriteString(p.body.String())
	b.WriteString("</form></body></html>")
	return b.String()
}

func (rt *webRT) serveWS(w http.ResponseWriter, r *http.Request) {
	h := rt.h
	rt.mu.Lock()
	handler, ok := rt.wsRoutes[r.URL.Path]
	rt.mu.Unlock()
	if !ok {
		http.Error(w, "no websocket at "+r.URL.Path, 404)
		return
	}
	key := r.Header.Get("Sec-WebSocket-Key")
	if key == "" {
		http.Error(w, "missing Sec-WebSocket-Key", 400)
		return
	}
	hj, ok := w.(http.Hijacker)
	if !ok {
		http.Error(w, "no hijack", 500)
		return
	}
	conn, bufrw, err := hj.Hijack()
	if err != nil {
		return
	}
	accept := wsAccept(key)
	resp := "HTTP/1.1 101 Switching Protocols\r\n" +
		"Upgrade: websocket\r\n" +
		"Connection: Upgrade\r\n" +
		"Sec-WebSocket-Accept: " + accept + "\r\n\r\n"
	if _, err := bufrw.WriteString(resp); err != nil {
		_ = conn.Close()
		return
	}
	if err := bufrw.Flush(); err != nil {
		_ = conn.Close()
		return
	}

	rt.mu.Lock()
	rt.wsNext++
	id := rt.wsNext
	wc := &wsConn{id: id, c: conn}
	rt.wsConns[id] = wc
	rt.mu.Unlock()

	obj := interp.ObjOf(map[string]interp.Value{"_wsid": interp.Number(id)})
	started := make(chan struct{})
	rt.jobs <- func() interp.Thunk {
		close(started)
		done := h.Fn("ws_done", func(_ []interp.Value) interp.Thunk {
			return rt.park()
		})
		if cl, ok := handler.(*interp.Closure); ok && len(cl.Params) == 1 {
			return h.Apply(handler, []interp.Value{obj})
		}
		return h.Apply(handler, []interp.Value{obj, done})
	}
	<-started

	go rt.readWS(wc)
}

func (rt *webRT) readWS(wc *wsConn) {
	h := rt.h
	for {
		opcode, payload, err := wsRead(wc.c)
		if err != nil || opcode == 8 {
			rt.jobs <- func() interp.Thunk {
				wc.closed = true
				if wc.recvK != nil {
					k := wc.recvK
					wc.recvK = nil
					return h.Cont(k, interp.Null{})
				}
				return rt.park()
			}
			_ = wc.c.Close()
			return
		}
		if opcode == 9 {
			_ = wsWrite(wc.c, 10, payload)
			continue
		}
		if opcode != 1 && opcode != 2 {
			continue
		}
		msg := interp.String(string(payload))
		rt.jobs <- func() interp.Thunk {
			if wc.recvK == nil {
				wc.pending = append(wc.pending, msg)
				return rt.park()
			}
			k := wc.recvK
			wc.recvK = nil
			return h.Cont(k, msg)
		}
	}
}

func wsAccept(key string) string {
	sum := sha1.Sum([]byte(key + "258EAFA5-E914-47DA-95CA-C5AB0DC85B11"))
	return base64.StdEncoding.EncodeToString(sum[:])
}

func wsWrite(c net.Conn, opcode byte, payload []byte) error {
	_ = c.SetWriteDeadline(time.Now().Add(30 * time.Second))
	n := len(payload)
	var hdr []byte
	hdr = append(hdr, 0x80|opcode)
	if n < 126 {
		hdr = append(hdr, byte(n))
	} else if n < 65536 {
		hdr = append(hdr, 126, byte(n>>8), byte(n))
	} else {
		hdr = append(hdr, 127)
		var b [8]byte
		binary.BigEndian.PutUint64(b[:], uint64(n))
		hdr = append(hdr, b[:]...)
	}
	if _, err := c.Write(hdr); err != nil {
		return err
	}
	_, err := c.Write(payload)
	return err
}

func wsRead(c net.Conn) (byte, []byte, error) {
	_ = c.SetReadDeadline(time.Now().Add(10 * time.Minute))
	h := make([]byte, 2)
	if _, err := io.ReadFull(c, h); err != nil {
		return 0, nil, err
	}
	opcode := h[0] & 0x0f
	masked := h[1]&0x80 != 0
	n := int(h[1] & 0x7f)
	if n == 126 {
		var e [2]byte
		if _, err := io.ReadFull(c, e[:]); err != nil {
			return 0, nil, err
		}
		n = int(binary.BigEndian.Uint16(e[:]))
	} else if n == 127 {
		var e [8]byte
		if _, err := io.ReadFull(c, e[:]); err != nil {
			return 0, nil, err
		}
		n = int(binary.BigEndian.Uint64(e[:]))
	}
	var mask [4]byte
	if masked {
		if _, err := io.ReadFull(c, mask[:]); err != nil {
			return 0, nil, err
		}
	}
	payload := make([]byte, n)
	if _, err := io.ReadFull(c, payload); err != nil {
		return 0, nil, err
	}
	if masked {
		for i := range payload {
			payload[i] ^= mask[i%4]
		}
	}
	return opcode, payload, nil
}

