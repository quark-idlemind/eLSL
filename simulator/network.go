package simulator

import (
	"strconv"
	"strings"
	"time"
)

// Phase 5 G20: networking, fully SIMULATED -- no traffic ever leaves the
// process, including email.  llRequestURL hands out an in-process capability
// URL; an llHTTPRequest to such a URL is delivered as an http_request to the
// owning script (a loopback), and llHTTPResponse routes the reply back as an
// http_response.  A request to any other URL gets a canned simulated response.
// llEmail delivers the email event directly to the addressed in-world prim.
// XML-RPC is treated as disabled (as in current SL).

// httpPending records an in-flight llHTTPRequest awaiting llHTTPResponse, under
// the key its http_request event has: not the one llHTTPRequest returned, which
// comes with the answer (url1.lsl).
type httpPending struct {
	requester *Sim
	id        string // what llHTTPRequest returned
	url       string // the URL llRequestURL granted
	path      string // what follows it, up to a "?" (x-path-info)
	query     string // what follows the "?" (x-query-string)
}

// simURL is what every URL llRequestURL grants has after its scheme; a UUID
// follows.
const simURL = "://sim.local/cap/"

// registerURL grants url to sim.
func (w *World) registerURL(url string, sim *Sim) {
	w.netMu.Lock()
	if w.urls == nil {
		w.urls = map[string]*Sim{}
	}
	w.urls[url] = sim
	w.netMu.Unlock()
}

func (w *World) releaseURL(url string) {
	w.netMu.Lock()
	delete(w.urls, url)
	w.netMu.Unlock()
}

func (w *World) urlOwner(url string) *Sim {
	w.netMu.Lock()
	defer w.netMu.Unlock()
	return w.urls[url]
}

func (w *World) freeURLs() int {
	w.netMu.Lock()
	defer w.netMu.Unlock()
	return 15000 - len(w.urls)
}

func (w *World) addHTTPReq(id string, p httpPending) {
	w.netMu.Lock()
	if w.httpReq == nil {
		w.httpReq = map[string]httpPending{}
	}
	w.httpReq[id] = p
	w.netMu.Unlock()
}

func (w *World) takeHTTPReq(id string) (httpPending, bool) {
	w.netMu.Lock()
	defer w.netMu.Unlock()
	p, ok := w.httpReq[id]
	delete(w.httpReq, id)
	return p, ok
}

// httpMethod extracts the HTTP_METHOD (parameter code 0) from an llHTTPRequest
// option list, defaulting to GET.
func httpMethod(params []Value) string {
	for i := 0; i+1 < len(params); i += 2 {
		if params[i].ToInt().ival == 0 { // HTTP_METHOD
			return params[i+1].String()
		}
	}
	return "GET"
}

// emailPrim extracts the prim UUID from an LSL object email address
// ("<uuid>@lsl.secondlife.com" or a bare UUID).
func emailPrim(addr string) string {
	if i := strings.IndexByte(addr, '@'); i >= 0 {
		return addr[:i]
	}
	return addr
}

