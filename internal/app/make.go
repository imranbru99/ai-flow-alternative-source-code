package app

import (
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"log/slog"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/imranbru99/ai-flow-alternative-source-code/internal/pic"
	"github.com/imranbru99/ai-flow-alternative-source-code/internal/platform"
	"github.com/imranbru99/ai-flow-alternative-source-code/internal/sheet"
)

// index holds what is known about the requests of one scope: a sheet, or one use of a form.
type index struct {
	mu  sync.RWMutex
	got map[string]*sheet.Got
}

func gotOf(r Row) *sheet.Got {
	g := &sheet.Got{Status: r.S("status"), Say: r.S("say"), ID: r.I("id"), FP: r.S("fp")}
	if g.Status == "done" {
		g.Value = &sheet.Value{}
		if json.Unmarshal([]byte(r.S("value")), g.Value) != nil {
			return nil
		}
	}
	return g
}

var jobState = map[string]string{"sent": "out", "doubt": "doubt", "failed": "failed"}

func (s *service) index(scope string) *index {
	s.mu.Lock()
	x := s.known[scope]
	if x == nil {
		if len(s.known) > 60 {
			clear(s.known) // everything is read again from the database when it is needed
		}
		x = &index{}
		s.known[scope] = x
	}
	s.mu.Unlock()
	x.mu.Lock()
	defer x.mu.Unlock()
	if x.got != nil {
		return x
	}
	got := map[string]*sheet.Got{}
	js, err := s.a.DB.All("SELECT fp,status,say FROM jobs WHERE id IN (SELECT MAX(id) FROM jobs WHERE scope=? GROUP BY fp)", scope)
	if err != nil {
		return x
	}
	for _, j := range js {
		if st := jobState[j.S("status")]; st != "" {
			got[j.S("fp")] = &sheet.Got{Status: st, Say: sayJob(st, j.S("say")), FP: j.S("fp")}
		}
	}
	rs, err := s.a.DB.All("SELECT id,fp,status,say,value FROM results WHERE scope=? AND origin='made'", scope)
	if err != nil {
		return x
	}
	for _, r := range rs {
		if g := gotOf(r); g != nil {
			got[g.FP] = g
		}
	}
	x.got = got
	return x
}

func sayJob(state, say string) string {
	switch state {
	case "out":
		return "The model is working on it."
	case "doubt":
		return "Nobody knows whether this request was carried out and counted. A person has to decide."
	}
	return upper(say) + "."
}

func (s *service) find(scope, fp string) *sheet.Got {
	x := s.index(scope)
	x.mu.RLock()
	defer x.mu.RUnlock()
	return x.got[fp]
}

// note records news about a request and wakes everybody who waits for it.
func (s *service) note(scope, fp string, g *sheet.Got) {
	x := s.index(scope)
	x.mu.Lock()
	if g == nil {
		delete(x.got, fp)
	} else if x.got != nil {
		x.got[fp] = g
	}
	x.mu.Unlock()
	s.mu.Lock()
	s.gens[scope]++
	if c := s.wait[scope]; c != nil {
		close(c)
		delete(s.wait, scope)
	}
	s.mu.Unlock()
}

func (s *service) news(scope string) chan bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.wait[scope] == nil {
		s.wait[scope] = make(chan bool)
	}
	return s.wait[scope]
}

// conns lists the model connections that a workspace may use.
func (s *service) conns(ws int64) map[string]*conn {
	out := map[string]*conn{}
	rs, _ := s.a.DB.All("SELECT * FROM connections WHERE workspace_id=? AND status='on' ORDER BY id", ws)
	for _, r := range rs {
		c := &conn{ID: r.S("id"), Name: r.S("name"), Kind: r.S("kind"), Base: r.S("address"), Model: r.S("model"), key: s.a.Open(r.S("secret")), MostIn: r.I("most_in"), Parallel: min(max(r.I("parallel"), 1), 10)}
		c.In, _ = micro(r.S("price_in"))
		c.Out, _ = micro(r.S("price_out"))
		c.Pic, _ = micro(r.S("price_picture"))
		out[c.ID] = c
	}
	if g := s.a.Cfg; g.LLMBase != "" && g.LLMModel != "" {
		out["server"] = &conn{ID: "server", Name: "Shared by this server, price not known", Kind: "text", Base: g.LLMBase, Model: g.LLMModel, key: g.LLMKey, MostIn: 30000, Parallel: 3}
	}
	return out
}

