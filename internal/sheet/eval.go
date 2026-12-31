package sheet

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// Got is what is known about one request or one piece of heavy work.
type Got struct {
	Value  *Value
	Status string // done, bad, waiting, out, doubt or failed
	Say    string
	ID     int64
	FP     string
}

// Field is one line of the small form of a part or of a public form.
type Field struct {
	Key   string `json:"key"`
	Label string `json:"label"`
	Node  string `json:"node"`
	Set   string `json:"set"`
	Help  string `json:"help,omitempty"`
	Usual string `json:"usual,omitempty"`
}

// Part is one version of a reusable group.
type Part struct {
	ID     int64
	N      int
	Name   string
	Doc    *Doc
	Fields []Field
	Out    string
}

// Env gives the rules access to what lies outside of the sheet.
type Env struct {
	Find  func(fp string) *Got
	Held  func(id int64) *Got
	Part  func(id int64, n int) *Part
	Conn  func(id string) (mark string, kind string) // mark names address and model; empty means there is no such connection
	Avoid []string
	Has   func(pic string) bool
}

// Job is one piece of work that has no result yet.
type Job struct {
	Path, Take, Row string
	N               int // the row, from 1
	FP              string
	Kind            *Kind
	Set             map[string]string
	Pics            []string
	Table           *Value // only for the contact sheet
	Conn            string
	From            []Source
	Title           string
}

// Source names where an input came from.
type Source struct {
	Input string `json:"input"`
	Path  string `json:"node"`
	Title string `json:"title"`
	Hash  string `json:"hash"`
	Kind  string `json:"kind"`
}

// RowView is the state of one row of a node.
type RowView struct {
	Key, State, Say, FP string
	N                   int
	Result              int64
	Out                 Cell
	Kept, Old           bool
}

// TakeView is the state of one version.
type TakeView struct {
	ID, Name, State, Say, FP string
	Value                    *Value
	Result                   int64
	Kept, Old                bool // kept by a person; and made from something else than now
	Rows                     []RowView
	Done, Count              int
	Set                      map[string]string
	From                     []Source
}

// NodeView is the state of a node.
type NodeView struct {
	State, Say string // done, need, out, doubt, failed, bad, unset, waits
	Value      *Value
	Takes      []TakeView
	From       []Source
}

// Later is work that can only be described when the nodes before it are ready.
type Later struct {
	Path, Take, Title, Conn string
	Rows                    int // -1: not known yet
	Out                     int
}

// View is a sheet with all results.
type View struct {
	Nodes map[string]*NodeView
	Need  []*Job
	Later []Later
}

type evaluator struct {
	env   *Env
	v     *View
	bytes int
	steps int
	from  []Source // of the node that is worked out at the moment
}

const (
	maxBytes = 96 << 20
	maxSteps = 60_000
)

var errBig = errors.New("the sheet makes more data than this server allows; use fewer rows or shorter texts")

// Eval works out every node, or only what the given nodes need.
func Eval(d *Doc, env *Env, only ...string) *View {
	e := &evaluator{env: env, v: &View{Nodes: map[string]*NodeView{}}}
	e.doc(d, "", only, 0, e.v.Nodes)
	return e.v
}

func (e *evaluator) doc(d *Doc, prefix string, only []string, depth int, out map[string]*NodeView) {
	var want map[string]bool
	if len(only) > 0 {
		want = d.Before(only...)
	}
	for _, id := range d.Order() {
		if want == nil || want[id] {
			out[id] = e.node(d, d.Nodes[id], prefix, depth, out)
		}
	}
}

// bad is a problem that a person has to solve on this node.
type bad struct{ state, say string }

func (b bad) Error() string { return b.say }

func unset(f string, a ...any) error { return bad{"unset", fmt.Sprintf(f, a...)} }
func wrong(f string, a ...any) error { return bad{"bad", fmt.Sprintf(f, a...)} }

