// Package web serves atask in a browser on this machine: the list of items,
// one item with its comments, and the writes `atask ui` had (done, comment,
// status, priority and labels). Writes go through item.Service, the same path as the
// commands, so the policy, the guard labels and the daily backup apply.
//
// ServeHTTP is for 127.0.0.1. Every request must name this server in its Host
// header (against DNS rebinding), and a write must be a JSON POST that carries
// the token of this run and passes net/http's cross-origin check (against
// cross-site requests).
//
// LAN is the entrance for other machines on the network (atask web --lan). It
// asks for a second token, the LAN token (in the URL as ?t= once, then in a
// cookie), and answers an empty 404 to anything without it. Past that it is
// the same server: the same pages, and writes under the same checks (over
// plain HTTP browsers send no Sec-Fetch-Site, so the cross-origin check
// compares Origin with Host).
package web

import (
	"context"
	"crypto/subtle"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"html/template"
	"io/fs"
	"mime"
	"net"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/kmk2t/atask/internal/config"
	"github.com/kmk2t/atask/internal/errs"
	"github.com/kmk2t/atask/internal/item"
	"github.com/kmk2t/atask/internal/store"
)

//go:embed static
var staticFS embed.FS

//go:embed index.html
var indexHTML string

// TokenHeader carries the token of this run on every write.
const TokenHeader = "X-Atask-Token"

// DefaultLimit is how many items a list returns unless asked otherwise.
const DefaultLimit = 500

// MaxLimit caps the limit a list may ask for.
const MaxLimit = 5000

const maxBody = 1 << 20

type Options struct {
	Store *store.Store
	Items func() *item.Service
	Actor string
	// Hosts are the values the Host header may have ("127.0.0.1:7362" …).
	Hosts []string
	// Token must come with every write (TokenHeader). It must not be empty.
	Token    string
	Interval time.Duration

	// LANHosts are the values the Host header may have at LAN
	// ("192.168.1.5:7362"). Without them LAN answers nothing.
	LANHosts []string
	// LANToken opens LAN. It must be set with LANHosts and differ from Token.
	LANToken string
}

type Server struct {
	opt       Options
	hosts     map[string]bool
	lanHosts  map[string]bool
	lanCookie string
	watch     *store.Watcher
	cop       *http.CrossOriginProtection
	page      *template.Template
	mux       *http.ServeMux
}

func New(ctx context.Context, opt Options) (*Server, error) {
	if opt.Token == "" {
		return nil, errors.New("web: empty token")
	}
	if len(opt.Hosts) == 0 {
		return nil, errors.New("web: no allowed hosts")
	}
	lanCookie := ""
	if len(opt.LANHosts) > 0 {
		if opt.LANToken == "" || opt.LANToken == opt.Token {
			return nil, errors.New("web: LAN needs a token of its own")
		}
		_, port, err := net.SplitHostPort(opt.LANHosts[0])
		if err != nil {
			return nil, fmt.Errorf("web: LAN host %q: %w", opt.LANHosts[0], err)
		}
		// Cookies are kept per host, not per port: name it after the port so two
		// atask web on one machine do not overwrite each other's.
		lanCookie = "atask_lan_" + port
	}
	w, err := opt.Store.Watch(ctx)
	if err != nil {
		return nil, err
	}
	page, err := template.New("index").Parse(indexHTML)
	if err != nil {
		w.Close()
		return nil, err
	}
	s := &Server{opt: opt, hosts: map[string]bool{}, lanHosts: map[string]bool{}, lanCookie: lanCookie, watch: w,
		cop: http.NewCrossOriginProtection(), page: page}
	for _, h := range opt.Hosts {
		s.hosts[strings.ToLower(h)] = true
	}
	for _, h := range opt.LANHosts {
		s.lanHosts[strings.ToLower(h)] = true
	}
	s.cop.SetDenyHandler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		writeError(w, http.StatusForbidden, "cross-origin request refused", "open the page from this server and try again")
	}))
	assets, _ := fs.Sub(staticFS, "static")
	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", s.index)
	mux.Handle("GET /static/", http.StripPrefix("/static/", http.FileServerFS(assets)))
	mux.HandleFunc("GET /api/items", s.list)
	mux.HandleFunc("GET /api/board", s.board)
	mux.HandleFunc("GET /api/items/{id}", s.show)
	mux.HandleFunc("GET /api/meta", s.meta)
	mux.HandleFunc("GET /api/version", s.version)
	mux.HandleFunc("POST /api/items/{id}/done", s.write(s.done))
	mux.HandleFunc("POST /api/items/{id}/comment", s.write(s.comment))
	mux.HandleFunc("POST /api/items/{id}/report", s.write(s.report))
	mux.HandleFunc("POST /api/items/{id}/status", s.write(s.status))
	mux.HandleFunc("POST /api/items/{id}/priority", s.write(s.priority))
	mux.HandleFunc("POST /api/items/{id}/labels", s.write(s.labels))
	s.mux = mux
	return s, nil
}

