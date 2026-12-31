package app

import (
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/imranbru99/ai-flow-alternative-source-code/internal/platform"
	"github.com/imranbru99/ai-flow-alternative-source-code/internal/sheet"
)

func norm(s string) string {
	return strings.ReplaceAll(strings.ReplaceAll(s, "\r\n", "\n"), "\r", "\n")
}

// option is one line of a selection.
type option struct{ ID, Title string }

type settingRow struct {
	sheet.Setting
	Value, Was string
	Own        bool
	Choices    []option
}

type inputRow struct {
	Key, Label, Help, From string
	Free                   bool
}

// table is a cut-out of a table for a page.
type table struct {
	Cols       []string
	Rows       [][]sheet.Cell
	More, From int
}

func cutTable(v *sheet.Value, from, n int) table {
	from = min(max(from, 0), len(v.Rows))
	to := min(from+n, len(v.Rows))
	return table{v.Cols, v.Rows[from:to], len(v.Rows) - to, from}
}

// shown prepares a value for a page.
func shown(v *sheet.Value, rows int) Row {
	if v == nil {
		return nil
	}
	r := Row{"Kind": v.Kind, "Text": v.Text, "Pic": v.Pic}
	if v.Kind == "table" {
		r["Table"], r["Count"] = cutTable(v, 0, rows), len(v.Rows)
	}
	return r
}

func columnsOf(v *seen, n *sheet.Node) []string {
	var out []string
	for _, src := range append([]string{n.Each}, n.In["table"], n.In["text"]) {
		if nv := v.view.Nodes[src]; nv != nil && nv.Value != nil {
			for _, c := range nv.Value.Cols {
				if !slices.Contains(out, c) {
					out = append(out, c)
				}
			}
		}
	}
	return out
}

