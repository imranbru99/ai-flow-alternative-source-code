package app

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/imranbru99/ai-flow-alternative-source-code/internal/platform"
	"github.com/imranbru99/ai-flow-alternative-source-code/internal/sheet"
)

// sheet loads the sheet that the address names, if it belongs to the workspace.
func (s *service) sheet(c *ctx) (Row, error) { return s.a.Record("sheets", c.WSID(), c.ID("id")) }

// plainErr answers requests of scripts with the problem in words.
func plainErr(h platform.Handler) platform.Handler {
	return func(c *ctx) error {
		err := h(c)
		var ue platform.UserError
		var cf *sheet.Conflict
		switch {
		case errors.As(err, &cf):
			return c.JSON(409, Row{"error": cf.Error(), "now": platform.Trunc(2000, cf.Now), "yours": platform.Trunc(2000, cf.Yours), "node": cf.ID, "key": cf.Key})
		case errors.As(err, &ue):
			return c.JSON(422, Row{"error": ue.Error()})
		case errors.Is(err, platform.ErrNotFound):
			return c.JSON(404, Row{"error": "Not found."})
		}
		return err
	}
}

// partly answers scripts in their way and people without scripts with a page.
func partly(h platform.Handler) platform.Handler {
	return func(c *ctx) error {
		if c.F("part") != "" {
			return plainErr(h)(c)
		}
		return h(c)
	}
}