func (s *Server) Close() error { return s.watch.Close() }

func securityHeaders(w http.ResponseWriter) {
	h := w.Header()
	h.Set("Content-Security-Policy", "default-src 'none'; script-src 'self'; style-src 'self'; connect-src 'self'; img-src 'self'; "+
		"base-uri 'none'; form-action 'none'; frame-ancestors 'none'; require-trusted-types-for 'script'; trusted-types 'none'")
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("X-Frame-Options", "DENY")
	h.Set("Referrer-Policy", "no-referrer")
	h.Set("Cross-Origin-Resource-Policy", "same-origin")
	h.Set("Cache-Control", "no-store")
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	securityHeaders(w)
	w.Header().Set("Cross-Origin-Opener-Policy", "same-origin")
	if !s.hosts[strings.ToLower(r.Host)] {
		writeError(w, http.StatusMisdirectedRequest, fmt.Sprintf("host %q is not this server", r.Host),
			"open the address atask web printed")
		return
	}
	s.mux.ServeHTTP(w, r)
}

// LAN is the entrance for the network. Mount it only on the listener for the
// LAN address; ServeHTTP stays on 127.0.0.1.
func (s *Server) LAN() http.Handler { return http.HandlerFunc(s.serveLAN) }

func (s *Server) LANCookie() string { return s.lanCookie }

func (s *Server) lanTokenOK(got string) bool {
	return got != "" && subtle.ConstantTimeCompare([]byte(got), []byte(s.opt.LANToken)) == 1
}

func (s *Server) serveLAN(w http.ResponseWriter, r *http.Request) {
	// Browsers ignore Cross-Origin-Opener-Policy over plain HTTP on a LAN
	// address (and log an error), so it is left out here.
	securityHeaders(w)
	if s.lanCookie == "" || !s.lanHosts[strings.ToLower(r.Host)] {
		w.WriteHeader(http.StatusNotFound)
		return
	}
	if q := r.URL.Query(); q.Has("t") {
		if r.Method != http.MethodGet || r.URL.Path != "/" || !s.lanTokenOK(q.Get("t")) {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		// The page and its requests go on with the cookie; the page takes ?t=
		// out of the address bar. Not a redirect: after a navigation that came
		// from another site, a SameSite=Strict cookie set by a redirect is not
		// sent to where it leads.
		http.SetCookie(w, &http.Cookie{Name: s.lanCookie, Value: s.opt.LANToken, Path: "/", HttpOnly: true,
			SameSite: http.SameSiteStrictMode})
	} else if c, err := r.Cookie(s.lanCookie); err != nil || !s.lanTokenOK(c.Value) {
		w.WriteHeader(http.StatusNotFound)
		return
	}
	s.mux.ServeHTTP(w, r)
}

func (s *Server) index(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	err := s.page.Execute(w, struct {
		Token    string
		Interval int64
	}{s.opt.Token, s.opt.Interval.Milliseconds()})
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
	}
}