func (e *evaluator) node(d *Doc, n *Node, prefix string, depth int, all map[string]*NodeView) *NodeView {
	k, nv := KindOf(n.Kind), &NodeView{}
	if k == nil {
		nv.State, nv.Say = "bad", "This kind of node is not known."
		return nv
	}
	if k.Key == "note" {
		nv.State = "done"
		return nv
	}
	in, each := map[string]*Value{}, (*Value)(nil)
	waits, known := "", -1
	get := func(key, from string) *Value {
		s, src := all[from], d.Nodes[from]
		if s == nil || src == nil {
			return nil
		}
		if s.Value == nil || s.State != "done" {
			if waits == "" {
				waits = "Waits for “" + src.Title + "”."
				if s.State == "bad" || s.State == "unset" || s.State == "failed" || s.State == "doubt" {
					waits = "“" + src.Title + "” before this one needs a look."
				}
			}
			return nil
		}
		nv.From = append(nv.From, Source{key, prefix + from, src.Title, s.Value.Hash(), s.Value.Kind})
		return s.Value
	}
	for _, key := range slices.Sorted(maps.Keys(n.In)) {
		in[key] = get(key, n.In[key])
	}
	if n.Each != "" {
		if each = get("each", n.Each); each != nil {
			known = len(each.Rows)
		}
	}
	if k.Key == "choose" {
		p := n.Get(nil, "pick")
		switch {
		case len(n.In) == 0:
			nv.State, nv.Say = "unset", "Link the results you want to compare."
		case p == "" || n.In[p] == "":
			nv.State, nv.Say = "unset", "Take one of the inputs."
		case in[p] == nil:
			nv.State, nv.Say = "waits", waits
		default:
			nv.State, nv.Value = "done", in[p]
		}
		nv.Takes = []TakeView{{ID: n.Chosen, State: nv.State, Say: nv.Say, Value: nv.Value, Set: map[string]string{"pick": p}}}
		return nv
	}
	outer := e.from
	e.from = nv.From
	defer func() { e.from = outer }()
	for i := range n.Takes {
		t := &n.Takes[i]
		tv := TakeView{ID: t.ID, Name: t.Name}
		if h := t.Hold[""]; h > 0 && n.Each == "" { // a person kept this result, whatever comes before
			if g := e.env.Held(h); g != nil && g.Value != nil {
				tv.State, tv.Value, tv.Result, tv.Kept, tv.FP = "done", g.Value, g.ID, true, g.FP
				tv.Old = true
				if waits == "" {
					if j, _, err := e.prepare(n, t, k, in, nil, nil, prefix); err == nil && j != nil {
						tv.Old = j.FP != g.FP
					}
				}
				nv.Takes = append(nv.Takes, tv)
				continue
			}
		}
		switch {
		case waits != "":
			tv.State, tv.Say = "waits", waits
			if k.Model != "" {
				e.v.Later = append(e.v.Later, Later{prefix + n.ID, t.ID, n.Title, n.Get(t, "model"), If(n.Each == "", 1, known), int(num(n.Get(t, "most")))})
			}
		case n.Each != "":
			e.rows(n, t, k, in, each, prefix, depth, &tv)
		default:
			e.one(n, t, k, in, nil, nil, prefix+n.ID, 0, "", prefix, depth, &tv)
		}
		tv.From = nv.From
		nv.Takes = append(nv.Takes, tv)
	}
	e.choose(n, k, each, nv)
	if nv.Value != nil {
		if e.bytes += nv.Value.Size(); e.bytes > maxBytes {
			nv.State, nv.Say, nv.Value = "bad", errBig.Error()+".", nil
		}
	}
	return nv
}

// If picks one of two values.
func If[T any](c bool, a, b T) T {
	if c {
		return a
	}
	return b
}

func num(s string) int64 { n, _ := strconv.ParseInt(strings.TrimSpace(s), 10, 64); return n }

// choose takes the version that a person chose, for the node or for a single row.
func (e *evaluator) choose(n *Node, k *Kind, each *Value, nv *NodeView) {
	var c *TakeView
	for i := range nv.Takes {
		if nv.Takes[i].ID == n.Chosen {
			c = &nv.Takes[i]
		}
	}
	nv.State, nv.Say, nv.Value = c.State, c.Say, c.Value
	if each == nil || len(n.Pick) == 0 || len(c.Rows) == 0 {
		return
	}
	v := &Value{Kind: "table", Cols: slices.Clone(c.cols(n, each)), Rows: make([][]Cell, len(each.Rows))}
	state, missing, first := "done", 0, ""
	for i, r := range c.Rows {
		if t := n.Pick[r.Key]; t != "" {
			for j := range nv.Takes {
				if nv.Takes[j].ID == t && len(nv.Takes[j].Rows) == len(c.Rows) {
					r = nv.Takes[j].Rows[i]
				}
			}
		}
		if r.State != "done" {
			if missing++; first == "" || r.State == "bad" {
				first, state = r.Say, r.State
			}
		}
		v.Rows[i] = append(slices.Clone(each.Rows[i]), r.Out)
	}
	if missing > 0 {
		nv.State, nv.Say, nv.Value = state, first, nil
		return
	}
	nv.State, nv.Say, nv.Value = "done", "", v
}

