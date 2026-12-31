package app

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/imranbru99/ai-flow-alternative-source-code/internal/platform"
	"github.com/imranbru99/ai-flow-alternative-source-code/internal/sheet"
)

const standEvery = 40 // a full copy of the sheet is stored after so many changes

func sheetScope(id int64) string { return "s" + strconv.FormatInt(id, 10) }
func fillScope(id int64) string  { return "f" + strconv.FormatInt(id, 10) }

func asJSON(v any) string { b, _ := json.Marshal(v); return string(b) }

func from[T any](s string) (v T) { _ = json.Unmarshal([]byte(s), &v); return v }

func short(s string) string { h := sha256.Sum256([]byte(s)); return hex.EncodeToString(h[:8]) }

// newID makes a number for a node or a version.
func newID() string { return "n" + platform.Token(5) }

// addSheet stores a new sheet. The state before the first change is kept like every other one.
func (x *act) addSheet(name string, d *sheet.Doc) (int64, error) {
	if name = strings.TrimSpace(name); name == "" || len([]rune(name)) > 120 {
		return 0, userErr("Give the sheet a name of at most 120 signs.")
	}
	if err := x.room("sheets", "sheets"); err != nil {
		return 0, err
	}
	if err := d.Check(); err != nil {
		return 0, told(err)
	}
	now := platform.Now()
	id, err := x.Insert("sheets", Row{"workspace_id": x.ws, "name": name, "doc": d.JSON(), "user_id": x.uid, "created_at": now, "updated_at": now})
	if err != nil {
		return 0, err
	}
	if _, err := x.Insert("stands", Row{"sheet_id": id, "rev": 0, "doc": d.JSON()}); err != nil {
		return 0, err
	}
	return id, x.useDoc(d, "sheet", id)
}

// useDoc remembers which pictures a stored sheet needs, so that they are not cleaned away.
func (x *act) useDoc(d *sheet.Doc, kind string, ref int64) error {
	for _, n := range d.Nodes {
		k := sheet.KindOf(n.Kind)
		if k == nil {
			continue
		}
		look := []string{n.Set["file"]}
		for key, v := range n.Set { // fields of parts can hold pictures
			if strings.HasPrefix(key, "f_") {
				look = append(look, v)
			}
		}
		for _, t := range n.Takes {
			look = append(look, t.Set["file"])
		}
		for _, h := range look {
			if len(h) != 32 {
				continue
			}
			if err := x.use(h, kind, ref); err != nil {
				return err
			}
		}
	}
	return nil
}

func (x *act) use(hash, kind string, ref int64) error {
	return x.Run("INSERT OR IGNORE INTO asset_use(workspace_id,hash,kind,ref) SELECT workspace_id,hash,?,? FROM assets WHERE workspace_id=? AND hash=?", kind, ref, x.ws, hash)
}