type listItem struct {
	ID        int64    `json:"id"`
	Status    string   `json:"status"`
	Priority  int      `json:"priority"`
	Title     string   `json:"title"`
	Assignee  string   `json:"assignee"`
	Labels    []string `json:"labels"`
	Thread    string   `json:"thread"`
	CreatedAt string   `json:"created_at"`
	UpdatedAt string   `json:"updated_at"`
	ClosedAt  *string  `json:"closed_at"`
}

func newListItem(it store.Item) listItem {
	return listItem{ID: it.ID, Status: it.Status, Priority: it.Priority, Title: it.Title, Assignee: it.Assignee,
		Labels: it.Labels, Thread: it.Thread, CreatedAt: it.CreatedAt, UpdatedAt: it.UpdatedAt, ClosedAt: it.ClosedAt}
}

func (s *Server) list(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	f := store.Filter{Grep: strings.TrimSpace(q.Get("q"))}
	switch st := q.Get("status"); st {
	case "", "unfinished":
		f.Statuses = []string{config.StatusOpen, config.StatusWaiting, config.StatusReview}
	case "all":
	case "closed":
		f.Statuses = []string{config.StatusDone, config.StatusCancelled}
	default:
		for _, v := range strings.Split(st, ",") {
			if _, err := item.CheckStatusName(s.config(), v); err != nil {
				writeErr(w, err)
				return
			}
			f.Statuses = append(f.Statuses, v)
		}
	}
	if _, ok := q["assignee"]; ok {
		a := q.Get("assignee")
		f.Assignee = &a
	}
	if _, ok := q["thread"]; ok {
		t := q.Get("thread")
		f.Thread, f.ByID = &t, t != ""
	}
	if l := q.Get("label"); l != "" {
		f.Labels = strings.Split(l, ",")
	}
	limit := DefaultLimit
	if v := q.Get("limit"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 || n > MaxLimit {
			writeError(w, http.StatusBadRequest, "limit must be a number from 1 to "+strconv.Itoa(MaxLimit), "")
			return
		}
		limit = n
	}
	all, err := s.opt.Store.List(r.Context(), f)
	if err != nil {
		writeErr(w, err)
		return
	}
	out := struct {
		Items []listItem `json:"items"`
		Total int        `json:"total"`
	}{Items: []listItem{}, Total: len(all)}
	for i, it := range all {
		if i == limit {
			break
		}
		out.Items = append(out.Items, newListItem(it))
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) board(w http.ResponseWriter, r *http.Request) {
	var labels []string
	if l := r.URL.Query().Get("label"); l != "" {
		labels = strings.Split(l, ",")
	}
	b, err := item.LoadBoard(r.Context(), s.opt.Store, s.config(), labels)
	if err != nil {
		writeErr(w, err)
		return
	}
	type group struct {
		Assignee string     `json:"assignee"`
		Person   bool       `json:"person"`
		Items    []listItem `json:"items"`
	}
	type section struct {
		Key    string  `json:"key"`
		Title  string  `json:"title"`
		Desc   string  `json:"desc"`
		Count  int     `json:"count"`
		Groups []group `json:"groups"`
	}
	short := func(list []store.Item) []listItem {
		out := make([]listItem, len(list))
		for i, it := range list {
			out[i] = newListItem(it)
		}
		return out
	}
	out := struct {
		Sections   []section          `json:"sections"`
		Unassigned []listItem         `json:"unassigned"`
		Parked     []item.StatusCount `json:"parked"`
		People     []string           `json:"people"`
	}{Sections: []section{}, Unassigned: short(b.Unassigned), Parked: b.Parked, People: b.People}
	for _, sec := range b.Sections {
		s := section{Key: sec.Key, Title: sec.Title, Desc: sec.Desc, Count: sec.Count, Groups: []group{}}
		for _, g := range sec.Groups {
			s.Groups = append(s.Groups, group{Assignee: g.Assignee, Person: g.Person, Items: short(g.Items)})
		}
		out.Sections = append(out.Sections, s)
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) show(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	it, err := s.opt.Store.Item(r.Context(), id)
	if errors.Is(err, store.ErrNotFound) {
		err = item.NotFound(id)
	}
	if err != nil {
		writeErr(w, err)
		return
	}
	comments, err := s.opt.Store.Comments(r.Context(), id)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, struct {
		store.Item
		Comments []store.Comment `json:"comments"`
	}{it, comments})
}

func (s *Server) meta(w http.ResponseWriter, r *http.Request) {
	all, err := s.opt.Store.List(r.Context(), store.Filter{})
	if err != nil {
		writeErr(w, err)
		return
	}
	threads, labels, assignees, inDB := map[string]bool{}, map[string]bool{}, map[string]bool{}, map[string]bool{}
	for _, it := range all {
		inDB[it.Status] = true
		if it.Thread != "" {
			threads[it.Thread] = true
		}
		if it.Assignee != "" {
			assignees[it.Assignee] = true
		}
		for _, l := range it.Labels {
			labels[l] = true
		}
	}
	cfg := s.config()
	statuses := append([]config.Status{}, cfg.Statuses...)
	for _, name := range keys(inDB) {
		if !cfg.HasStatus(name) {
			statuses = append(statuses, config.Status{Name: name, Kind: config.KindNotInConfig})
		}
	}
	names, err := s.opt.Store.LabelNames(r.Context())
	if err != nil {
		writeErr(w, err)
		return
	}
	reg := item.Registry(names)
	info := cfg.AllLabels(reg, keys(labels))
	groups := []config.LabelGroup{}
	if cfg.Labels != nil {
		groups = cfg.Labels.Groups
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"actor":         s.opt.Actor,
		"statuses":      statuses,
		"threads":       keys(threads),
		"labels":        keys(labels),
		"label_info":    info,
		"label_groups":  groups,
		"labels_listed": cfg.Labels != nil,
		"assignees":     keys(assignees),
		"people":        cfg.Assignees.People,
	})
}