func (s *service) routes() {
	a := s.a
	a.Member("GET /app/sheets", "viewer", s.sheets)
	a.Member("POST /app/sheets", "editor", func(c *ctx) error {
		d, err := starter(c.F("from"))
		if err != nil {
			return err
		}
		var id int64
		if err := s.do(c, func(x *act) error { id, err = x.addSheet(c.F("name"), d); return err }); err != nil {
			return err
		}
		s.settle(c.WSID(), id)
		c.Audit("sheet.create", platform.Trunc(100, c.F("name")))
		return c.Go(fmt.Sprintf("/app/sheets/%d", id), "")
	})
	a.Member("POST /app/import", "editor", partly(func(c *ctx) error {
		b, _, err := s.arrived(c, sheetMost)
		if err != nil {
			return err
		}
		if len(b) == 0 {
			return userErr("Choose a sheet file.")
		}
		id, err := s.bring(c.WSID(), c.UID(), b)
		if err != nil {
			return err
		}
		c.Audit("sheet.import", fmt.Sprint(id))
		to := fmt.Sprintf("/app/sheets/%d", id)
		if c.F("part") != "" {
			return c.JSON(200, Row{"to": to})
		}
		return c.Go(to, "The sheet is here. Its answers of models are kept until you let them go.")
	}))
	a.Member("POST /app/uploads", "editor", plainErr(s.openUpload))
	a.Member("POST /app/uploads/{token}/{n}", "editor", plainErr(s.addPiece))
	a.Member("GET /app/pictures/{hash}", "viewer", func(c *ctx) error {
		return s.send(c, c.WSID(), c.R.PathValue("hash"), "picture")
	})

	a.Member("GET /app/sheets/{id}", "viewer", func(c *ctx) error {
		r, err := s.sheet(c)
		if err != nil {
			return err
		}
		return c.Render("sheet", Row{"Title": r.S("name"), "Sheet": r, "Edit": c.Can("editor") && r.S("status") == "open", "Rev": int64(-1), "Kinds": kindsJSON})
	})
	a.Member("GET /app/sheets/{id}/state", "viewer", plainErr(s.state))
	a.Member("POST /app/sheets/{id}/ops", "editor", plainErr(func(c *ctx) error {
		var in struct{ Ops []sheet.Op }
		if json.NewDecoder(c.R.Body).Decode(&in) != nil {
			return userErr("The change could not be read.")
		}
		e, err := s.edit(c.WSID(), c.UID(), c.ID("id"), in.Ops)
		if err != nil {
			return err
		}
		return c.JSON(200, Row{"rev": e.rev})
	}))
	for _, w := range []string{"undo", "redo"} {
		a.Member("POST /app/sheets/{id}/"+w, "editor", func(c *ctx) error {
			_, err := s.undo(c.WSID(), c.UID(), c.ID("id"), w == "redo")
			if c.F("back") != "" && !errors.Is(err, platform.ErrNotFound) {
				var cf *sheet.Conflict
				if errors.As(err, &cf) {
					err = platform.UserError(cf.Error())
				}
				if err != nil {
					return err
				}
				return c.Go(fmt.Sprintf("/app/sheets/%d/list", c.ID("id")), If(w == "undo", "Taken back.", "Done again."))
			}
			return plainErr(func(c *ctx) error {
				if err != nil {
					return err
				}
				return c.JSON(200, Row{"ok": true})
			})(c)
		})
	}
	a.Member("POST /app/sheets/{id}/at", "viewer", plainErr(func(c *ctx) error {
		if s.lately(fmt.Sprint("at:", c.UID()), 60*time.Millisecond) {
			if _, err := s.sheet(c); err != nil {
				return err
			}
			x, y, _ := strings.Cut(c.F("xy"), ",")
			a.Hub.Publish(fmt.Sprintf("ws:%d", c.WSID()), "hand", Row{"id": c.ID("id"), "by": c.UID(), "name": platform.Trunc(30, c.User.S("name")), "x": atoi(x), "y": atoi(y), "node": platform.Trunc(16, c.F("node")), "tab": platform.Trunc(16, c.F("tab"))})
		}
		c.W.WriteHeader(204)
		return nil
	}))
	a.Member("POST /app/sheets/{id}/files", "editor", func(c *ctx) error {
		nid, err := s.placeFile(c, c.ID("id"))
		if c.F("part") != "" {
			return plainErr(func(c *ctx) error {
				if err != nil {
					return err
				}
				return c.JSON(200, Row{"node": nid})
			})(c)
		}
		if err != nil {
			return err
		}
		return c.Go(fmt.Sprintf("/app/sheets/%d/nodes/%s", c.ID("id"), nid), "The file is on the sheet.")
	})
	a.Member("GET /app/sheets/{id}/list", "viewer", s.list)
	a.Member("POST /app/sheets/{id}/nodes", "editor", func(c *ctx) error {
		k := sheet.KindOf(c.F("kind"))
		if k == nil {
			return userErr("Choose what you want to add.")
		}
		r, err := s.sheet(c)
		if err != nil {
			return err
		}
		far, low := 0, 60
		for _, n := range from[sheet.Doc](r.S("doc")).Nodes {
			far = max(far, n.X+320)
			low = min(low, n.Y)
		}
		n := &sheet.Node{ID: newID(), Kind: k.Key, Title: If(c.F("title") == "", k.Label, platform.Trunc(120, c.F("title"))), X: far, Y: low, Takes: []sheet.Take{{ID: "a1"}}, Chosen: "a1"}
		if k.Key == "part" {
			p, err := a.Record("parts", c.WSID(), Row{"n": c.F("partid")}.I("n"))
			if err != nil {
				return userErr("Choose a part.")
			}
			n.Title, n.Set = p.S("name"), map[string]string{"part": p.S("id"), "v": p.S("n")}
		}
		if _, err := s.edit(c.WSID(), c.UID(), r.I("id"), []sheet.Op{{Do: "add", Node: n}}); err != nil {
			return err
		}
		return c.Go(fmt.Sprintf("/app/sheets/%d/nodes/%s", r.I("id"), n.ID), "Added.")
	})
	a.Member("GET /app/sheets/{id}/nodes/{node}", "viewer", partly(func(c *ctx) error {
		r, err := s.sheet(c)
		if err != nil {
			return err
		}
		return s.renderNode(c, r, c.R.PathValue("node"), nil)
	}))
	a.Member("POST /app/sheets/{id}/nodes/{node}", "editor", partly(s.nodePost))
	a.Member("GET /app/sheets/{id}/plan", "editor", partly(s.planPage))
	a.Member("POST /app/sheets/{id}/make", "editor", partly(func(c *ctx) error {
		r, err := s.sheet(c)
		if err != nil {
			return err
		}
		limit, err := micro(c.F("limit"))
		if err != nil {
			return err
		}
		id, err := s.begin(c.WSID(), c.UID(), r, targets(c), limit, c.F("mark"))
		if err != nil {
			if c.F("part") != "" {
				return s.planShow(c, r, err)
			}
			return err
		}
		c.Audit("sheet.make", fmt.Sprintf("making %d on sheet %d", id, r.I("id")))
		if c.F("part") != "" {
			return c.JSON(200, Row{"making": id})
		}
		return c.Go(fmt.Sprintf("/app/makings/%d", id), "It has begun.")
	}))
	a.Member("GET /app/sheets/{id}/history", "viewer", s.history)
	a.Member("GET /app/sheets/{id}/step/{rev}", "viewer", func(c *ctx) error {
		r, err := s.sheet(c)
		if err != nil {
			return err
		}
		if c.ID("rev") > r.I("rev") || c.ID("rev") < 0 {
			return platform.ErrNotFound
		}
		e, _ := a.DB.One("SELECT e.*,u.name AS who FROM edits e JOIN users u ON u.id=e.user_id WHERE e.sheet_id=? AND e.rev=?", r.I("id"), c.ID("rev"))
		return c.Render("sheet", Row{"Title": fmt.Sprintf("%s, step %d", r.S("name"), c.ID("rev")), "Sheet": r, "Edit": false, "Rev": c.ID("rev"), "Step": e, "Kinds": kindsJSON, "Back": c.Can("editor") && r.S("status") == "open"})
	})
	a.Member("POST /app/sheets/{id}/step/{rev}", "editor", func(c *ctx) error {
		if err := s.goBack(c.WSID(), c.UID(), c.ID("id"), c.ID("rev")); err != nil {
			return err
		}
		return c.Go(fmt.Sprintf("/app/sheets/%d", c.ID("id")), fmt.Sprintf("The sheet looks like it did at step %d. Nothing in between is lost.", c.ID("rev")))
	})
	a.Member("POST /app/sheets/{id}/marks", "editor", func(c *ctx) error {
		if c.F("name") == "" {
			return userErr("Give the state a name.")
		}
		err := s.do(c, func(x *act) error {
			r, err := x.load("sheets", c.ID("id"))
			if err != nil {
				return err
			}
			rev := r.I("rev")
			if v := c.F("rev"); v != "" {
				if rev = (Row{"n": v}).I("n"); rev < 0 || rev > r.I("rev") {
					return platform.ErrNotFound
				}
			}
			_, err = x.Insert("marks", Row{"sheet_id": r.I("id"), "rev": rev, "name": platform.Trunc(80, c.F("name")), "user_id": x.uid, "created_at": platform.Now()})
			return err
		})
		if err != nil {
			return err
		}
		return c.Go(fmt.Sprintf("/app/sheets/%d/history", c.ID("id")), "This state has a name now.")
	})
	a.Member("GET /app/sheets/{id}/present", "viewer", func(c *ctx) error {
		r, err := s.sheet(c)
		if err != nil {
			return err
		}
		ps, open, err := s.pages(c.WSID(), r)
		if err != nil {
			return err
		}
		return c.Render("present", Row{"Title": r.S("name"), "Pages": show(ps, 60), "Open": open, "Sheet": r, "Pics": "/app/pictures/"})
	})
	a.Member("POST /app/sheets/{id}/share", "editor", func(c *ctx) error {
		r, err := s.sheet(c)
		if err != nil {
			return err
		}
		ps, open, err := s.pages(c.WSID(), r)
		if err != nil {
			return err
		}
		if len(ps) == 0 {
			return userErr("Add at least one finished node to the presentation first.")
		}
		if len(open) > 0 {
			return userErr("“%s” has no result yet. Finish it or take it out of the presentation.", platform.Trunc(60, open[0]))
		}
		err = s.do(c, func(x *act) error {
			id, err := x.Insert("shares", Row{"workspace_id": x.ws, "sheet_id": r.I("id"), "name": r.S("name"), "token": platform.Token(16), "rev": r.I("rev"), "pages": asJSON(ps), "user_id": x.uid, "created_at": platform.Now()})
			if err != nil {
				return err
			}
			for _, p := range ps {
				for _, h := range p.Value.Pics() {
					if err := x.use(h, "share", id); err != nil {
						return err
					}
				}
			}
			return nil
		})
		if err != nil {
			return err
		}
		c.Audit("presentation.share", r.S("name"))
		return c.Go("/app/shares", "The presentation has an address now. It keeps showing today's state.")
	})
	a.Member("GET /app/sheets/{id}/results.zip", "viewer", func(c *ctx) error {
		r, err := s.sheet(c)
		if err != nil {
			return err
		}
		c.W.Header().Set("Content-Type", "application/zip")
		attach(c, fileName(r.S("name"))+"-results.zip")
		return s.results(c.W, c.WSID(), r, c.F("node"))
	})
	a.Member("GET /app/sheets/{id}/file", "editor", func(c *ctx) error {
		r, err := s.sheet(c)
		if err != nil {
			return err
		}
		c.W.Header().Set("Content-Type", "application/zip")
		attach(c, fileName(r.S("name"))+".pasteup")
		c.Audit("sheet.export", r.S("name"))
		return s.export(c.W, c.WSID(), r)
	})
	a.Member("GET /app/sheets/{id}/about", "viewer", func(c *ctx) error {
		r, err := s.sheet(c)
		if err != nil {
			return err
		}
		m := monthNow()
		return c.Render("about_sheet", Row{"Title": r.S("name"), "Sheet": r, "Month": dollars(a.DB.Int(spentSum+"sheet_id=? AND month=?", r.I("id"), m)), "Ceiling": If(r.I("ceiling") == 0, "", strings.TrimPrefix(dollars(r.I("ceiling")), "$")), "Nodes": len(from[sheet.Doc](r.S("doc")).Nodes), "Comments": a.DB.Int("SELECT COUNT(*) FROM comments WHERE sheet_id=? AND status='open'", r.I("id"))})
	})
	a.Member("POST /app/sheets/{id}/about", "editor", func(c *ctx) error {
		r, err := s.sheet(c)
		if err != nil {
			return err
		}
		self := fmt.Sprintf("/app/sheets/%d/about", r.I("id"))
		switch c.F("do") {
		case "name":
			if c.F("name") == "" {
				return userErr("Give the sheet a name.")
			}
			_, err = a.DB.Run("UPDATE sheets SET name=? WHERE id=?", platform.Trunc(120, c.F("name")), r.I("id"))
		case "ceiling":
			if !c.Can("manager") {
				return platform.ErrForbidden
			}
			n, e := micro(c.F("ceiling"))
			if e != nil {
				return e
			}
			c.Audit("sheet.limit", r.S("name")+": "+dollars(n))
			_, err = a.DB.Run("UPDATE sheets SET ceiling=? WHERE id=?", n, r.I("id"))
		case "archive", "open":
			_, err = a.DB.Run("UPDATE sheets SET status=? WHERE id=?", If(c.F("do") == "open", "open", "archived"), r.I("id"))
		case "copy":
			var id int64
			d, e := sheet.Parse(r.S("doc"))
			if e != nil {
				return e
			}
			for _, n := range d.Nodes {
				for i := range n.Takes {
					n.Takes[i].Hold = nil
				}
			}
			if err := s.do(c, func(x *act) error {
				if id, err = x.addSheet(platform.Trunc(110, r.S("name"))+" (copy)", d); err != nil {
					return err
				}
				// results go along, so that a copy costs nothing
				if err := x.Run("INSERT INTO results(workspace_id,sheet_id,scope,fp,path,take,row,kind,status,value,say,made,origin,cost,user_id,created_at) SELECT workspace_id,?1,?2,fp,path,take,row,kind,status,value,say,made,origin,0,user_id,created_at FROM results WHERE scope=?3 AND origin='made'", id, sheetScope(id), sheetScope(r.I("id"))); err != nil {
					return err
				}
				return x.Run("INSERT OR IGNORE INTO asset_use(workspace_id,hash,kind,ref) SELECT workspace_id,hash,kind,? FROM asset_use WHERE kind='sheet' AND ref=?", id, r.I("id"))
			}); err != nil {
				return err
			}
			s.settle(c.WSID(), id)
			return c.Go(fmt.Sprintf("/app/sheets/%d", id), "This is the copy.")
		case "delete":
			if !c.Can("manager") {
				return platform.ErrForbidden
			}
			if a.DB.Int("SELECT COUNT(*) FROM makings WHERE sheet_id=? AND status IN ('running','stopping')", r.I("id")) > 0 {
				return userErr("Something is still being made for this sheet. Wait until it has ended.")
			}
			s.forget("f.sheet_id=?", r.I("id"))
			if err := s.do(c, func(x *act) error {
				for _, q := range []string{"DELETE FROM asset_use WHERE kind='sheet' AND ref=?1", "DELETE FROM asset_use WHERE kind='share' AND ref IN (SELECT id FROM shares WHERE sheet_id=?1)", "DELETE FROM asset_use WHERE kind='form' AND ref IN (SELECT id FROM forms WHERE sheet_id=?1)", "DELETE FROM sheets WHERE id=?1"} {
					if err := x.Run(q, r.I("id")); err != nil {
						return err
					}
				}
				return nil
			}); err != nil {
				return err
			}
			c.Audit("sheet.delete", r.S("name"))
			return c.Go("/app/sheets", "The sheet is deleted, with its results, forms and presentations.")
		default:
			return userErr("This action is not known.")
		}
		if err != nil {
			return err
		}
		return c.Go(self, "Saved.")
	})
	a.Member("GET /app/results/{id}", "viewer", s.result)

	a.Member("POST /app/sheets/{id}/comments", "viewer", partly(func(c *ctx) error {
		r, err := s.sheet(c)
		if err != nil {
			return err
		}
		nid := c.F("node")
		n := from[sheet.Doc](r.S("doc")).Nodes[nid]
		if n == nil {
			return platform.ErrNotFound
		}
		if c.F("body") == "" {
			return userErr("Write your comment.")
		}
		if !a.Allow(fmt.Sprint("comment:", c.UID()), 60, time.Hour) {
			return userErr("Too many comments in one hour.")
		}
		if _, err := a.DB.Insert("comments", Row{"workspace_id": c.WSID(), "sheet_id": r.I("id"), "node": nid, "title": n.Title, "user_id": c.UID(), "body": platform.Trunc(4000, c.F("body")), "created_at": platform.Now()}); err != nil {
			return err
		}
		tell, _ := a.DB.All("SELECT DISTINCT user_id FROM comments WHERE sheet_id=?1 AND node=?2 UNION SELECT user_id FROM sheets WHERE id=?1", r.I("id"), nid)
		for _, t := range tell {
			if t.I("user_id") != c.UID() && a.DB.Int("SELECT COUNT(*) FROM members WHERE workspace_id=? AND user_id=?", c.WSID(), t.I("user_id")) > 0 {
				a.Notify(t.I("user_id"), "New comment on “"+platform.Trunc(50, n.Title)+"”", fmt.Sprintf("/app/sheets/%d/nodes/%s", r.I("id"), nid))
			}
		}
		s.tell(c.WSID(), r.I("id"), Row{"made": true, "comment": true})
		if c.F("part") != "" {
			return s.renderNode(c, r, nid, nil)
		}
		return c.Go(fmt.Sprintf("/app/sheets/%d/nodes/%s#comments", r.I("id"), nid), "")
	}))
	a.Member("GET /app/comments", "viewer", func(c *ctx) error {
		st := If(c.F("status") == "done", "done", "open")
		rs, err := a.DB.All("SELECT m.*,u.name AS who,h.name AS sheet,h.doc LIKE '%\"id\":\"'||m.node||'\"%' AS there FROM comments m JOIN users u ON u.id=m.user_id JOIN sheets h ON h.id=m.sheet_id WHERE m.workspace_id=? AND m.status=? ORDER BY m.id DESC LIMIT 200", c.WSID(), st)
		if err != nil {
			return err
		}
		return c.Render("comments", Row{"Title": "Comments", "Rows": rs, "Status": st})
	})
	a.Member("POST /app/comments/{id}", "viewer", partly(func(c *ctx) error {
		m, err := a.Record("comments", c.WSID(), c.ID("id"))
		if err != nil {
			return err
		}
		if m.I("user_id") != c.UID() && !c.Can("editor") {
			return platform.ErrForbidden
		}
		if _, err := a.DB.Run("UPDATE comments SET status=? WHERE id=?", If(c.F("do") == "open", "open", "done"), m.I("id")); err != nil {
			return err
		}
		s.tell(c.WSID(), m.I("sheet_id"), Row{"made": true, "comment": true})
		if c.F("part") != "" {
			r, err := a.Record("sheets", c.WSID(), m.I("sheet_id"))
			if err != nil {
				return err
			}
			return s.renderNode(c, r, m.S("node"), nil)
		}
		return c.Go("/app/comments", "Saved.")
	}))
	s.moreRoutes()
	s.publicRoutes()
	s.api()
}