// mine refuses changes that point to things of other workspaces.
func (x *act) mine(sheetID int64, d *sheet.Doc, o sheet.Op) error {
	check := func(kind string, set map[string]string) error {
		k := sheet.KindOf(kind)
		if k == nil {
			return nil // refused by the rules of the sheet
		}
		for key, v := range set {
			s := k.Setting(key)
			if s == nil || v == "" {
				continue
			}
			switch {
			case s.Type == "picture" && x.Int("SELECT COUNT(*) FROM assets WHERE workspace_id=? AND hash=?", x.ws, v) == 0:
				return userErr("This picture is not one of yours.")
			case s.Type == "model" && v != "server" && x.Int("SELECT COUNT(*) FROM connections WHERE workspace_id=? AND id=?", x.ws, v) == 0:
				return userErr("This model connection does not exist.")
			case kind == "part" && key == "part" && x.Int("SELECT COUNT(*) FROM parts WHERE workspace_id=? AND id=?", x.ws, v) == 0:
				return userErr("This part does not exist.")
			}
		}
		return nil
	}
	held := func(t *sheet.Take, node string) error {
		for _, id := range t.Hold {
			if x.Int("SELECT COUNT(*) FROM results WHERE id=? AND sheet_id=? AND path=? AND status='done'", id, sheetID, node) == 0 {
				return userErr("This result does not belong to the node.")
			}
		}
		return nil
	}
	node := func(n *sheet.Node) error {
		if err := check(n.Kind, n.Set); err != nil {
			return err
		}
		for i := range n.Takes {
			if err := errors.Join(check(n.Kind, n.Takes[i].Set), held(&n.Takes[i], n.ID)); err != nil {
				return userErr("%s", strings.Split(err.Error(), "\n")[0])
			}
		}
		return nil
	}
	switch {
	case o.Node != nil && (o.Do == "add" || o.Do == "restore"):
		return node(o.Node)
	case o.T != nil && o.Do == "take+" && d.Nodes[o.ID] != nil:
		return errors.Join(check(d.Nodes[o.ID].Kind, o.T.Set), held(o.T, o.ID))
	case o.Do == "set" && d.Nodes[o.ID] != nil:
		return check(d.Nodes[o.ID].Kind, map[string]string{o.Key: o.To})
	case o.Do == "hold" && o.N != 0:
		return held(&sheet.Take{Hold: map[string]int64{o.Key: o.N}}, o.ID)
	case o.Do == "doc" && o.Doc != nil:
		for _, n := range o.Doc.Nodes {
			if n == nil {
				return userErr("The sheet is damaged.")
			}
			if err := node(n); err != nil {
				return err
			}
		}
	}
	return nil
}

type edit struct {
	rev   int64
	moves []sheet.Op
	only  bool // nothing but places and titles has changed
}

// alter makes several small changes as one step. Either all of them happen or none.
func (x *act) alter(id int64, ops []sheet.Op, say, way string, undoes int64) (*edit, error) {
	r, err := x.load("sheets", id)
	if err != nil {
		return nil, err
	}
	if r.S("status") != "open" {
		return nil, userErr("This sheet is archived. Bring it back before you change it.")
	}
	if len(ops) == 0 || len(ops) > 2*sheet.MaxNodes {
		return nil, userErr("There is nothing to change.")
	}
	d, err := sheet.Parse(r.S("doc"))
	if err != nil {
		return nil, err
	}
	e := &edit{rev: r.I("rev") + 1, only: true}
	var back []sheet.Op
	for _, o := range ops {
		if err := x.mine(id, d, o); err != nil {
			return nil, err
		}
		u, err := d.Apply(o)
		if err != nil {
			var c *sheet.Conflict
			if errors.As(err, &c) {
				return nil, c
			}
			return nil, told(err)
		}
		back = append(u, back...)
		if o.Do == "move" {
			e.moves = append(e.moves, sheet.Op{ID: o.ID, X: o.X, Y: o.Y})
		} else {
			e.only = false
		}
	}
	js := d.JSON()
	if len(js) > 12<<20 {
		return nil, userErr("The sheet would become larger than 12 MB. Use fewer or smaller tables.")
	}
	now := platform.Now()
	if err := x.Run("UPDATE sheets SET doc=?,rev=?,updated_at=? WHERE id=?", js, e.rev, now, id); err != nil {
		return nil, err
	}
	if _, err := x.Insert("edits", Row{"sheet_id": id, "rev": e.rev, "user_id": x.uid, "say": platform.Trunc(200, say), "ops": asJSON(ops), "back": asJSON(back), "way": way, "undoes": undoes, "created_at": now}); err != nil {
		return nil, err
	}
	if e.rev%standEvery == 0 {
		if _, err := x.Insert("stands", Row{"sheet_id": id, "rev": e.rev, "doc": js}); err != nil {
			return nil, err
		}
	}
	if !e.only {
		if err := x.useDoc(d, "sheet", id); err != nil {
			return nil, err
		}
	}
	ws, uid := x.ws, x.uid
	x.later(func() {
		x.s.tell(ws, id, Row{"rev": e.rev, "by": uid, "moves": e.moves, "only": e.only})
		if !e.only {
			x.s.settle(ws, id)
		}
	})
	return e, nil
}

// tell informs everybody in the workspace who has this sheet open.
func (s *service) tell(ws, id int64, r Row) {
	r["id"] = id
	s.a.Hub.Publish(fmt.Sprintf("ws:%d", ws), "sheet", r)
}