// env connects the rules of a sheet with the database. The second value changes when something outside of the sheet does.
func (s *service) env(ws, sheetID int64, scopes ...string) (*sheet.Env, string) {
	conns := s.conns(ws)
	var sig []string
	for _, id := range sortedKeys(conns) {
		sig = append(sig, id, conns[id].mark(), conns[id].Kind)
	}
	var avoid []string
	ws2, _ := s.a.DB.All("SELECT word FROM words WHERE workspace_id=? ORDER BY id LIMIT 500", ws)
	for _, w := range ws2 {
		avoid = append(avoid, w.S("word"))
	}
	parts, pics, helds := map[string]*sheet.Part{}, map[string]bool{}, map[int64]*sheet.Got{}
	return &sheet.Env{
		Avoid: avoid,
		Find: func(fp string) *sheet.Got {
			for i, sc := range scopes {
				if g := s.find(sc, fp); g != nil && (i == 0 || g.Status == "done" || g.Status == "bad") {
					return g
				}
			}
			return nil
		},
		Held: func(id int64) *sheet.Got {
			if g, ok := helds[id]; ok {
				return g
			}
			var g *sheet.Got
			if r, _ := s.a.DB.One("SELECT id,fp,status,say,value FROM results WHERE id=? AND sheet_id=? AND status='done'", id, sheetID); r != nil {
				g = gotOf(r)
			}
			helds[id] = g
			return g
		},
		Part: func(id int64, n int) *sheet.Part {
			key := fmt.Sprint(id, "/", n)
			if p, ok := parts[key]; ok {
				return p
			}
			parts[key] = s.part(ws, id, n)
			return parts[key]
		},
		Conn: func(id string) (string, string) {
			if c := conns[id]; c != nil {
				return c.mark(), c.Kind
			}
			return "", ""
		},
		Has: func(h string) bool {
			if v, ok := pics[h]; ok {
				return v
			}
			pics[h] = s.a.DB.Int("SELECT COUNT(*) FROM assets WHERE workspace_id=? AND hash=?", ws, h) > 0
			return pics[h]
		},
	}, short(asJSON([]any{sig, avoid}))
}

func (s *service) part(ws, id int64, n int) *sheet.Part {
	r, _ := s.a.DB.One("SELECT p.name,v.* FROM part_versions v JOIN parts p ON p.id=v.part_id WHERE p.workspace_id=? AND p.id=? AND v.n=?", ws, id, n)
	if r == nil {
		return nil
	}
	d, err := sheet.Parse(r.S("doc"))
	if err != nil {
		return nil
	}
	return &sheet.Part{ID: id, N: n, Name: r.S("name"), Doc: d, Fields: from[[]sheet.Field](r.S("fields")), Out: r.S("out")}
}

// look works out the present state of a sheet, or returns it if nothing has changed since the last time.
func (s *service) look(ws int64, r Row) (*seen, error) {
	id, scope := r.I("id"), sheetScope(r.I("id"))
	s.mu.Lock()
	l := s.locks[id]
	if l == nil {
		l = &sync.Mutex{}
		s.locks[id] = l
	}
	s.mu.Unlock()
	l.Lock()
	defer l.Unlock()
	s.index(scope)
	s.mu.Lock()
	gen, old := s.gens[scope], s.views[id]
	s.mu.Unlock()
	env, sig := s.env(ws, id, scope)
	if old != nil && old.rev == r.I("rev") && old.gen == gen && old.sig == sig {
		return old, nil
	}
	d, err := sheet.Parse(r.S("doc"))
	if err != nil {
		return nil, err
	}
	v := &seen{rev: r.I("rev"), gen: gen, sig: sig, doc: d, view: sheet.Eval(d, env)}
	s.mu.Lock()
	if len(s.views) > 24 {
		clear(s.views)
	}
	s.views[id] = v
	s.mu.Unlock()
	return v, nil
}

func heavy(js []*sheet.Job) (out []*sheet.Job) {
	seen := map[string]bool{}
	for _, j := range js {
		if j.Kind.Heavy && !seen[j.FP] {
			seen[j.FP] = true
			out = append(out, j)
		}
	}
	return out
}

