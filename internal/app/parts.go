package app

import (
	"errors"
	"slices"
	"strconv"
	"strings"

	"github.com/imranbru99/ai-flow-alternative-source-code/internal/pic"
	"github.com/imranbru99/ai-flow-alternative-source-code/internal/platform"
	"github.com/imranbru99/ai-flow-alternative-source-code/internal/sheet"
)

// asks lists the settings that may become a field of a form.
func asks(d *sheet.Doc) (out []sheet.Field) {
	for _, id := range d.Order() {
		n := d.Nodes[id]
		for _, s := range sheet.KindOf(n.Kind).Settings {
			if !slices.Contains([]string{"line", "long", "number", "choice", "colour", "table", "picture"}, s.Type) || n.Kind == "page" || n.Kind == "note" {
				continue
			}
			out = append(out, sheet.Field{Key: id + "." + s.Key, Label: n.Title + ": " + s.Label, Node: id, Set: s.Key, Usual: n.Get(n.Take(n.Chosen), s.Key)})
		}
	}
	return out
}

// fieldsFrom reads the ticked fields of a form that a person builds.
func fieldsFrom(c *ctx, d *sheet.Doc) ([]sheet.Field, error) {
	var out []sheet.Field
	_ = c.F("x") // reads the form
	for _, f := range asks(d) {
		if !slices.Contains(c.R.Form["field"], f.Key) {
			continue
		}
		if l := c.F("label_" + f.Key); l != "" {
			f.Label = platform.Trunc(80, l)
		}
		f.Label, f.Help = platform.Trunc(80, f.Label), platform.Trunc(200, c.F("help_"+f.Key))
		f.Key = "field" + strconv.Itoa(len(out)+1)
		out = append(out, f)
	}
	if len(out) > 20 {
		return nil, userErr("A form has at most 20 fields.")
	}
	return out, nil
}

// addPart stores a reusable group, as a new part or as the next version of one.
func (x *act) addPart(name, help string, d *sheet.Doc, fields []sheet.Field, out string, part int64) (int64, error) {
	if d.Nodes[out] == nil {
		return 0, userErr("Choose the node whose result the part gives.")
	}
	d = d.Slim(out)
	if err := d.Check(); err != nil {
		return 0, told(err)
	}
	for i := range fields {
		f := &fields[i]
		n := d.Nodes[f.Node]
		if n == nil {
			return 0, userErr("The field “%s” belongs to a node that the result does not need.", f.Label)
		}
		if s := sheet.KindOf(n.Kind).Setting(f.Set); s == nil || slices.Contains([]string{"hidden", "model", "input"}, s.Type) || !strings.HasPrefix(f.Key, "field") || len(f.Key) > 10 {
			return 0, userErr("The field “%s” cannot be used.", platform.Trunc(40, f.Label))
		}
	}
	if len(fields) > 20 {
		return 0, userErr("A part has at most 20 fields.")
	}
	now, n := platform.Now(), int64(1)
	if part == 0 {
		if name = strings.TrimSpace(name); name == "" || len([]rune(name)) > 100 {
			return 0, userErr("Give the part a name of at most 100 signs.")
		}
		if err := x.room("parts", "parts"); err != nil {
			return 0, err
		}
		var err error
		if part, err = x.Insert("parts", Row{"workspace_id": x.ws, "name": name, "help": platform.Trunc(500, help), "user_id": x.uid, "created_at": now, "updated_at": now}); err != nil {
			return 0, err
		}
	} else {
		p, err := x.load("parts", part)
		if err != nil {
			return 0, err
		}
		for _, m := range d.Nodes { // a part never holds itself
			if m.Kind == "part" && x.holds(int64(atoi(m.Get(&m.Takes[0], "part"))), part, 0) {
				return 0, userErr("A part cannot stand inside itself.")
			}
		}
		n = p.I("n") + 1
		if err := x.Run("UPDATE parts SET n=?,updated_at=? WHERE id=?", n, now, part); err != nil {
			return 0, err
		}
	}
	if _, err := x.Insert("part_versions", Row{"part_id": part, "n": n, "doc": d.JSON(), "fields": asJSON(fields), "out": out, "user_id": x.uid, "created_at": now}); err != nil {
		return 0, err
	}
	return part, x.useDoc(d, "part", part)
}

func (x *act) holds(p, wanted int64, depth int) bool {
	if p == wanted || depth > 5 {
		return true
	}
	vs, _ := x.All("SELECT doc FROM part_versions v JOIN parts q ON q.id=v.part_id WHERE q.id=? AND q.workspace_id=?", p, x.ws)
	for _, v := range vs {
		d, err := sheet.Parse(v.S("doc"))
		if err != nil {
			return true
		}
		for _, m := range d.Nodes {
			if m.Kind == "part" && x.holds(int64(atoi(m.Get(&m.Takes[0], "part"))), wanted, depth+1) {
				return true
			}
		}
	}
	return false
}