// nodeData collects everything that the page of a node shows.
func (s *service) nodeData(c *ctx, r Row, nid string) (Row, error) {
	v, err := s.look(c.WSID(), r)
	if err != nil {
		return nil, err
	}
	past := c.F("rev") != ""
	if past { // the node as it was after an earlier step
		rev := Row{"n": c.F("rev")}.I("n")
		d, err := s.docAt(r.I("id"), rev)
		if err != nil {
			return nil, err
		}
		env, _ := s.env(c.WSID(), r.I("id"), sheetScope(r.I("id")))
		v = &seen{rev: rev, doc: d, view: sheet.Eval(d, env)}
	}
	n := v.doc.Nodes[nid]
	if n == nil {
		return nil, platform.ErrNotFound
	}
	k, nv := sheet.KindOf(n.Kind), v.view.Nodes[nid]
	id := r.I("id")
	take := c.F("take")
	t := n.Take(take)
	if t == nil {
		take = ""
	}
	data := Row{"Title": n.Title, "Sheet": r, "N": n, "K": k, "State": nv.State, "Say": nv.Say, "Take": take, "Part": c.F("part") != "", "Shown": slices.Contains(v.doc.Show, nid), "Edit": c.Can("editor") && r.S("status") == "open" && !past, "Past": past, "Rev": v.rev}

	var sets []settingRow
	for _, st := range k.Settings {
		if st.Type == "hidden" {
			continue
		}
		row := settingRow{Setting: st, Value: norm(n.Get(t, st.Key))}
		row.Was = short(row.Value)
		if t != nil {
			_, row.Own = t.Set[st.Key]
		}
		switch st.Type {
		case "model":
			for _, cid := range sortedKeys(s.conns(c.WSID())) {
				if cn := s.conns(c.WSID())[cid]; cn.Kind == k.Model {
					row.Choices = append(row.Choices, option{cid, cn.Name + " (" + cn.Model + ")"})
				}
			}
		case "column":
			for _, col := range columnsOf(v, n) {
				row.Choices = append(row.Choices, option{col, col})
			}
		case "input":
			for _, key := range sortedKeys(n.In) {
				row.Choices = append(row.Choices, option{key, key + ": " + v.doc.Nodes[n.In[key]].Title})
			}
		}
		sets = append(sets, row)
	}
	if k.Key == "part" {
		if p := s.part(c.WSID(), int64(atoi(n.Get(t, "part"))), atoi(n.Get(t, "v"))); p != nil {
			for _, f := range p.Fields {
				st := *sheet.KindOf(p.Doc.Nodes[f.Node].Kind).Setting(f.Set)
				if st.Type == "picture" {
					continue // comes through an input
				}
				st.Key, st.Label, st.Help = "f_"+f.Key, f.Label, f.Help+If(f.Usual != "", " Usual: "+platform.Trunc(60, f.Usual), "")
				val := norm(n.Get(t, st.Key))
				if st.Type == "choice" || st.Type == "colour" {
					st.Type = "line" // may hold {{names}}
				}
				sets = append(sets, settingRow{Setting: st, Value: val, Was: short(val)})
			}
			data["PartOf"] = Row{"ID": p.ID, "Name": p.Name, "V": p.N, "Newest": s.a.DB.Int("SELECT n FROM parts WHERE id=?", p.ID)}
			for _, f := range p.Fields {
				if sheet.KindOf(p.Doc.Nodes[f.Node].Kind).Setting(f.Set).Type == "picture" {
					data["PicFields"] = append(If(data["PicFields"] == nil, []sheet.Field{}, nil2(data["PicFields"])), f)
				}
			}
		}
	}
	data["Settings"] = sets
	if k.Rows && n.Each != "" {
		as := norm(n.Get(nil, "as"))
		data["As"] = Row{"Value": as, "Was": short(as)}
	}

	var ins []inputRow
	for _, p := range k.Ports {
		ins = append(ins, inputRow{Key: p.Key, Label: p.Label, Help: p.Help, From: n.In[p.Key]})
	}
	if k.Rows {
		ins = append(ins, inputRow{Key: "each", Label: "For each row of", Help: "Optional: one result for every row of this table.", From: n.Each})
	}
	for _, key := range sortedKeys(n.In) {
		if k.Port(key) == nil {
			ins = append(ins, inputRow{Key: key, Label: key, From: n.In[key], Free: true})
		}
	}
	data["Inputs"] = ins
	var opts []option
	for _, oid := range v.doc.Order() {
		if o := v.doc.Nodes[oid]; o.Kind != "note" && !v.doc.Before(oid)[nid] {
			opts = append(opts, option{oid, o.Title})
		}
	}
	data["Options"] = opts

	var takes []Row
	pageNo := max(1, atoi(c.F("page")))
	rowsFrom := (pageNo - 1) * 25
	for i, tv := range nv.Takes {
		if n.Take(tv.ID) == nil {
			continue
		}
		takes = append(takes, Row{"ID": tv.ID, "Name": takeName(n, tv.ID), "Own": n.Takes[i].Name, "Chosen": tv.ID == n.Chosen, "State": tv.State, "Say": tv.Say, "Val": shown(tv.Value, 25), "Kept": tv.Kept, "Old": tv.Old, "Result": tv.Result, "Done": tv.Done, "Count": tv.Count, "Round": n.Takes[i].Round, "HoldID": n.Takes[i].Hold[""], "Differs": len(n.Takes[i].Set) > 0, "FP": tv.FP})
	}
	data["Takes"] = takes
	if len(nv.Takes) > 0 && nv.Takes[0].Count > 0 {
		total := nv.Takes[0].Count
		var rows []Row
		each := v.view.Nodes[n.Each]
		for i := rowsFrom; i < min(rowsFrom+25, total); i++ {
			var cells []Row
			key := nv.Takes[0].Rows[i].Key
			for _, tv := range nv.Takes {
				if len(tv.Rows) == total {
					rv := tv.Rows[i]
					cells = append(cells, Row{"Take": tv.ID, "Name": takeName(n, tv.ID), "State": rv.State, "Say": rv.Say, "Text": rv.Out.T, "Pic": rv.Out.P, "Result": rv.Result, "Kept": rv.Kept, "Old": rv.Old, "Chosen": If(n.Pick[key] == "", n.Chosen, n.Pick[key]) == tv.ID})
				}
			}
			first := ""
			if each != nil && each.Value != nil && i < len(each.Value.Rows) {
				for _, cl := range each.Value.Rows[i] {
					if cl.T != "" {
						first = platform.Trunc(60, cl.T)
						break
					}
				}
			}
			rows = append(rows, Row{"No": i + 1, "Key": key, "First": first, "Cells": cells, "Pick": n.Pick[key]})
		}
		data["Rows"], data["RowCount"], data["Page"], data["Prev"], data["Next"], data["More"] = rows, total, pageNo, pageNo-1, pageNo+1, total > pageNo*25
	}
	data["From"] = nv.From
	if past {
		return data, nil
	}
	cs, err := s.a.DB.All("SELECT m.*,u.name AS who FROM comments m JOIN users u ON u.id=m.user_id WHERE m.sheet_id=? AND m.node=? ORDER BY m.id", id, nid)
	if err != nil {
		return nil, err
	}
	data["Comments"] = cs
	if k.Model != "" && n.Each == "" {
		rs, err := s.a.DB.All("SELECT id,take,value,cost,origin,created_at FROM results WHERE sheet_id=? AND scope=? AND path=? AND row='' AND status='done' ORDER BY id DESC LIMIT 12", id, sheetScope(id), nid)
		if err != nil {
			return nil, err
		}
		for _, e := range rs {
			val := from[sheet.Value](e.S("value"))
			e["Val"] = shown(&val, 5)
			e["Name"] = takeName(n, e.S("take"))
		}
		data["Earlier"] = rs
	}
	return data, nil
}