func asked(js []*sheet.Job) (out []*sheet.Job) {
	seen := map[string]bool{}
	for _, j := range js {
		if j.Kind.Model != "" && !seen[j.FP] {
			seen[j.FP] = true
			out = append(out, j)
		}
	}
	return out
}

// settle makes the exact pictures of a sheet in the background. They cost nothing, so nobody has to ask for them.
func (s *service) settle(ws, id int64) {
	s.background(sheetScope(id), ws, id, func() (*sheet.Doc, int64, error) {
		r, err := s.a.DB.One("SELECT * FROM sheets WHERE id=? AND workspace_id=?", id, ws)
		if err != nil || r == nil {
			return nil, 0, errors.Join(err, platform.ErrNotFound)
		}
		v, err := s.look(ws, r)
		if err != nil {
			return nil, 0, err
		}
		return v.doc, v.rev, nil
	})
}

func (s *service) background(key string, ws, id int64, doc func() (*sheet.Doc, int64, error)) {
	s.mu.Lock()
	if s.busy[key] {
		s.again[key] = true
		s.mu.Unlock()
		return
	}
	s.busy[key] = true
	s.mu.Unlock()
	go func() {
		defer func() {
			if v := recover(); v != nil {
				slog.Error("exact work", "value", v)
			}
			s.mu.Lock()
			delete(s.busy, key)
			more := s.again[key]
			delete(s.again, key)
			s.mu.Unlock()
			if more && s.bg.Err() == nil {
				s.background(key, ws, id, doc)
			}
		}()
		for s.bg.Err() == nil {
			d, rev, err := doc()
			if err != nil {
				return
			}
			env, _ := s.env(ws, id, sheetScope(id))
			v := sheet.Eval(d, env)
			js := heavy(v.Need)
			if len(js) == 0 {
				s.cover(ws, id, d, v)
				return
			}
			if err := s.exact(ws, id, 0, sheetScope(id), rev, js, func() { s.tell(ws, id, Row{"rev": rev, "made": true}) }); err != nil {
				s.setStuck(id, upper(err.Error())+".")
				s.tell(ws, id, Row{"rev": rev, "made": true})
				return
			}
			s.setStuck(id, "")
		}
	}()
}

func (s *service) setStuck(id int64, say string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if say == "" {
		delete(s.stuck, id)
	} else {
		s.stuck[id] = say
	}
}

func (s *service) stuckAt(id int64) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.stuck[id]
}

// exact does heavy work with exact rules: at most a few pictures at the same time on the whole server.
func (s *service) exact(ws, sheetID, fill int64, scope string, rev int64, js []*sheet.Job, news func()) error {
	var wg sync.WaitGroup
	var mu sync.Mutex
	var stop error
	last := time.Now()
	for _, j := range js {
		mu.Lock()
		halt := stop != nil
		mu.Unlock()
		if halt || s.bg.Err() != nil {
			break
		}
		s.hands <- true
		wg.Add(1)
		go func() {
			defer func() {
				if v := recover(); v != nil {
					slog.Error("exact node", "kind", j.Kind.Key, "value", v)
					mu.Lock()
					stop = errors.New("a picture could not be made")
					mu.Unlock()
				}
				<-s.hands
				wg.Done()
			}()
			err := s.exactOne(ws, sheetID, fill, scope, rev, j)
			mu.Lock()
			defer mu.Unlock()
			if err != nil && stop == nil {
				stop = err
			}
			if time.Since(last) > 400*time.Millisecond {
				last = time.Now()
				news()
			}
		}()
	}
	wg.Wait()
	news()
	return stop
}

func (s *service) exactOne(ws, sheetID, fill int64, scope string, rev int64, j *sheet.Job) error {
	var kept *pic.Kept
	v, err := j.Work(func(h string) (*image.NRGBA, error) { return s.picture(ws, h) }, func(im *image.NRGBA) (h string, err error) {
		kept, err = pic.Encode(im)
		return "", err
	})
	say := ""
	if err != nil {
		v, say = nil, upper(err.Error())+"."
	}
	_, err = s.store(ws, sheetID, fill, scope, rev, 0, j, v, kept, say, Row{}, 0)
	return err
}