// swap puts a part in the place of the nodes it was made from.
func swap(d *sheet.Doc, ids []string, out string, part int64, title string, fields []sheet.Field) ([]sheet.Op, error) {
	in := map[string]bool{}
	for _, id := range ids {
		in[id] = true
	}
	o := d.Nodes[out]
	set := map[string]string{"part": strconv.FormatInt(part, 10), "v": "1"}
	for _, f := range fields {
		set["f_"+f.Key] = f.Usual
	}
	nid := newID()
	ops := []sheet.Op{{Do: "add", Node: &sheet.Node{ID: nid, Kind: "part", Title: title, X: o.X, Y: o.Y, Set: set, Takes: []sheet.Take{{ID: "a1"}}, Chosen: "a1"}}}
	for _, id := range d.Order() {
		n := d.Nodes[id]
		if in[id] {
			continue
		}
		link := func(key, from string) error {
			if !in[from] {
				return nil
			}
			if from != out {
				return userErr("“%s” reads “%s”, which is inside of the part. Only the result of the part can be read from outside.", n.Title, d.Nodes[from].Title)
			}
			ops = append(ops, sheet.Op{Do: "link", ID: id, Key: key, To: nid, Was: &from})
			return nil
		}
		for _, key := range sortedKeys(n.In) {
			if err := link(key, n.In[key]); err != nil {
				return nil, err
			}
		}
		if n.Each != "" {
			if err := link("each", n.Each); err != nil {
				return nil, err
			}
		}
	}
	for _, id := range ids {
		ops = append(ops, sheet.Op{Do: "remove", ID: id})
	}
	return ops, nil
}

// outOf names a result that a form shows.
type outOf struct {
	Node  string `json:"node"`
	Label string `json:"label"`
}

type filledOut struct {
	Label string       `json:"label"`
	Value *sheet.Value `json:"value"`
}

// fillForm takes the answers of a stranger and starts the work on them.
func (s *service) fillForm(f Row, c *ctx) (string, error) {
	ws, day := f.I("workspace_id"), platform.Now()-86400
	if s.a.DB.Int("SELECT COUNT(*) FROM fills WHERE form_id=? AND created_at>?", f.I("id"), day) >= f.I("day_most") {
		return "", userErr("This form has been used very often today. Try again tomorrow.")
	}
	if s.a.DB.Int("SELECT COUNT(*) FROM fills WHERE form_id=? AND status='running'", f.I("id")) >= 4 {
		return "", userErr("The form is busy at the moment. Try again in a minute.")
	}
	d, err := sheet.Parse(f.S("doc"))
	if err != nil {
		return "", err
	}
	vals, pics := []Row{}, map[string]*pic.Kept{}
	for _, fd := range from[[]sheet.Field](f.S("fields")) {
		st := sheet.KindOf(d.Nodes[fd.Node].Kind).Setting(fd.Set)
		val := c.F(fd.Key)
		if st.Type == "picture" {
			b, _, err := sentFile(c, fd.Key, 5<<20)
			if err != nil {
				return "", err
			}
			if len(b) == 0 {
				continue // the picture of the sheet stays
			}
			var k *pic.Kept
			if err := pic.Guard(func() (e error) { k, e = pic.Keep(b); return e }); err != nil {
				return "", userErr("%s: %s.", fd.Label, err)
			}
			pics[fd.Key] = k
			vals = append(vals, Row{"label": fd.Label, "value": "(picture)"})
			continue
		}
		if val == "" {
			continue // the usual value stays
		}
		if len(val) > 20000 {
			return "", userErr("%s: the answer is too long.", fd.Label)
		}
		if err := d.FillIn(fd, strings.ReplaceAll(val, "\r\n", "\n")); err != nil {
			return "", userErr("%s: %s.", fd.Label, err)
		}
		vals = append(vals, Row{"label": fd.Label, "value": platform.Trunc(2000, val)})
	}
	token, targets := platform.Token(20), []string{}
	for _, o := range from[[]outOf](f.S("outs")) {
		targets = append(targets, o.Node)
	}
	err = s.change(ws, 0, func(x *act) error {
		w, err := x.One("SELECT status FROM workspaces WHERE id=?", ws)
		if err != nil || w.S("status") != "active" {
			return errors.Join(err, platform.ErrNotFound)
		}
		if err := x.spend("fills"); err != nil {
			return userErr("This form cannot be used at the moment. Please tell the people who sent it to you.")
		}
		id, err := x.Insert("fills", Row{"workspace_id": ws, "form_id": f.I("id"), "token": token, "vals": asJSON(vals), "status": "running", "created_at": platform.Now()})
		if err != nil {
			return err
		}
		for _, fd := range from[[]sheet.Field](f.S("fields")) {
			if k := pics[fd.Key]; k != nil {
				h, err := x.keep(k, "fill", id)
				if err != nil {
					return userErr("The picture could not be kept: %s.", err)
				}
				if err := d.FillIn(fd, h); err != nil {
					return err
				}
			}
		}
		m, err := x.Insert("makings", Row{"workspace_id": ws, "sheet_id": f.I("sheet_id"), "fill_id": id, "scope": fillScope(id), "rev": f.I("rev"), "doc": d.JSON(), "targets": asJSON(targets), "ceiling": f.I("ceiling"), "status": "running", "created_at": platform.Now()})
		x.later(func() { go s.drive(m) })
		return err
	})
	return token, err
}