func (t *TakeView) cols(n *Node, each *Value) []string {
	as := strings.TrimSpace(n.Get(nil, "as"))
	if as == "" {
		as = "text"
		if len(t.Rows) > 0 && t.Rows[0].Out.P != "" || t.State != "done" && (KindOf(n.Kind).Gives == "picture") {
			as = "picture"
		}
	}
	return append(slices.Clone(each.Cols), fresh(each.Cols, as))
}

// RowKey names a row by its content, so that a choice stays with it when rows are added or sorted.
func RowKey(r []Cell) string { b, _ := json.Marshal(r); return sum(b)[:12] }

func (e *evaluator) rows(n *Node, t *Take, k *Kind, in map[string]*Value, each *Value, prefix string, depth int, tv *TakeView) {
	if each.Kind != "table" {
		tv.State, tv.Say = "bad", "“For each row” needs a table."
		return
	}
	if len(each.Rows) == 0 {
		tv.State, tv.Say = "unset", "The table has no rows."
		return
	}
	tv.Count, tv.Rows = len(each.Rows), make([]RowView, len(each.Rows))
	rank := map[string]int{"done": 0, "need": 1, "waiting": 2, "out": 3, "waits": 1, "failed": 4, "doubt": 5, "unset": 6, "bad": 7}
	tv.State = "done"
	tables := 0
	for i, row := range each.Rows {
		var one TakeView
		key := RowKey(row)
		if h := t.Hold[key]; h > 0 {
			if g := e.env.Held(h); g != nil && g.Value != nil {
				one = TakeView{State: "done", Value: g.Value, Result: g.ID, Kept: true, FP: g.FP, Old: true}
				if j, _, err := e.prepare(n, t, k, in, each, row, prefix); err == nil && j != nil {
					one.Old = j.FP != g.FP
				}
			}
		}
		if one.State == "" {
			e.one(n, t, k, in, each, row, prefix+n.ID, i+1, key, prefix, depth, &one)
		}
		rv := RowView{Key: key, N: i + 1, State: one.State, Say: one.Say, FP: one.FP, Result: one.Result, Kept: one.Kept, Old: one.Old}
		if one.State == "done" {
			switch one.Value.Kind {
			case "text":
				rv.Out.T = one.Value.Text
			case "picture":
				rv.Out.P = one.Value.Pic
			default:
				tables++
				rv.State, rv.Say = "bad", "This part gives a table; a row can only hold a text or a picture."
			}
			tv.Done++
		}
		if rank[rv.State] > rank[tv.State] {
			tv.State, tv.Say = rv.State, rv.Say
			if rv.State == "bad" || rv.State == "failed" {
				tv.Say = fmt.Sprintf("Row %d: %s", i+1, rv.Say)
			}
		}
		tv.Kept, tv.Old = tv.Kept || rv.Kept, tv.Old || rv.Old
		tv.Rows[i] = rv
	}
	if tv.State == "done" {
		v := &Value{Kind: "table", Rows: make([][]Cell, len(each.Rows))}
		for i, r := range each.Rows {
			v.Rows[i] = append(slices.Clone(r), tv.Rows[i].Out)
		}
		v.Cols = tv.cols(n, each)
		if err := v.fits(); err != nil {
			tv.State, tv.Say = "bad", upper(err.Error())+"."
			return
		}
		tv.Value = v
	}
}

// one makes a single result: for the node, or for one row.
func (e *evaluator) one(n *Node, t *Take, k *Kind, in map[string]*Value, each *Value, row []Cell, path string, no int, key, prefix string, depth int, tv *TakeView) {
	fail := func(err error) {
		var b bad
		if errors.As(err, &b) {
			tv.State, tv.Say = b.state, b.say
		} else {
			tv.State, tv.Say = "bad", upper(err.Error())+"."
		}
	}
	if e.steps++; e.steps > maxSteps || e.bytes > maxBytes {
		fail(errBig)
		return
	}
	if k.Key == "part" {
		if err := e.part(n, t, in, each, row, path+If(key == "", "", "."+key), depth, tv); err != nil {
			fail(err)
		}
		return
	}
	j, v, err := e.prepare(n, t, k, in, each, row, prefix)
	if err == nil && v != nil {
		err = v.fits()
	}
	if err != nil {
		fail(err)
		return
	}
	if j == nil {
		if e.bytes += v.Size(); each == nil {
			e.bytes -= v.Size() // counted once by the caller
		}
		tv.State, tv.Value = "done", v
		return
	}
	j.Path, j.Take, j.Row, j.N, j.Title, j.From = path, t.ID, key, no, n.Title, e.from
	tv.FP, tv.Set = j.FP, j.Set
	g := e.env.Find(j.FP)
	if g == nil {
		tv.State = "need"
		if k.Heavy {
			tv.Say = "Is being made."
		} else {
			tv.Say = "Not made yet."
		}
		e.v.Need = append(e.v.Need, j)
		return
	}
	tv.State, tv.Say, tv.Value, tv.Result = g.Status, g.Say, g.Value, g.ID
	if g.Status == "failed" {
		e.v.Need = append(e.v.Need, j)
	}
}