// describe says in words what a step did.
func describe(d *sheet.Doc, ops []sheet.Op) string {
	name := func(id string) string {
		if n := d.Nodes[id]; n != nil {
			return "“" + platform.Trunc(40, n.Title) + "”"
		}
		return "a node"
	}
	if len(ops) == 0 {
		return ""
	}
	o := ops[0]
	key := func() string {
		if n := d.Nodes[o.ID]; n != nil {
			if st := sheet.KindOf(n.Kind).Setting(o.Key); st != nil {
				return strings.ToLower(st.Label[:1]) + st.Label[1:]
			}
		}
		return o.Key
	}
	var t string
	switch o.Do {
	case "add":
		if o.Node != nil {
			t = "Added “" + platform.Trunc(40, o.Node.Title) + "”"
		}
	case "remove":
		t = "Removed " + name(o.ID)
	case "move":
		t = "Moved " + name(o.ID)
	case "name":
		t = "Renamed " + name(o.ID)
	case "set", "unset":
		t = "Changed “" + key() + "” of " + name(o.ID)
	case "link":
		t = If(o.To == "", "Unlinked ", "Linked ") + name(o.ID)
	case "take+":
		t = "Added a version of " + name(o.ID)
	case "take-":
		t = "Removed a version of " + name(o.ID)
	case "takename":
		t = "Renamed a version of " + name(o.ID)
	case "round":
		t = "Asked for a new round of " + name(o.ID)
	case "hold":
		t = If(o.N == 0, "Let go a kept result of ", "Kept a result of ") + name(o.ID)
	case "choose":
		t = "Chose a version of " + name(o.ID)
	case "pick":
		t = "Chose a version for a row of " + name(o.ID)
	case "show":
		t = "Changed the presentation"
	case "doc":
		t = "Returned to an earlier state"
	}
	if len(ops) > 1 {
		t += fmt.Sprintf(" and %d more", len(ops)-1)
	}
	return t
}

// If picks one of two values.
func If[T any](c bool, a, b T) T { return sheet.If(c, a, b) }

// change makes a step of a person.
func (s *service) edit(ws, uid, id int64, ops []sheet.Op) (*edit, error) {
	for _, o := range ops {
		if slices.Contains([]string{"restore", "doc"}, o.Do) || o.Do == "remove" && o.Node != nil {
			return nil, userErr("This change is not allowed from outside.")
		}
	}
	return s.step(ws, uid, id, ops, false)
}

// step makes changes. The text of a web page only comes from reading it, so a change from outside may not write it.
func (s *service) step(ws, uid, id int64, ops []sheet.Op, own bool) (e *edit, err error) {
	err = s.change(ws, uid, func(x *act) error {
		r, err := x.load("sheets", id)
		if err != nil {
			return err
		}
		d, err := sheet.Parse(r.S("doc"))
		if err != nil {
			return err
		}
		for _, o := range ops {
			n := d.Nodes[o.ID]
			if own {
				break
			}
			if o.Do == "set" && n != nil && n.Kind == "page" && o.Key != "address" || o.Do == "add" && o.Node != nil && o.Node.Kind == "page" && o.Node.Set["text"]+o.Node.Set["read_at"] != "" || o.T != nil && (o.T.Set["text"] != "" && n != nil && n.Kind == "page") {
				return userErr("The text of a web page comes from reading the page.")
			}
		}
		e, err = x.alter(id, ops, describe(d, ops), "edit", 0)
		return err
	})
	return e, err
}