// store writes a result together with everything it was made from.
func (s *service) store(ws, sheetID, fill int64, scope string, rev, uid int64, j *sheet.Job, v *sheet.Value, kept *pic.Kept, say string, more Row, cost int64) (int64, error) {
	var id int64
	err := s.change(ws, uid, func(x *act) (err error) {
		id, err = x.store2(sheetID, fill, scope, rev, j, v, kept, say, more, cost)
		return err
	})
	return id, err
}

func (x *act) store2(sheetID, fill int64, scope string, rev int64, j *sheet.Job, v *sheet.Value, kept *pic.Kept, say string, more Row, cost int64) (int64, error) {
	if x.Int("SELECT COUNT(*) FROM sheets WHERE id=? AND workspace_id=?", sheetID, x.ws) == 0 {
		return 0, platform.ErrNotFound
	}
	if kept != nil {
		h, err := x.keep(kept, If(fill > 0, "fill", "sheet"), If(fill > 0, fill, sheetID))
		if err != nil {
			return 0, err
		}
		v = sheet.Picture(h)
	}
	made := Row{"title": j.Title, "rev": rev, "set": j.Set, "pictures": j.Pics, "row": j.N, "from": j.From}
	for k, m := range more {
		made[k] = m
	}
	r := Row{"workspace_id": x.ws, "sheet_id": sheetID, "scope": scope, "fp": j.FP, "path": j.Path, "take": j.Take, "row": j.Row, "kind": j.Kind.Key, "status": "done", "value": "", "say": say, "made": asJSON(made), "cost": cost, "user_id": x.uid, "created_at": platform.Now()}
	if v == nil {
		r["status"] = "bad"
	} else {
		r["value"] = asJSON(v)
	}
	if old, err := x.One("SELECT * FROM results WHERE scope=? AND fp=? AND origin='made'", scope, j.FP); err != nil || old != nil {
		if old != nil {
			g := gotOf(old)
			x.later(func() { x.s.note(scope, j.FP, g) })
		}
		return old.I("id"), err
	}
	id, err := x.Insert("results", r)
	if err != nil {
		return 0, err
	}
	r["id"] = id
	g := gotOf(r)
	x.later(func() { x.s.note(scope, j.FP, g) })
	return id, nil
}

// cover picks the pictures that stand for a sheet in the list.
func (s *service) cover(ws, id int64, d *sheet.Doc, v *sheet.View) {
	var out []string
	add := func(id string) {
		if n := v.Nodes[id]; n != nil && n.Value != nil {
			for _, p := range n.Value.Pics() {
				if len(out) < 4 && !slices.Contains(out, p) {
					out = append(out, p)
				}
			}
		}
	}
	for _, n := range d.Show {
		add(n)
	}
	order := d.Order()
	slices.Reverse(order)
	for _, n := range order {
		add(n)
	}
	_, _ = s.a.DB.Run("UPDATE sheets SET cover=? WHERE id=? AND workspace_id=? AND cover<>?1", asJSON(out), id, ws)
}

// plan is what a making would do, told before it begins.
type plan struct {
	Lines  []planLine
	Now    int   // requests that are certain
	Most   int64 // their highest cost
	Later  int   // requests that follow only if the results before come out differently
	Open   bool  // the number of later requests is not known yet
	LaterC int64
	Mark   string
	Fails  []string
}

type planLine struct {
	Title, Conn, Say string
	Count            int
	Cost             int64
	Later            bool
}