func (e *evaluator) part(n *Node, t *Take, in map[string]*Value, each *Value, row []Cell, path string, depth int, tv *TakeView) error {
	p := e.env.Part(num(n.Get(t, "part")), int(num(n.Get(t, "v"))))
	if p == nil {
		return wrong("This part does not exist any more.")
	}
	if depth >= 3 {
		return wrong("Parts can stand inside each other three times at most.")
	}
	d := p.Doc.Clone()
	set := map[string]string{}
	for _, f := range p.Fields {
		val, err := fill(n.Get(t, "f_"+f.Key), in, each, row)
		if err != nil {
			return err
		}
		if in[f.Key] != nil && in[f.Key].Kind == "picture" {
			val = in[f.Key].Pic
		}
		m := d.Nodes[f.Node]
		if m == nil {
			return wrong("This part is damaged.")
		}
		if s := KindOf(m.Kind).Setting(f.Set); s != nil && s.Type == "picture" && val == "" {
			if c := lastPic(each, row); c != "" {
				val = c
			}
		}
		set[f.Key] = val
		if val == "" {
			continue // the usual value of the part stays
		}
		if err := KindOf(m.Kind).checkSetting(f.Set, val); err != nil {
			return wrong("%s: %s.", f.Label, err)
		}
		if m.Set == nil {
			m.Set = map[string]string{}
		}
		m.Set[f.Set] = val
		m.literally(f.Set)
	}
	inner := map[string]*NodeView{}
	e.doc(d, path+"/", []string{p.Out}, depth+1, inner)
	o := inner[p.Out]
	if o == nil {
		return wrong("This part is damaged.")
	}
	tv.State, tv.Say, tv.Value, tv.Set = o.State, o.Say, o.Value, set
	if o.State == "waits" {
		// say what is really missing inside
		for _, id := range d.Order() {
			if x := inner[id]; x != nil && x.State != "done" && x.State != "waits" {
				tv.State, tv.Say = x.State, "“"+d.Nodes[id].Title+"” inside: "+x.Say
				break
			}
		}
	}
	return nil
}

func lastPic(each *Value, row []Cell) string {
	for i := len(row) - 1; i >= 0; i-- {
		if row[i].P != "" {
			return row[i].P
		}
	}
	return ""
}