// undo takes back the last own step of a person, also if others have worked on other things since.
// It refuses if somebody has changed the same thing.
func (s *service) undo(ws, uid, id int64, redo bool) (e *edit, err error) {
	err = s.change(ws, uid, func(x *act) error {
		r, err := x.load("sheets", id)
		if err != nil {
			return err
		}
		q := "SELECT * FROM edits WHERE sheet_id=? AND user_id=? AND way='edit' AND undone=0 ORDER BY id DESC LIMIT 1"
		if redo { // only until the person does something new
			q = "SELECT * FROM edits e WHERE sheet_id=? AND user_id=? AND way='undo' AND undone=0 AND NOT EXISTS(SELECT 1 FROM edits n WHERE n.sheet_id=e.sheet_id AND n.user_id=e.user_id AND n.way='edit' AND n.id>e.id) ORDER BY id DESC LIMIT 1"
		}
		old, err := x.One(q, id, uid)
		if err != nil {
			return err
		}
		if old == nil {
			return platform.UserError(If(redo, "There is nothing to do again.", "There is nothing of yours to undo."))
		}
		ops := from[[]sheet.Op](old.S("back"))
		if len(ops) > 0 && ops[0].Do == "doc" && r.I("rev") != old.I("rev") {
			return userErr("The sheet was changed after the return to an earlier state. Choose the state you want in the history.")
		}
		say := strings.TrimPrefix(strings.TrimPrefix(old.S("say"), "Undid: "), "Did again: ")
		if e, err = x.alter(id, ops, If(redo, "Did again: ", "Undid: ")+say, If(redo, "redo", "undo"), old.I("id")); err != nil {
			return err
		}
		if err := x.Run("UPDATE edits SET undone=? WHERE id=?", e.rev, old.I("id")); err != nil {
			return err
		}
		if redo { // the step itself can be undone once more
			return x.Run("UPDATE edits SET undone=0 WHERE id=?", old.I("undoes"))
		}
		return nil
	})
	return e, err
}

// docAt rebuilds the sheet as it was after a step.
func (s *service) docAt(id, rev int64) (*sheet.Doc, error) {
	st, err := s.a.DB.One("SELECT rev,doc FROM stands WHERE sheet_id=? AND rev<=? ORDER BY rev DESC LIMIT 1", id, rev)
	if err != nil || st == nil {
		return nil, errors.Join(err, If(st == nil, platform.ErrNotFound, nil))
	}
	d, err := sheet.Parse(st.S("doc"))
	if err != nil {
		return nil, err
	}
	es, err := s.a.DB.All("SELECT rev,ops FROM edits WHERE sheet_id=? AND rev>? AND rev<=? ORDER BY rev", id, st.I("rev"), rev)
	if err != nil {
		return nil, err
	}
	if int64(len(es)) != rev-st.I("rev") {
		return nil, platform.ErrNotFound
	}
	for _, e := range es {
		for _, o := range from[[]sheet.Op](e.S("ops")) {
			if _, err := d.Apply(o); err != nil {
				return nil, fmt.Errorf("sheet %d cannot be rebuilt at step %d: %w", id, e.I("rev"), err)
			}
		}
	}
	return d, nil
}

// goBack makes an earlier state the present one. The steps in between stay in the history.
func (s *service) goBack(ws, uid, id, rev int64) error {
	d, err := s.docAt(id, rev)
	if err != nil {
		return err
	}
	return s.change(ws, uid, func(x *act) error {
		// connections, parts and pictures that are gone by now must not stop the return
		for _, n := range d.Nodes {
			clean := func(set map[string]string) {
				if v := set["model"]; v != "" && v != "server" && x.Int("SELECT COUNT(*) FROM connections WHERE workspace_id=? AND id=?", x.ws, v) == 0 {
					set["model"] = ""
				}
				if v := set["part"]; v != "" && x.Int("SELECT COUNT(*) FROM parts WHERE workspace_id=? AND id=?", x.ws, v) == 0 {
					set["part"] = ""
				}
			}
			clean(n.Set)
			for i := range n.Takes {
				clean(n.Takes[i].Set)
			}
		}
		_, err := x.alter(id, []sheet.Op{{Do: "doc", Doc: d}}, fmt.Sprintf("Returned to step %d", rev), "edit", 0)
		return err
	})
}

// lately limits how often something small happens, such as a moving pointer.
func (s *service) lately(key string, every time.Duration) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := time.Now()
	if len(s.moved) > 5000 {
		clear(s.moved)
	}
	if now.Sub(s.moved[key]) < every {
		return false
	}
	s.moved[key] = now
	return true
}