func attach(c *ctx, name string) {
	c.W.Header().Set("Content-Disposition", "attachment; filename*=UTF-8''"+url.PathEscape(name))
}

func targets(c *ctx) []string {
	if t := c.F("node"); t != "" {
		return []string{t}
	}
	return []string{}
}

func show(ps []page, rows int) []Row {
	var out []Row
	for _, p := range ps {
		out = append(out, Row{"Title": p.Title, "Val": shown(p.Value, rows)})
	}
	return out
}

func (s *service) sheets(c *ctx) error {
	st := If(c.F("status") == "archived", "archived", "open")
	q := c.F("q")
	rs, err := s.a.DB.All("SELECT h.id,h.name,h.rev,h.cover,h.updated_at,u.name AS who,(SELECT COUNT(*) FROM comments m WHERE m.sheet_id=h.id AND m.status='open') AS open FROM sheets h JOIN users u ON u.id=h.user_id WHERE h.workspace_id=? AND h.status=? AND instr(lower(h.name),lower(?))>0 ORDER BY h.updated_at DESC,h.id DESC LIMIT 200", c.WSID(), st, q)
	if err != nil {
		return err
	}
	for _, r := range rs {
		r["Covers"] = from[[]string](r.S("cover"))
	}
	return c.Render("sheets", Row{"Title": "Sheets", "Rows": rs, "Q": q, "Status": st, "Starters": starters})
}