func (s *service) plan(ws int64, d *sheet.Doc, env *sheet.Env, targets []string) *plan {
	v := sheet.Eval(d, env, targets...)
	conns, p := s.conns(ws), &plan{}
	at, sig := map[string]int{}, []string{}
	for _, j := range asked(v.Need) {
		c := conns[j.Conn]
		b, err := c.bound(j)
		if err != nil {
			p.Fails = append(p.Fails, upper(err.Error())+" (“"+j.Title+"”).")
			continue
		}
		sig = append(sig, j.FP)
		key := strings.Split(strings.Split(j.Path, "/")[0], ".")[0] + "|" + j.Title + "|" + j.Conn
		if _, ok := at[key]; !ok {
			at[key] = len(p.Lines)
			p.Lines = append(p.Lines, planLine{Title: j.Title, Conn: c.Name})
		}
		l := &p.Lines[at[key]]
		l.Count, l.Cost = l.Count+1, l.Cost+b
		p.Now, p.Most = p.Now+1, p.Most+b
	}
	for _, l := range v.Later {
		c := conns[l.Conn]
		if c == nil {
			continue
		}
		pl := planLine{Title: l.Title, Conn: c.Name, Count: l.Rows, Later: true, Say: "once the nodes before it are ready, if they come out differently"}
		if l.Rows < 0 {
			p.Open, pl.Say = true, "one for each row that will come; the number is not known yet"
		} else {
			pl.Cost = c.most(int64(l.Out)) * int64(l.Rows)
			p.Later, p.LaterC = p.Later+l.Rows, p.LaterC+pl.Cost
		}
		sig = append(sig, l.Path+l.Take+strconv.Itoa(l.Rows))
		p.Lines = append(p.Lines, pl)
	}
	slices.Sort(sig)
	p.Mark = short(asJSON([]any{sig, p.Most}))
	return p
}

func sortedKeys[T any](m map[string]T) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	slices.Sort(out)
	return out
}

var errPlan = userErr("The sheet has changed since the plan was shown. Look at the new plan before you begin.")

// begin starts a making after a person has seen what it does.
func (s *service) begin(ws, uid int64, r Row, targets []string, ceiling int64, mark string) (id int64, err error) {
	v, err := s.look(ws, r)
	if err != nil {
		return 0, err
	}
	for _, t := range targets {
		if v.doc.Nodes[t] == nil {
			return 0, userErr("This node is not on the sheet any more.")
		}
	}
	env, _ := s.env(ws, r.I("id"), sheetScope(r.I("id")))
	p := s.plan(ws, v.doc, env, targets)
	if p.Mark != mark {
		return 0, errPlan
	}
	if p.Now == 0 && len(p.Fails) == 0 {
		return 0, userErr("There is nothing to ask a model at the moment.")
	}
	err = s.change(ws, uid, func(x *act) error {
		now, err := x.load("sheets", r.I("id"))
		if err != nil {
			return err
		}
		if now.I("rev") != v.rev {
			return errPlan
		}
		if x.Int("SELECT COUNT(*) FROM makings WHERE workspace_id=? AND status IN ('running','stopping') AND fill_id=0", ws) >= 5 {
			return userErr("Five makings are running already. Wait until one of them has ended.")
		}
		id, err = x.Insert("makings", Row{"workspace_id": ws, "sheet_id": r.I("id"), "scope": sheetScope(r.I("id")), "rev": v.rev, "targets": asJSON(targets), "ceiling": ceiling, "status": "running", "user_id": uid, "created_at": platform.Now()})
		x.later(func() { go s.drive(id) })
		return err
	})
	return id, err
}

// spent adds up what was paid and what is still out. Requests that nobody knows about count in full.
const spentSum = "SELECT SUM(CASE WHEN status IN ('sent','doubt') THEN bound ELSE cost END) FROM jobs WHERE "

var errStop = errors.New("stop")