func nil2(v any) []sheet.Field { f, _ := v.([]sheet.Field); return f }

func (s *service) renderNode(c *ctx, r Row, nid string, more Row) error {
	data, err := s.nodeData(c, r, nid)
	if err != nil {
		return err
	}
	for k, v := range more {
		data[k] = v
	}
	return c.Render("node", data)
}

// nodePost carries out what a person does on the page of a node, with or without the canvas.
func (s *service) nodePost(c *ctx) error {
	r, err := s.sheet(c)
	if err != nil {
		return err
	}
	id, nid := r.I("id"), c.R.PathValue("node")
	d, err := sheet.Parse(r.S("doc"))
	if err != nil {
		return err
	}
	n := d.Nodes[nid]
	if n == nil {
		return platform.ErrNotFound
	}
	self := fmt.Sprintf("/app/sheets/%d/nodes/%s", id, nid)
	msg, own := "Saved.", false
	var ops []sheet.Op
	take := c.F("take")
	t := n.Take(take)
	switch c.F("do") {
	case "save":
		ops, err = saveOps(c, n, t)
		msg = If(len(ops) == 0, "Nothing was changed.", "Saved.")
	case "link":
		key := c.F("name")
		now := n.In[key]
		if now != "" {
			return userErr("There is an input called “%s” already.", platform.Trunc(40, key))
		}
		ops, msg = []sheet.Op{{Do: "link", ID: nid, Key: key, To: c.F("from"), Was: &now}}, "Input added. Write {{"+platform.Trunc(40, key)+"}} where it belongs."
	case "choose":
		ops, msg = []sheet.Op{{Do: "choose", ID: nid, To: take, Was: ptr(c.F("was"))}}, "Chosen."
	case "pick":
		ops, msg = []sheet.Op{{Do: "pick", ID: nid, Key: c.F("row"), To: take, Was: ptr(c.F("was"))}}, "Chosen for this row."
	case "another":
		b := n.Take(n.Chosen)
		round := 0
		for _, x := range n.Takes {
			round = max(round, x.Round+1)
		}
		nt := sheet.Take{ID: newID(), Set: map[string]string{}}
		for k, v := range b.Set {
			nt.Set[k] = v
		}
		if sheet.KindOf(n.Kind).Model != "" {
			nt.Round = round
		}
		ops, msg = []sheet.Op{{Do: "take+", ID: nid, T: &nt}}, "Version added. Change what should be different."
		self += "?take=" + nt.ID
	case "drop":
		ops, msg = []sheet.Op{{Do: "take-", ID: nid, Take: take}}, "Version removed."
	case "takename":
		ops = []sheet.Op{{Do: "takename", ID: nid, Take: take, To: platform.Trunc(60, c.F("name")), Was: ptr(c.F("was"))}}
	case "common":
		ops = []sheet.Op{{Do: "unset", ID: nid, Take: take, Key: c.F("key"), Was: ptr(n.Get(t, c.F("key")))}}
		self += "?take=" + take
	case "round":
		if t == nil {
			return platform.ErrNotFound
		}
		ops, msg = []sheet.Op{{Do: "round", ID: nid, Take: take, To: strconv.Itoa(t.Round + 1), Was: ptr(c.F("was"))}}, "A new round is ready. The result so far stays under “Earlier results”."
	case "hold", "letgo":
		if t == nil {
			return platform.ErrNotFound
		}
		to := Row{"n": c.F("result")}.I("n")
		if c.F("do") == "letgo" {
			to = 0
		}
		ops, msg = []sheet.Op{{Do: "hold", ID: nid, Take: take, Key: c.F("row"), N: to, Was: ptr(c.F("was"))}}, If(to == 0, "The node follows its inputs again.", "This result is kept until you let it go.")
	case "remove":
		if _, err := s.edit(c.WSID(), c.UID(), id, []sheet.Op{{Do: "remove", ID: nid}}); err != nil {
			return err
		}
		if c.F("part") != "" {
			return c.JSON(200, Row{"gone": true})
		}
		return c.Go(fmt.Sprintf("/app/sheets/%d/list", id), "Removed. You can undo this.")
	case "copy":
		m := *n
		m.ID, m.X, m.Y, m.Title = newID(), n.X+40, n.Y+40, platform.Trunc(110, n.Title)+" (copy)"
		m.Takes = slices.Clone(n.Takes)
		for i := range m.Takes {
			m.Takes[i].Hold = nil // a result belongs to the node it was made for
		}
		ops, msg, own = []sheet.Op{{Do: "add", Node: &m}}, "Copied.", true
		self = fmt.Sprintf("/app/sheets/%d/nodes/%s", id, m.ID)
		nid = m.ID
	case "show":
		list := slices.DeleteFunc(slices.Clone(d.Show), func(x string) bool { return x == nid })
		if len(list) == len(d.Show) {
			list = append(list, nid)
		}
		ops, msg = []sheet.Op{{Do: "show", List: list, Seen: d.Show}}, If(len(list) > len(d.Show), "Added to the presentation.", "Taken out of the presentation.")
	case "newest":
		p := s.a.DB.Int("SELECT n FROM parts WHERE id=? AND workspace_id=?", n.Get(t, "part"), c.WSID())
		if p == 0 {
			return platform.ErrNotFound
		}
		ops, msg = []sheet.Op{{Do: "set", ID: nid, Key: "v", To: strconv.FormatInt(p, 10), Was: ptr(n.Get(nil, "v"))}}, "The newest version of the part is in use."
	case "read":
		if n.Kind != "page" {
			return platform.ErrNotFound
		}
		if !s.a.Allow(fmt.Sprint("page:", c.WSID()), 30, time.Hour) {
			return userErr("Thirty pages an hour can be read.")
		}
		text, err := s.readPage(n.Get(t, "address"))
		if err != nil {
			return s.nodeFail(c, r, nid, err)
		}
		at := time.Now().UTC().Format("2 Jan 2006 15:04") + " UTC"
		ops, msg, own = []sheet.Op{{Do: "set", ID: nid, Key: "text", To: text, Was: ptr(n.Get(nil, "text"))}, {Do: "set", ID: nid, Key: "read_at", To: at, Was: ptr(n.Get(nil, "read_at"))}}, "The page was read.", true
	default:
		return userErr("This action is not known.")
	}
	if err != nil {
		return s.nodeFail(c, r, nid, err)
	}
	if len(ops) > 0 {
		if own {
			_, err = s.step(c.WSID(), c.UID(), id, ops, true)
		} else {
			_, err = s.edit(c.WSID(), c.UID(), id, ops)
		}
		if err != nil {
			return s.nodeFail(c, r, nid, err)
		}
	}
	if c.F("part") != "" {
		if strings.Contains(self, "?take=") {
			c.R.Form.Set("take", strings.SplitN(self, "?take=", 2)[1])
		}
		if r, err = s.sheet(c); err != nil {
			return err
		}
		return s.renderNode(c, r, nid, Row{"Msg": msg})
	}
	return c.Go(self, msg)
}