// brief is a small form of a value for the canvas.
func (s *service) brief(ws int64, v *sheet.Value, rows int) Row {
	if v == nil {
		return nil
	}
	switch v.Kind {
	case "text":
		return Row{"k": "text", "t": platform.Trunc(360, v.Text)}
	case "picture":
		return Row{"k": "picture", "p": v.Pic}
	}
	cols := v.Cols
	from := 0
	if len(cols) > 4 { // the last columns are usually the interesting ones
		from = len(cols) - 2
		cols = append([]string{cols[0], cols[1]}, cols[from:]...)
	}
	out := [][]Row{}
	for _, r := range v.Rows[:min(rows, len(v.Rows))] {
		line := []Row{}
		for i, cl := range r {
			if from > 0 && i > 1 && i < from {
				continue
			}
			if cl.P != "" {
				line = append(line, Row{"p": cl.P})
			} else {
				line = append(line, Row{"t": platform.Trunc(48, cl.T)})
			}
		}
		out = append(out, line)
	}
	return Row{"k": "table", "cols": cols, "rows": out, "n": len(v.Rows)}
}

// state is the sheet as the canvas draws it.
func (s *service) state(c *ctx) error {
	r, err := s.sheet(c)
	if err != nil {
		return err
	}
	ws, id := c.WSID(), r.I("id")
	var v *seen
	if q := c.F("rev"); q != "" {
		rev := Row{"n": q}.I("n")
		d, err := s.docAt(id, rev)
		if err != nil {
			return err
		}
		env, _ := s.env(ws, id, sheetScope(id))
		v = &seen{rev: rev, doc: d, view: sheet.Eval(d, env)}
		if len(heavy(v.view.Need)) > 0 {
			s.background(fmt.Sprintf("s%d@%d", id, rev), ws, id, func() (*sheet.Doc, int64, error) { return d, rev, nil })
		}
	} else {
		if v, err = s.look(ws, r); err != nil {
			return err
		}
		if len(heavy(v.view.Need)) > 0 && r.S("status") == "open" && c.WS.S("status") == "active" {
			s.settle(ws, id)
		}
	}
	cs, err := s.a.DB.All("SELECT node,COUNT(*) AS n FROM comments WHERE sheet_id=? AND status='open' GROUP BY node", id)
	if err != nil {
		return err
	}
	open := map[string]int64{}
	for _, x := range cs {
		open[x.S("node")] = x.I("n")
	}
	nodes := []Row{}
	need := 0
	for _, nid := range v.doc.Order() {
		n, nv := v.doc.Nodes[nid], v.view.Nodes[nid]
		o := Row{"id": nid, "kind": n.Kind, "title": n.Title, "x": n.X, "y": n.Y, "state": nv.State, "say": nv.Say, "comments": open[nid]}
		if len(n.In) > 0 {
			o["in"] = n.In
		}
		if n.Each != "" {
			o["each"] = n.Each
		}
		if n.Kind == "note" {
			o["note"] = platform.Trunc(600, n.Set["text"])
		}
		takes := []Row{}
		for _, t := range nv.Takes {
			x := Row{"id": t.ID, "name": takeName(n, t.ID), "state": t.State, "say": platform.Trunc(200, t.Say), "val": s.brief(ws, t.Value, If(len(nv.Takes) > 1, 3, 4))}
			if t.ID == n.Chosen && len(n.Takes) > 1 {
				x["chosen"] = true
			}
			if t.Kept {
				x["kept"] = true
			}
			if t.Kept && t.Old {
				x["old"] = true
			}
			if t.Count > 0 {
				x["done"], x["count"] = t.Done, t.Count
			}
			takes = append(takes, x)
		}
		o["takes"] = takes
		nodes = append(nodes, o)
	}
	need = len(asked(v.view.Need))
	m, _ := s.a.DB.One("SELECT id,status FROM makings WHERE sheet_id=? AND fill_id=0 AND status IN ('running','stopping') ORDER BY id DESC LIMIT 1", id)
	return c.JSON(200, Row{"rev": v.rev, "name": r.S("name"), "nodes": nodes, "show": v.doc.Show, "need": need, "making": m, "stuck": s.stuckAt(id)})
}