// take reserves the money for one request and writes it down before it is sent.
func (s *service) take(m Row, form int64, c *conn, j *sheet.Job) (id, bound int64, err error) {
	b, tooLong := c.bound(j)
	month := monthNow()
	err = s.change(m.I("workspace_id"), m.I("user_id"), func(x *act) error {
		if x.Int("SELECT COUNT(*) FROM makings WHERE id=? AND status='running'", m.I("id")) == 0 {
			return errStop
		}
		job := Row{"workspace_id": x.ws, "sheet_id": m.I("sheet_id"), "making_id": m.I("id"), "form_id": form, "scope": m.S("scope"), "fp": j.FP, "path": j.Path, "take": j.Take, "row": j.Row, "n": j.N, "title": j.Title, "conn_id": If(c.ID == "server", "0", c.ID), "conn": c.Name, "model": c.Model, "status": "sent", "bound": b, "month": month, "created_at": platform.Now()}
		if tooLong != nil {
			job["status"], job["say"], job["ended_at"] = "failed", tooLong.Error(), platform.Now()
			if _, err := x.Insert("jobs", job); err != nil {
				return err
			}
			x.later(func() {
				s.note(m.S("scope"), j.FP, &sheet.Got{Status: "failed", Say: sayJob("failed", tooLong.Error()), FP: j.FP})
			})
			return nil
		}
		if x.Int("SELECT COUNT(*) FROM jobs WHERE scope=? AND fp=? AND status IN ('sent','doubt')", m.S("scope"), j.FP) > 0 {
			return errBusy
		}
		over := func(what string, limit, used int64) error {
			if used+b > limit {
				return userErr("%s of %s would be passed.", what, dollars(limit))
			}
			return nil
		}
		w, err := x.One("SELECT ceiling FROM desks WHERE workspace_id=?", x.ws)
		if err != nil {
			return err
		}
		sh, err := x.load("sheets", m.I("sheet_id"))
		if err != nil {
			return err
		}
		if err := over("The limit of this making", m.I("ceiling"), x.Int(spentSum+"making_id=?", m.I("id"))); err != nil {
			return err
		}
		if err := over("The monthly limit of the workspace", If(w == nil, usualCeiling, w.I("ceiling")), x.Int(spentSum+"workspace_id=? AND month=?", x.ws, month)); err != nil {
			return err
		}
		if l := sh.I("ceiling"); l > 0 {
			if err := over("The monthly limit of this sheet", l, x.Int(spentSum+"workspace_id=? AND month=? AND sheet_id=?", x.ws, month, sh.I("id"))); err != nil {
				return err
			}
		}
		if form > 0 {
			f, err := x.load("forms", form)
			if err != nil {
				return err
			}
			if err := over("The monthly limit of this form", f.I("ceiling"), x.Int(spentSum+"workspace_id=? AND month=? AND form_id=?", x.ws, month, form)); err != nil {
				return err
			}
		}
		if err := x.spend("requests"); err != nil {
			return err
		}
		if id, err = x.Insert("jobs", job); err != nil {
			return err
		}
		x.later(func() {
			s.note(m.S("scope"), j.FP, &sheet.Got{Status: "out", Say: sayJob("out", ""), FP: j.FP})
		})
		return nil
	})
	return id, b, err
}

var errBusy = errors.New("the same request is out already")

const usualCeiling = int64(20_000_000) // $20 a month until a manager decides something else

// request sends one job and writes down how it ended. The result stays with the version it was made for.
func (s *service) request(m Row, id, bound int64, c *conn, j *sheet.Job) bool {
	a := s.ask(s.bg, c, j, m.I("workspace_id"), fmt.Sprintf("%s-%d", j.FP[:16], id), bound)
	ok := false
	err := s.change(m.I("workspace_id"), m.I("user_id"), func(x *act) error {
		up := Row{"status": "done", "say": "", "cost": a.cost, "result": int64(0)}
		if a.err == nil {
			rid, err := x.store2(m.I("sheet_id"), m.I("fill_id"), m.S("scope"), m.I("rev"), j, a.value, a.kept, "", Row{"model": c.Model, "connection": c.Name, "making": m.I("id")}, a.cost)
			if errors.Is(err, errFull) {
				a.err = errors.New("the storage of your plan is full, so the picture could not be kept; the request counts as paid")
			} else if err != nil {
				return err
			}
			up["result"], ok = rid, a.err == nil
		}
		if a.err != nil {
			up["say"] = a.err.Error()
			switch {
			case a.sent && !a.clear:
				up["status"], up["cost"] = "doubt", 0
			default:
				up["status"] = "failed"
			}
			st := jobState[up.S("status")]
			x.later(func() { s.note(m.S("scope"), j.FP, &sheet.Got{Status: st, Say: sayJob(st, a.err.Error()), FP: j.FP}) })
		}
		return x.Run("UPDATE jobs SET status=?,say=?,cost=?,result_id=?,ended_at=? WHERE id=?", up["status"], up["say"], up["cost"], up["result"], platform.Now(), id)
	})
	if err != nil { // for example because the sheet was deleted in the meantime
		slog.Warn("a finished request could not be stored", "job", id, "err", err)
		s.note(m.S("scope"), j.FP, nil)
	}
	return ok
}