// filled stores what a person outside gets to see: the named results and nothing else.
func (s *service) filled(m Row) {
	f, _ := s.a.DB.One("SELECT f.outs,f.name,f.id AS form,l.id FROM fills l JOIN forms f ON f.id=l.form_id WHERE l.id=?", m.I("fill_id"))
	if f == nil {
		return
	}
	d, err := sheet.Parse(m.S("doc"))
	if err != nil {
		return
	}
	env, _ := s.env(m.I("workspace_id"), m.I("sheet_id"), m.S("scope"), sheetScope(m.I("sheet_id")))
	v := sheet.Eval(d, env, from[[]string](m.S("targets"))...)
	outs, all, why := []filledOut{}, true, "This could not be made. Please tell the people who sent you the form."
	for _, o := range from[[]outOf](f.S("outs")) {
		n := v.Nodes[o.Node]
		if n == nil || n.Value == nil {
			all = false
			continue
		}
		outs = append(outs, filledOut{o.Label, n.Value})
	}
	if !all {
		for _, id := range d.Order() { // a problem with the answers themselves may be told
			if n := v.Nodes[id]; n != nil && n.State == "bad" {
				why = n.Say
				break
			}
		}
	}
	_ = s.change(m.I("workspace_id"), 0, func(x *act) error {
		for _, o := range outs {
			for _, h := range o.Value.Pics() {
				if err := x.use(h, "fill", m.I("fill_id")); err != nil {
					return err
				}
			}
		}
		return x.Run("UPDATE fills SET status=?,say=?,outs=?,ended_at=? WHERE id=?", If(all, "done", "failed"), If(all, "", why), asJSON(outs), platform.Now(), m.I("fill_id"))
	})
}

// forget removes old answers of forms with their results and pictures.
func (s *service) forget(q string, args ...any) {
	rs, _ := s.a.DB.All("SELECT l.id,l.workspace_id FROM fills l JOIN forms f ON f.id=l.form_id WHERE "+q, args...)
	for _, r := range rs {
		_ = s.change(r.I("workspace_id"), 0, func(x *act) error {
			for _, q := range []string{"DELETE FROM asset_use WHERE kind='fill' AND ref=?1", "UPDATE jobs SET title='',path='' WHERE making_id IN (SELECT id FROM makings WHERE fill_id=?1)", "UPDATE makings SET doc='{}' WHERE fill_id=?1", "DELETE FROM fills WHERE id=?1"} {
				if err := x.Run(q, r.I("id")); err != nil {
					return err
				}
			}
			return x.Run("DELETE FROM results WHERE scope=?", fillScope(r.I("id")))
		})
	}
}

func (s *service) tidy() {
	s.forget("l.status<>'running' AND l.created_at < ? - f.keep_days*86400", platform.Now())
	s.purge()
}

// page is one page of a presentation. It is frozen when it is shared.
type page struct {
	Title string       `json:"title"`
	Value *sheet.Value `json:"value"`
}

func (s *service) pages(ws int64, r Row) ([]page, []string, error) {
	v, err := s.look(ws, r)
	if err != nil {
		return nil, nil, err
	}
	out, open := []page{}, []string{}
	for _, id := range v.doc.Show {
		n, nv := v.doc.Nodes[id], v.view.Nodes[id]
		if n == nil || nv == nil {
			continue
		}
		if n.Kind == "note" {
			out = append(out, page{n.Title, sheet.Text(n.Set["text"])})
			continue
		}
		if nv.Value == nil {
			open = append(open, n.Title)
			continue
		}
		val := nv.Value
		if len(val.Rows) > 300 {
			val = &sheet.Value{Kind: val.Kind, Cols: val.Cols, Rows: val.Rows[:300]}
		}
		out = append(out, page{n.Title, val})
	}
	return out, open, nil
}