func (s *service) list(c *ctx) error {
	r, err := s.sheet(c)
	if err != nil {
		return err
	}
	v, err := s.look(c.WSID(), r)
	if err != nil {
		return err
	}
	if len(heavy(v.view.Need)) > 0 && r.S("status") == "open" {
		s.settle(c.WSID(), r.I("id"))
	}
	order := v.doc.Order()
	pg := max(1, atoi(c.F("page")))
	from := min((pg-1)*50, len(order))
	rows := []Row{}
	readers := map[string][]string{}
	for _, id := range order {
		for _, src := range v.doc.Nodes[id].Sources() {
			if !slices.Contains(readers[src], v.doc.Nodes[id].Title) {
				readers[src] = append(readers[src], v.doc.Nodes[id].Title)
			}
		}
	}
	for _, id := range order[from:min(from+50, len(order))] {
		n, nv := v.doc.Nodes[id], v.view.Nodes[id]
		in := []string{}
		for _, src := range n.Sources() {
			if t := v.doc.Nodes[src].Title; !slices.Contains(in, t) {
				in = append(in, t)
			}
		}
		val := nv.Value
		if n.Kind == "note" {
			val = sheet.Text(n.Set["text"])
		}
		rows = append(rows, Row{"ID": id, "Title": n.Title, "Kind": sheet.KindOf(n.Kind).Label, "State": nv.State, "Say": nv.Say, "In": in, "Out": readers[id], "Val": shown(val, 3), "Versions": len(n.Takes), "Chosen": takeName(n, n.Chosen), "Each": n.Each != ""})
	}
	ps, err := s.a.DB.All("SELECT id,name FROM parts WHERE workspace_id=? ORDER BY name", c.WSID())
	if err != nil {
		return err
	}
	return c.Render("list", Row{"Title": r.S("name"), "Sheet": r, "Rows": rows, "Total": len(order), "Kinds": sheet.Kinds, "Parts": ps, "Need": len(asked(v.view.Need)), "Edit": c.Can("editor") && r.S("status") == "open", "Page": pg, "Prev": pg - 1, "Next": pg + 1, "More": len(order) > pg*50, "Stuck": s.stuckAt(r.I("id"))})
}