// drive carries out a making step by step: first what is known, then what follows from it.
func (s *service) drive(id int64) {
	defer func() {
		if v := recover(); v != nil {
			slog.Error("making", "value", v)
			s.finish(id, "failed", "Something went wrong on the server.")
		}
	}()
	db := s.a.DB
	m, err := db.One("SELECT * FROM makings WHERE id=?", id)
	if err != nil || m == nil {
		return
	}
	ws, scope := m.I("workspace_id"), m.S("scope")
	var d *sheet.Doc
	if m.S("doc") != "" {
		d, err = sheet.Parse(m.S("doc"))
	} else {
		d, err = s.docAt(m.I("sheet_id"), m.I("rev"))
	}
	if err != nil {
		s.finish(id, "failed", "The sheet could not be read.")
		return
	}
	form := int64(0)
	scopes := []string{scope}
	if m.I("fill_id") > 0 {
		form = db.Int("SELECT form_id FROM fills WHERE id=?", m.I("fill_id"))
		scopes = append(scopes, sheetScope(m.I("sheet_id")))
	}
	targets, tried, say := from[[]string](m.S("targets")), map[string]bool{}, ""
	old, _ := db.All("SELECT fp FROM jobs WHERE making_id=?", id)
	for _, r := range old {
		tried[r.S("fp")] = true
	}
	type end struct {
		ok  bool
		err error
	}
	active, row, ends := 0, 0, make(chan end, 32)
	halt := false
	for {
		if s.bg.Err() != nil {
			return // goes on after the next start
		}
		if db.Int("SELECT COUNT(*) FROM makings WHERE id=? AND status='running'", id) == 0 {
			halt = true
		}
		news := s.news(scope)
		env, _ := s.env(ws, m.I("sheet_id"), scopes...)
		v := sheet.Eval(d, env, targets...)
		if js := heavy(v.Need); len(js) > 0 && !halt {
			if err := s.exact(ws, m.I("sheet_id"), m.I("fill_id"), scope, m.I("rev"), js, func() { s.tell(ws, m.I("sheet_id"), Row{"making": id, "made": true}) }); err != nil {
				say, halt = upper(err.Error())+".", true
			}
			continue
		}
		conns := s.conns(ws)
		if !halt {
			for _, j := range asked(v.Need) {
				c := conns[j.Conn]
				if tried[j.FP] || c == nil {
					continue
				}
				if int64(active) >= c.Parallel {
					break
				}
				tried[j.FP] = true
				active++
				go func() {
					s.out <- true
					defer func() { <-s.out }()
					jid, bound, err := s.take(m, form, c, j)
					if err != nil || jid == 0 {
						ends <- end{false, err}
						return
					}
					s.tell(ws, m.I("sheet_id"), Row{"making": id, "made": true})
					ends <- end{s.request(m, jid, bound, c, j), nil}
					s.tell(ws, m.I("sheet_id"), Row{"making": id, "made": true})
				}()
			}
		}
		if active == 0 {
			if halt || !out(v) {
				break
			}
			select { // another making has the same request out
			case <-news:
			case <-time.After(2 * time.Second):
			case <-s.bg.Done():
			}
			continue
		}
		select {
		case e := <-ends:
			active--
			switch {
			case e.err != nil && !errors.Is(e.err, errStop) && !errors.Is(e.err, errBusy):
				var ue platform.UserError
				if say, halt = "Something went wrong on the server.", true; errors.As(e.err, &ue) {
					say = "Stopped: " + ue.Error()
				} else {
					slog.Error("making", "err", e.err)
				}
			case e.err == nil && !e.ok:
				if row++; row >= 5 {
					say, halt = "Stopped after five failed requests in a row.", true
				}
			case e.ok:
				row = 0
			}
		case <-s.bg.Done():
			return
		}
	}
	// what the last results still leave to the exact nodes
	env, _ := s.env(ws, m.I("sheet_id"), scopes...)
	if js := heavy(sheet.Eval(d, env, targets...).Need); len(js) > 0 && s.bg.Err() == nil {
		_ = s.exact(ws, m.I("sheet_id"), m.I("fill_id"), scope, m.I("rev"), js, func() {})
	}
	status := "done"
	if db.Int("SELECT COUNT(*) FROM jobs WHERE making_id=? AND status IN ('failed','doubt')", id) > 0 {
		status = "failed"
		if say == "" {
			say = "Some requests did not end well."
		}
	}
	if say != "" {
		status = "failed"
	} else if halt {
		status = "stopped"
	}
	s.finish(id, status, say)
}