// nodeFail shows the page again with the problem. Words that could not be saved are never lost.
func (s *service) nodeFail(c *ctx, r Row, nid string, err error) error {
	more := Row{}
	var cf *sheet.Conflict
	var ue platform.UserError
	switch {
	case errors.As(err, &cf):
		more["Bad"] = cf.Error()
		more["Clash"] = Row{"Now": platform.Trunc(4000, cf.Now), "Yours": platform.Trunc(4000, cf.Yours), "Key": cf.Key}
	case errors.As(err, &ue):
		more["Bad"] = ue.Error()
	default:
		return err
	}
	fresh, e := s.sheet(c)
	if e != nil {
		return e
	}
	if from[sheet.Doc](fresh.S("doc")).Nodes[nid] == nil {
		return userErr("Somebody has removed this node in the meantime.")
	}
	return s.renderNode(c, fresh, nid, more)
}

func ptr(s string) *string { return &s }

// saveOps compares what was sent with what the page showed, and makes a change only for what the person touched.
func saveOps(c *ctx, n *sheet.Node, t *sheet.Take) ([]sheet.Op, error) {
	_ = c.F("do")
	form := c.R.Form
	var ops []sheet.Op
	take := ""
	if t != nil {
		take = t.ID
	}
	if v := form["title"]; len(v) > 0 && strings.TrimSpace(v[0]) != form.Get("w_title") {
		ops = append(ops, sheet.Op{Do: "name", ID: n.ID, To: strings.TrimSpace(v[0]), Was: ptr(form.Get("w_title"))})
	}
	for _, name := range sortedKeys(form) {
		key, ok := strings.CutPrefix(name, "s_")
		if !ok || len(form["w_"+name]) == 0 {
			continue
		}
		val, was := norm(form.Get(name)), form.Get("w_"+name)
		if short(val) == was {
			continue
		}
		now := n.Get(t, key)
		op := sheet.Op{Do: "set", ID: n.ID, Take: take, Key: key, To: val, Was: &now}
		if short(norm(now)) != was {
			op.Was = ptr(now + "\x00") // somebody else was faster
		}
		if key == "as" {
			op.Take = ""
		}
		ops = append(ops, op)
	}
	for _, name := range sortedKeys(form) {
		key, ok := strings.CutPrefix(name, "l_")
		if !ok || form.Get(name) == form.Get("w_"+name) {
			continue
		}
		ops = append(ops, sheet.Op{Do: "link", ID: n.ID, Key: key, To: form.Get(name), Was: ptr(form.Get("w_" + name))})
	}
	return ops, nil
}