func (s *Server) config() config.Config { return s.opt.Items().Config }

func (s *Server) version(w http.ResponseWriter, r *http.Request) {
	v, err := s.watch.Version(r.Context())
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]int64{"version": v})
}

type writeFn func(ctx context.Context, svc *item.Service, id int64, body json.RawMessage) (changed bool, err error)

func (s *Server) write(fn writeFn) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if err := s.cop.Check(r); err != nil {
			writeError(w, http.StatusForbidden, "cross-origin request refused", "open the page from this server and try again")
			return
		}
		got := r.Header.Get(TokenHeader)
		if subtle.ConstantTimeCompare([]byte(got), []byte(s.opt.Token)) != 1 {
			writeError(w, http.StatusForbidden, "missing or wrong token", "reload the page (the token changes each time atask web starts)")
			return
		}
		if mt, _, err := mime.ParseMediaType(r.Header.Get("Content-Type")); err != nil || mt != "application/json" {
			writeError(w, http.StatusUnsupportedMediaType, "send the body as application/json", "")
			return
		}
		id, ok := pathID(w, r)
		if !ok {
			return
		}
		var body json.RawMessage
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxBody)).Decode(&body); err != nil {
			writeError(w, http.StatusBadRequest, "the body is not JSON: "+err.Error(), "")
			return
		}
		changed, err := fn(r.Context(), s.opt.Items(), id, body)
		if err != nil {
			writeErr(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"id": id, "changed": changed})
	}
}