func (s *service) planPage(c *ctx) error {
	r, err := s.sheet(c)
	if err != nil {
		return err
	}
	return s.planShow(c, r, nil)
}

func (s *service) planShow(c *ctx, r Row, problem error) error {
	v, err := s.look(c.WSID(), r)
	if err != nil {
		return err
	}
	env, _ := s.env(c.WSID(), r.I("id"), sheetScope(r.I("id")))
	p := s.plan(c.WSID(), v.doc, env, targets(c))
	bad := ""
	var ue platform.UserError
	if errors.As(problem, &ue) {
		bad = ue.Error()
	} else if problem != nil {
		return problem
	}
	desk := s.a.DB.Int("SELECT COALESCE((SELECT ceiling FROM desks WHERE workspace_id=?),?)", c.WSID(), usualCeiling)
	used := s.a.DB.Int(spentSum+"workspace_id=? AND month=?", c.WSID(), monthNow())
	limit := p.Most + p.LaterC
	if p.Open {
		limit = max(limit*2, 1_000_000)
	}
	name := ""
	if n := v.doc.Nodes[c.F("node")]; n != nil {
		name = n.Title
	}
	lines := []Row{}
	for _, l := range p.Lines {
		lines = append(lines, Row{"Title": l.Title, "Conn": l.Conn, "Say": l.Say, "Later": l.Later, "Count": If(l.Count < 0, "?", fmt.Sprint(l.Count)), "Cost": If(l.Count < 0, "?", dollars(l.Cost))})
	}
	return c.Render("plan", Row{"Title": "Before it is made", "Sheet": r, "P": p, "Lines": lines, "Most": dollars(p.Most), "Node": c.F("node"), "NodeTitle": name, "Limit": strings.TrimPrefix(dollars(limit), "$"), "Left": dollars(max(0, desk-used)), "Short": desk-used < p.Most, "Part": c.F("part") != "", "Bad": bad, "Conns": len(s.conns(c.WSID()))})
}