// addNetworkBuiltins registers the G20 networking functions.
func addNetworkBuiltins(m map[string]func(*Sim, []Value) Value) {
	requestURL := func(scheme string) func(*Sim, []Value) Value {
		return func(s *Sim, _ []Value) Value {
			id := NewUUID()
			url := scheme + simURL + NewUUID()
			if s.World != nil {
				s.World.registerURL(url, s)
			}
			s.later(func() {
				s.EnqueueEvent("http_request", KeyVal(id), StringVal("URL_REQUEST_GRANTED"), StringVal(url))
			})
			return KeyVal(id)
		}
	}
	m["llRequestURL"] = requestURL("http")
	m["llRequestSecureURL"] = requestURL("https")
	m["llReleaseURL"] = func(s *Sim, args []Value) Value {
		if s.World != nil {
			s.World.releaseURL(sarg(args, 0))
		}
		return Value{}
	}
	m["llGetFreeURLs"] = func(s *Sim, _ []Value) Value {
		if s.World != nil {
			return IntVal(int32(s.World.freeURLs()))
		}
		return IntVal(15000)
	}

	m["llHTTPRequest"] = func(s *Sim, args []Value) Value {
		url := sarg(args, 0)
		method := httpMethod(larg(args, 1))
		body := sarg(args, 2)
		if !strings.HasPrefix(url, "http://") && !strings.HasPrefix(url, "https://") {
			return KeyVal(NullKey)
		}
		id := NewUUID()
		if _, rest, ok := strings.Cut(url, simURL); ok {
			base := url[:len(url)-len(rest)+min(len(rest), 36)]
			if s.World == nil {
				return KeyVal(id)
			}
			// A URL that has been released is not answered.
			if owner := s.World.urlOwner(base); owner != nil {
				// Loopback: deliver to the URL's owning script and await its
				// llHTTPResponse.
				path, query, _ := strings.Cut(url[len(base):], "?")
				req := NewUUID()
				s.World.addHTTPReq(req, httpPending{requester: s, id: id, url: base, path: path, query: query})
				s.later(func() {
					owner.EnqueueEvent("http_request", KeyVal(req), StringVal(method), StringVal(body))
				})
			}
			return KeyVal(id)
		}
		// External URL: no real fetch -- return a canned simulated response.
		s.later(func() {
			s.EnqueueEvent("http_response", KeyVal(id), IntVal(200), ListVal(nil), StringVal(""))
		})
		return KeyVal(id)
	}
	m["llHTTPResponse"] = func(s *Sim, args []Value) Value {
		id := sarg(args, 0)
		status := iarg(args, 1)
		body := sarg(args, 2)
		if s.World != nil {
			if p, ok := s.World.takeHTTPReq(id); ok {
				s.later(func() {
					p.requester.EnqueueEvent("http_response", KeyVal(p.id), IntVal(status), ListVal(nil), StringVal(body))
				})
			}
		}
		return Value{}
	}
	m["llGetHTTPHeader"] = func(s *Sim, args []Value) Value {
		header := sarg(args, 1)
		switch header {
		case "x-remote-ip":
			return StringVal("127.0.0.1")
		case "user-agent":
			return StringVal("elslsim")
		case "x-script-url", "x-path-info", "x-query-string":
			if s.World != nil {
				if p, ok := s.World.peekHTTPReq(sarg(args, 0)); ok {
					return StringVal(map[string]string{
						"x-script-url": p.url, "x-path-info": p.path, "x-query-string": p.query,
					}[header])
				}
			}
		}
		return StringVal("")
	}
	m["llSetContentType"] = func(_ *Sim, _ []Value) Value { return Value{} }
	m["llLoadURL"] = func(_ *Sim, _ []Value) Value { return Value{} }

	// Email -- delivered in-process to the addressed prim; never sent off-host.
	m["llEmail"] = func(s *Sim, args []Value) Value {
		if s.World == nil {
			return Value{}
		}
		target := s.World.FindPrim(emailPrim(sarg(args, 0)))
		if target == nil {
			return Value{} // unknown address: silently dropped (not sent anywhere)
		}
		sender := s.Prim.UUID + "@lsl.secondlife.com"
		ts := strconv.FormatInt(time.Now().Unix(), 10)
		target.Base().DeliverEvent("email",
			StringVal(ts), StringVal(sender), StringVal(sarg(args, 1)), StringVal(sarg(args, 2)), IntVal(0))
		return Value{}
	}
	// Email arrives via the email event above, so the poll is a no-op.
	m["llGetNextEmail"] = func(_ *Sim, _ []Value) Value { return Value{} }
	m["llTargetedEmail"] = func(_ *Sim, _ []Value) Value { return Value{} }

	// XML-RPC is disabled in SL; the simulator treats it the same.
	m["llOpenRemoteDataChannel"] = func(_ *Sim, _ []Value) Value { return Value{} }
	m["llCloseRemoteDataChannel"] = func(_ *Sim, _ []Value) Value { return Value{} }
	m["llRemoteDataReply"] = func(_ *Sim, _ []Value) Value { return Value{} }
	m["llRemoteDataSetRegion"] = func(_ *Sim, _ []Value) Value { return Value{} }
	m["llSendRemoteData"] = func(_ *Sim, _ []Value) Value { return KeyVal(NullKey) }

	// llRequestSimulatorData answers via the dataserver pattern.
	m["llRequestSimulatorData"] = func(s *Sim, args []Value) Value {
		res := ""
		switch iarg(args, 1) {
		case DATA_SIM_POS:
			res = "<256000.000000, 256000.000000, 0.000000>"
		case DATA_SIM_STATUS:
			res = "up"
			if sarg(args, 0) != s.region().Name {
				res = "unknown"
			}
		case DATA_SIM_RATING:
			res = "PG"
		}
		return s.dataserverRequest(res)
	}
}

// peekHTTPReq returns a pending request without consuming it.
func (w *World) peekHTTPReq(id string) (httpPending, bool) {
	w.netMu.Lock()
	defer w.netMu.Unlock()
	p, ok := w.httpReq[id]
	return p, ok
}