func decode(body json.RawMessage, v any) error {
	d := json.NewDecoder(strings.NewReader(string(body)))
	d.DisallowUnknownFields()
	if err := d.Decode(v); err != nil {
		return errs.New(errs.Usage, "", "bad request body: %s", err)
	}
	return nil
}

func (s *Server) done(ctx context.Context, svc *item.Service, id int64, body json.RawMessage) (bool, error) {
	var in struct {
		Note string `json:"note"`
	}
	if err := decode(body, &in); err != nil {
		return false, err
	}
	return svc.Done(ctx, id, item.CloseInput{Note: in.Note})
}

func (s *Server) comment(ctx context.Context, svc *item.Service, id int64, body json.RawMessage) (bool, error) {
	var in struct {
		Body string `json:"body"`
	}
	if err := decode(body, &in); err != nil {
		return false, err
	}
	_, err := svc.Comment(ctx, id, in.Body)
	return err == nil, err
}

// report adds to the end of the report. Replacing it is left to the CLI, so
// the page cannot wipe out what others wrote.
func (s *Server) report(ctx context.Context, svc *item.Service, id int64, body json.RawMessage) (bool, error) {
	var in struct {
		Body string `json:"body"`
	}
	if err := decode(body, &in); err != nil {
		return false, err
	}
	err := svc.Report(ctx, id, in.Body, false)
	return err == nil, err
}

func (s *Server) status(ctx context.Context, svc *item.Service, id int64, body json.RawMessage) (bool, error) {
	var in struct {
		Status *string `json:"status"`
	}
	if err := decode(body, &in); err != nil {
		return false, err
	}
	if in.Status == nil {
		return false, errs.New(errs.Usage, "", "give the status")
	}
	return svc.Edit(ctx, id, item.EditInput{Status: in.Status})
}

func (s *Server) priority(ctx context.Context, svc *item.Service, id int64, body json.RawMessage) (bool, error) {
	var in struct {
		Priority *int `json:"priority"`
	}
	if err := decode(body, &in); err != nil {
		return false, err
	}
	if in.Priority == nil {
		return false, errs.New(errs.Usage, "", "give the priority (0 removes it)")
	}
	return svc.Edit(ctx, id, item.EditInput{Priority: in.Priority})
}

func (s *Server) labels(ctx context.Context, svc *item.Service, id int64, body json.RawMessage) (bool, error) {
	var in struct {
		Add    []string `json:"add"`
		Remove []string `json:"remove"`
	}
	if err := decode(body, &in); err != nil {
		return false, err
	}
	add, err := item.ParseLabels(in.Add)
	if err != nil {
		return false, err
	}
	var remove []string
	for _, r := range in.Remove {
		for _, l := range strings.Split(r, ",") {
			if l = strings.TrimSpace(l); l != "" {
				remove = append(remove, l)
			}
		}
	}
	if len(add) == 0 && len(remove) == 0 {
		return false, errs.New(errs.Usage, "", "give labels to add or to remove")
	}
	return svc.Edit(ctx, id, item.EditInput{AddLabels: add, RemoveLabels: remove})
}

func pathID(w http.ResponseWriter, r *http.Request) (int64, bool) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id < 1 {
		writeError(w, http.StatusBadRequest, fmt.Sprintf("bad item number %q", r.PathValue("id")), "")
		return 0, false
	}
	return id, true
}

func keys(m map[string]bool) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(code)
	json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, code int, msg, hint string) {
	writeJSON(w, code, map[string]string{"error": msg, "hint": hint})
}

func writeErr(w http.ResponseWriter, err error) {
	code := http.StatusInternalServerError
	var e *errs.Error
	if errors.As(err, &e) {
		switch e.Code {
		case errs.Usage:
			code = http.StatusBadRequest
		case errs.NotFound:
			code = http.StatusNotFound
		case errs.State:
			code = http.StatusConflict
		case errs.Policy:
			code = http.StatusForbidden
		}
	}
	writeError(w, code, err.Error(), errs.HintOf(err))
}