// out reports whether a node waits for a request that somebody else has sent.
func out(v *sheet.View) bool {
	for _, n := range v.Nodes {
		for _, t := range n.Takes {
			if t.State == "out" {
				return true
			}
			for _, r := range t.Rows {
				if r.State == "out" {
					return true
				}
			}
		}
	}
	return false
}

func (s *service) finish(id int64, status, say string) {
	m, _ := s.a.DB.One("SELECT * FROM makings WHERE id=?", id)
	if m == nil {
		return
	}
	if m.I("fill_id") > 0 {
		s.filled(m)
	}
	_, _ = s.a.DB.Run("UPDATE makings SET status=?,say=?,ended_at=? WHERE id=?", status, say, platform.Now(), id)
	s.tell(m.I("workspace_id"), m.I("sheet_id"), Row{"making": id, "ended": status, "made": true})
	if m.I("fill_id") == 0 {
		s.settle(m.I("workspace_id"), m.I("sheet_id"))
		if m.I("user_id") > 0 && status != "stopped" {
			name, _ := s.a.DB.One("SELECT name FROM sheets WHERE id=?", m.I("sheet_id"))
			s.a.Notify(m.I("user_id"), If(status == "done", "Finished: ", "Needs a look: ")+platform.Trunc(80, name.S("name")), fmt.Sprintf("/app/makings/%d", id))
		}
	}
}

// resume looks after everything that a stop of the server has left behind.
// Requests that were out are never sent again by themselves, because they may have been paid.
func (s *service) resume() error {
	if _, err := s.a.DB.Run("UPDATE jobs SET status='doubt',say='the server stopped while the request was out',ended_at=? WHERE status='sent'", platform.Now()); err != nil {
		return err
	}
	ms, err := s.a.DB.All("SELECT id FROM makings WHERE status IN ('running','stopping')")
	for _, m := range ms {
		go s.drive(m.I("id"))
	}
	return err
}

// stop lets everything finish that is out already and sends nothing more.
func (s *service) stop(ws, id int64) error {
	n, err := s.a.DB.Changed("UPDATE makings SET status='stopping' WHERE id=? AND workspace_id=? AND status='running'", id, ws)
	if err == nil && n == 0 {
		return userErr("This making has ended already.")
	}
	return err
}

// settleDoubt is the word of a person about a request that nobody knows about. It always counts as paid.
func (s *service) settleDoubt(ws, uid, job int64) error {
	return s.change(ws, uid, func(x *act) error {
		j, err := x.load("jobs", job)
		if err != nil {
			return err
		}
		if j.S("status") != "doubt" {
			return userErr("This request is settled already.")
		}
		x.later(func() {
			s.note(j.S("scope"), j.S("fp"), nil)
			s.tell(ws, j.I("sheet_id"), Row{"made": true})
		})
		return x.Run("UPDATE jobs SET status='dropped',cost=bound WHERE id=?", job)
	})
}

// micro reads a price in dollars as millionths.
func micro(v string) (int64, error) {
	v = strings.TrimPrefix(strings.TrimSpace(v), "$")
	if v == "" {
		return 0, nil
	}
	a, b, _ := strings.Cut(v, ".")
	if len(a) > 6 || len(b) > 6 || a+b == "" || strings.Trim(a+b, "0123456789") != "" {
		return 0, userErr("“%s” is not an amount like 0.15.", platform.Trunc(20, v))
	}
	n, err := strconv.ParseInt("0"+a+b+strings.Repeat("0", 6-len(b)), 10, 64)
	return n, err
}

// dollars writes millionths of a dollar. Small amounts keep the places they need and are rounded up.
func dollars(n any) string {
	v := Row{"n": n}.I("n")
	if v%10000 == 0 || v >= 100_000_000 {
		return fmt.Sprintf("$%d.%02d", v/1_000_000, (v%1_000_000)/10_000)
	}
	v = (v + 99) / 100
	return fmt.Sprintf("$%d.%04d", v/10_000, v%10_000)
}