// prepare works out light nodes at once and describes the work of all others.
func (e *evaluator) prepare(n *Node, t *Take, k *Kind, in map[string]*Value, each *Value, row []Cell, prefix string) (*Job, *Value, error) {
	set := map[string]string{}
	for _, s := range k.Settings {
		v := n.Get(t, s.Key)
		if s.Fill && k.Key != "join" && !n.Lit[s.Key] {
			var err error
			if v, err = fill(v, in, each, row); err != nil {
				return nil, nil, err
			}
		}
		set[s.Key] = v
	}
	var pics []string
	if p := k.Port("picture"); p != nil {
		v := in["picture"]
		switch {
		case v != nil && v.Kind == "picture":
			pics = []string{v.Pic}
		case v != nil && v.Kind == "table" && each != nil && v.Hash() == each.Hash(), v == nil && each != nil:
			c := ""
			if name := set["pic_col"]; name != "" {
				i := each.Col(name)
				if i < 0 {
					return nil, nil, unset("The table has no column “%s”.", clip(name, 40))
				}
				c = row[i].P
			} else {
				c = lastPic(each, row)
			}
			if c == "" && k.Key != "write" {
				return nil, nil, unset("This row has no picture.")
			}
			if c != "" {
				pics = []string{c}
			}
		case v != nil && v.Kind == "table":
			return nil, nil, unset("The picture input got a table. Link the table to “for each row” instead.")
		case v != nil:
			return nil, nil, unset("The picture input got a text.")
		case k.Key != "write":
			return nil, nil, unset("Link a picture.")
		}
	}
	delete(set, "pic_col")
	if !k.Heavy && k.Model == "" {
		v, err := light(k, set, in, e.env)
		return nil, v, err
	}
	j := &Job{Kind: k, Set: set, Pics: pics}
	mark := ""
	switch k.Key {
	case "write", "paint":
		if strings.TrimSpace(set["text"]) == "" {
			return nil, nil, unset("Write down the task.")
		}
		if set["model"] == "" {
			return nil, nil, unset("Choose a model connection.")
		}
		m, kind := e.env.Conn(set["model"])
		if m == "" {
			return nil, nil, unset("The model connection is gone or switched off. Choose another one.")
		}
		if kind != k.Model {
			return nil, nil, unset("This connection is not for %ss.", k.Model)
		}
		if k.Key == "write" {
			if o := num(set["most"]); o < 16 || o > 8000 {
				return nil, nil, unset("The longest answer must lie between 16 and 8,000 tokens.")
			}
		}
		mark = m + "#" + strconv.Itoa(t.Round)
		j.Conn = set["model"]
		delete(set, "model")
	case "grid":
		v := in["table"]
		if v == nil {
			return nil, nil, unset("Link a table with pictures.")
		}
		if v.Kind != "table" {
			return nil, nil, unset("The input is not a table.")
		}
		i := -1
		if set["column"] != "" {
			if i = v.Col(set["column"]); i < 0 {
				return nil, nil, unset("The table has no column “%s”.", clip(set["column"], 40))
			}
		} else {
			for _, r := range v.Rows {
				for c := range r {
					if r[c].P != "" {
						i = max(i, c)
					}
				}
			}
		}
		if i >= 0 {
			for _, r := range v.Rows {
				if r[i].P != "" {
					j.Pics = append(j.Pics, r[i].P)
				}
			}
		}
		if len(j.Pics) == 0 {
			return nil, nil, unset("The table has no pictures.")
		}
		if len(j.Pics) > 200 {
			return nil, nil, unset("A contact sheet holds at most 200 pictures.")
		}
		delete(set, "column")
	case "letter":
		if strings.TrimSpace(set["text"]) == "" {
			return nil, nil, unset("Write down the text.")
		}
	}
	b, _ := json.Marshal([]any{k.Key, k.Ver, set, j.Pics, mark})
	j.FP = sum(b)
	return j, nil, nil
}

var holeForm = regexp.MustCompile(`\{\{\s*([^{}]{1,60}?)\s*\}\}`)

// Holes lists the names that a text asks for.
func Holes(s string) (out []string) {
	for _, m := range holeForm.FindAllStringSubmatch(s, -1) {
		if !slices.Contains(out, m[1]) {
			out = append(out, m[1])
		}
	}
	return out
}

// fill puts inputs and columns into a text, once. What is put in is never looked through again.
func fill(s string, in map[string]*Value, each *Value, row []Cell) (string, error) {
	if !strings.Contains(s, "{{") {
		return s, nil
	}
	var err error
	size := len(s)
	names := slices.Sorted(maps.Keys(in))
	out := holeForm.ReplaceAllStringFunc(s, func(m string) string {
		if err != nil {
			return ""
		}
		name, val := holeForm.FindStringSubmatch(m)[1], ""
		if i := find(names, name); i >= 0 && !slices.Contains(fixed, names[i]) && in[names[i]] != nil {
			switch v := in[names[i]]; v.Kind {
			case "text":
				val = v.Text
			case "table":
				val = plain(v)
			default:
				err = unset("“%s” is a picture and cannot stand in a text.", clip(name, 40))
			}
		} else if i := -1; each != nil && func() bool { i = each.Col(name); return i >= 0 }() {
			if row[i].P != "" {
				err = unset("“%s” is a picture and cannot stand in a text.", clip(name, 40))
			}
			val = row[i].T
		} else if each != nil {
			err = unset("There is no input and no column called “%s”.", clip(name, 40))
		} else {
			err = unset("There is no input called “%s”.", clip(name, 40))
		}
		if size += len(val); size > MaxTable {
			err = errors.New("the text would become too long")
			return ""
		}
		return val
	})
	return out, err
}

// plain writes a table as simple lines for a text.
func plain(v *Value) string {
	var b strings.Builder
	b.WriteString(strings.Join(v.Cols, " | "))
	for _, r := range v.Rows {
		b.WriteByte('\n')
		for i, c := range r {
			if i > 0 {
				b.WriteString(" | ")
			}
			b.WriteString(If(c.P != "", "(picture)", c.T))
		}
	}
	return b.String()
}

func upper(s string) string {
	r := []rune(s)
	if len(r) == 0 {
		return s
	}
	return strings.ToUpper(string(r[:1])) + string(r[1:])
}