func (s *service) history(c *ctx) error {
	r, err := s.sheet(c)
	if err != nil {
		return err
	}
	before := Row{"n": c.F("before")}.I("n")
	if before <= 0 {
		before = r.I("rev") + 1
	}
	es, err := s.a.DB.All("SELECT e.id,e.rev,e.say,e.way,e.undone,e.created_at,u.name AS who FROM edits e JOIN users u ON u.id=e.user_id WHERE e.sheet_id=? AND e.rev<? ORDER BY e.rev DESC LIMIT 60", r.I("id"), before)
	if err != nil {
		return err
	}
	ms, err := s.a.DB.All("SELECT m.*,u.name AS who FROM marks m JOIN users u ON u.id=m.user_id WHERE m.sheet_id=? ORDER BY m.rev DESC,m.id DESC", r.I("id"))
	if err != nil {
		return err
	}
	last := int64(0)
	if len(es) > 0 {
		last = es[len(es)-1].I("rev")
	}
	return c.Render("history", Row{"Title": r.S("name"), "Sheet": r, "Rows": es, "Marks": ms, "Last": last, "Edit": c.Can("editor") && r.S("status") == "open"})
}

// result shows what one stored result was made from.
func (s *service) result(c *ctx) error {
	r, err := s.a.Record("results", c.WSID(), c.ID("id"))
	if err != nil {
		return err
	}
	h, err := s.a.Record("sheets", c.WSID(), r.I("sheet_id"))
	if err != nil {
		return err
	}
	var made struct {
		Title, Model, Connection string
		Rev, Making, Row         int64
		Set                      map[string]string
		Pictures                 []string
		From                     []sheet.Source
	}
	_ = json.Unmarshal([]byte(r.S("made")), &made)
	var val Row
	if r.S("status") == "done" {
		v := from[sheet.Value](r.S("value"))
		val = shown(&v, 50)
	}
	k := sheet.KindOf(r.S("kind"))
	sets := []Row{}
	if k != nil {
		for _, st := range k.Settings {
			if v := made.Set[st.Key]; v != "" {
				sets = append(sets, Row{"Label": st.Label, "Value": platform.Trunc(6000, v), "Long": len(v) > 80 || strings.Contains(v, "\n")})
			}
		}
	}
	who := ""
	if u, _ := s.a.DB.One("SELECT name FROM users WHERE id=?", r.I("user_id")); u != nil {
		who = u.S("name")
	}
	d := from[sheet.Doc](h.S("doc"))
	base, _, _ := strings.Cut(r.S("path"), "/")
	base, _, _ = strings.Cut(base, ".")
	if i := slices.IndexFunc(made.Pictures, func(p string) bool { return len(p) != 32 }); i >= 0 {
		made.Pictures = nil // from an imported file
	}
	return c.Render("result", Row{"Title": "Where this result comes from", "R": r, "Sheet": h, "Made": made, "Settings": sets, "Val": val, "Who": who, "KindLabel": If(k == nil, "", labelOf(k)), "Cost": dollars(r.I("cost")), "There": d.Nodes[base] != nil, "Base": base})
}

func labelOf(k *sheet.Kind) string {
	if k == nil {
		return ""
	}
	return k.Label
}

var kindsJSON = func() string {
	out := []Row{}
	for _, k := range sheet.Kinds {
		ports := []Row{}
		for _, p := range k.Ports {
			ports = append(ports, Row{"key": p.Key, "label": p.Label, "takes": p.Takes})
		}
		out = append(out, Row{"key": k.Key, "label": k.Label, "group": k.Group, "does": k.Does, "gives": k.Gives, "ports": ports, "free": k.Free, "rows": k.Rows, "model": k.Model != ""})
	}
	return asJSON(out)
}()

var _ = http.StatusOK
