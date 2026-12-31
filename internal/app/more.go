package app

import (
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/imranbru99/ai-flow-alternative-source-code/internal/platform"
	"github.com/imranbru99/ai-flow-alternative-source-code/internal/sheet"
)

// picked reads the ticked nodes of a sheet.
func picked(c *ctx, d *sheet.Doc) []string {
	_ = c.F("x")
	var out []string
	for _, id := range d.Order() {
		if slices.Contains(c.R.Form["n"], id) {
			out = append(out, id)
		}
	}
	return out
}

// pieceOf cuts the ticked nodes out of a sheet, if they stand on their own.
func pieceOf(d *sheet.Doc, ids []string) (*sheet.Doc, error) {
	p := sheet.New()
	for _, id := range ids {
		if d.Nodes[id].Kind != "note" {
			p.Nodes[id] = d.Clone().Nodes[id]
		}
	}
	if len(p.Nodes) == 0 {
		return nil, userErr("Choose the nodes that belong to the part.")
	}
	for _, n := range p.Nodes {
		for _, src := range n.Sources() {
			if p.Nodes[src] == nil {
				return nil, userErr("“%s” reads “%s”, which is not chosen. Choose it too; its content can become a field of the form.", platform.Trunc(40, n.Title), platform.Trunc(40, d.Nodes[src].Title))
			}
		}
	}
	return p, nil
}

func outsOf(d *sheet.Doc) (out []option) {
	order := d.Order()
	slices.Reverse(order)
	for _, id := range order {
		if d.Nodes[id].Kind != "note" {
			out = append(out, option{id, d.Nodes[id].Title})
		}
	}
	return out
}

func (s *service) moreRoutes() {
	a := s.a
	a.Member("GET /app/parts", "viewer", func(c *ctx) error {
		rs, err := a.DB.All("SELECT p.*,u.name AS who FROM parts p JOIN users u ON u.id=p.user_id WHERE p.workspace_id=? ORDER BY p.name,p.id", c.WSID())
		if err != nil {
			return err
		}
		hs, err := a.DB.All("SELECT id,name FROM sheets WHERE workspace_id=? AND status='open' ORDER BY updated_at DESC LIMIT 100", c.WSID())
		if err != nil {
			return err
		}
		return c.Render("parts", Row{"Title": "Parts", "Rows": rs, "Sheets": hs})
	})
	a.Member("GET /app/parts/build", "editor", func(c *ctx) error {
		r, err := a.Record("sheets", c.WSID(), Row{"n": c.F("sheet")}.I("n"))
		if err != nil {
			return err
		}
		d, err := sheet.Parse(r.S("doc"))
		if err != nil {
			return err
		}
		ids := picked(c, d)
		if len(ids) == 0 {
			all := []Row{}
			for _, id := range d.Order() {
				if d.Nodes[id].Kind != "note" {
					all = append(all, Row{"ID": id, "Title": d.Nodes[id].Title, "Kind": sheet.KindOf(d.Nodes[id].Kind).Label})
				}
			}
			return c.Render("part_build", Row{"Title": "Make a part", "Sheet": r, "All": all})
		}
		p, err := pieceOf(d, ids)
		if err != nil {
			return err
		}
		ps, err := a.DB.All("SELECT id,name FROM parts WHERE workspace_id=? ORDER BY name", c.WSID())
		if err != nil {
			return err
		}
		return c.Render("part_build", Row{"Title": "Make a part", "Sheet": r, "Ids": ids, "Outs": outsOf(p), "Fields": asks(p), "Parts": ps, "Count": len(p.Nodes)})
	})
	a.Member("POST /app/parts", "editor", func(c *ctx) error {
		r, err := a.Record("sheets", c.WSID(), Row{"n": c.F("sheet")}.I("n"))
		if err != nil {
			return err
		}
		d, err := sheet.Parse(r.S("doc"))
		if err != nil {
			return err
		}
		ids := picked(c, d)
		p, err := pieceOf(d, ids)
		if err != nil {
			return err
		}
		fields, err := fieldsFrom(c, p)
		if err != nil {
			return err
		}
		old := Row{"n": c.F("part_id")}.I("n")
		var part int64
		if err := s.do(c, func(x *act) error {
			if part, err = x.addPart(c.F("name"), c.F("help"), p, fields, c.F("out"), old); err != nil {
				return err
			}
			if c.F("swap") == "" || old > 0 {
				return nil
			}
			ops, err := swap(d, ids, c.F("out"), part, platform.Trunc(100, c.F("name")), fields)
			if err != nil {
				return err
			}
			_, err = x.alter(r.I("id"), ops, "Put the part “"+platform.Trunc(60, c.F("name"))+"” in place of its nodes", "edit", 0)
			return err
		}); err != nil {
			return err
		}
		c.Audit("part.save", c.F("name"))
		return c.Go(fmt.Sprintf("/app/parts/%d", part), If(old > 0, "The part has a new version. Sheets keep the version they use until somebody changes that.", "The part is ready for every sheet."))
	})
	a.Member("GET /app/parts/{id}", "viewer", func(c *ctx) error {
		p, err := a.Record("parts", c.WSID(), c.ID("id"))
		if err != nil {
			return err
		}
		vs, err := a.DB.All("SELECT v.*,u.name AS who FROM part_versions v JOIN users u ON u.id=v.user_id WHERE v.part_id=? ORDER BY v.n DESC", p.I("id"))
		if err != nil {
			return err
		}
		for _, v := range vs {
			d, err := sheet.Parse(v.S("doc"))
			if err != nil {
				return err
			}
			names := []string{}
			for _, id := range d.Order() {
				names = append(names, d.Nodes[id].Title)
			}
			v["Nodes"], v["Fields"] = names, from[[]sheet.Field](v.S("fields"))
		}
		hs, err := a.DB.All("SELECT id,name FROM sheets WHERE workspace_id=? AND doc LIKE ? ORDER BY name LIMIT 100", c.WSID(), fmt.Sprintf(`%%"part":"%d"%%`, p.I("id")))
		if err != nil {
			return err
		}
		return c.Render("part", Row{"Title": p.S("name"), "P": p, "Versions": vs, "Used": hs})
	})
	a.Member("POST /app/parts/{id}", "editor", func(c *ctx) error {
		p, err := a.Record("parts", c.WSID(), c.ID("id"))
		if err != nil {
			return err
		}
		switch c.F("do") {
		case "name":
			if c.F("name") == "" {
				return userErr("Give the part a name.")
			}
			_, err = a.DB.Run("UPDATE parts SET name=?,help=? WHERE id=?", platform.Trunc(100, c.F("name")), platform.Trunc(500, c.F("help")), p.I("id"))
		case "open":
			v := s.part(c.WSID(), p.I("id"), int(p.I("n")))
			if v == nil {
				return platform.ErrNotFound
			}
			var id int64
			if err := s.do(c, func(x *act) error {
				id, err = x.addSheet("Workshop: "+platform.Trunc(100, p.S("name")), v.Doc)
				return err
			}); err != nil {
				return err
			}
			s.settle(c.WSID(), id)
			return c.Go(fmt.Sprintf("/app/sheets/%d", id), "Change the nodes here, then choose “Make a part” and store them as the next version.")
		case "delete":
			if !c.Can("manager") {
				return platform.ErrForbidden
			}
			if n := a.DB.Int("SELECT (SELECT COUNT(*) FROM sheets WHERE workspace_id=?1 AND doc LIKE ?2)+(SELECT COUNT(*) FROM forms WHERE workspace_id=?1 AND doc LIKE ?2)+(SELECT COUNT(*) FROM part_versions v JOIN parts q ON q.id=v.part_id WHERE q.workspace_id=?1 AND v.doc LIKE ?2)", c.WSID(), fmt.Sprintf(`%%"part":"%d"%%`, p.I("id"))); n > 0 {
				return userErr("This part is still in use in %d places.", n)
			}
			_, _ = a.DB.Run("DELETE FROM asset_use WHERE kind='part' AND ref=?", p.I("id"))
			_, err = a.DB.Run("DELETE FROM parts WHERE id=?", p.I("id"))
			c.Audit("part.delete", p.S("name"))
			return c.Go("/app/parts", "Deleted.")
		default:
			return userErr("This action is not known.")
		}
		if err != nil {
			return err
		}
		return c.Go(fmt.Sprintf("/app/parts/%d", p.I("id")), "Saved.")
	})

	a.Member("GET /app/forms", "viewer", func(c *ctx) error {
		rs, err := a.DB.All("SELECT f.*,h.name AS sheet,(SELECT COUNT(*) FROM fills l WHERE l.form_id=f.id) AS used FROM forms f JOIN sheets h ON h.id=f.sheet_id WHERE f.workspace_id=? ORDER BY f.id DESC", c.WSID())
		if err != nil {
			return err
		}
		hs, err := a.DB.All("SELECT id,name FROM sheets WHERE workspace_id=? AND status='open' ORDER BY updated_at DESC LIMIT 100", c.WSID())
		if err != nil {
			return err
		}
		return c.Render("forms", Row{"Title": "Forms", "Rows": rs, "Sheets": hs, "Base": a.Cfg.BaseURL})
	})
	formDoc := func(c *ctx) (Row, *sheet.Doc, error) {
		r, err := a.Record("sheets", c.WSID(), Row{"n": c.F("sheet")}.I("n"))
		if err != nil {
			return nil, nil, err
		}
		d, err := sheet.Parse(r.S("doc"))
		return r, d, err
	}
	a.Member("GET /app/forms/build", "manager", func(c *ctx) error {
		r, d, err := formDoc(c)
		if err != nil {
			return err
		}
		if len(outsOf(d)) == 0 {
			return userErr("The sheet is empty.")
		}
		return c.Render("form_build", Row{"Title": "Make a form", "Sheet": r, "Outs": outsOf(d), "Fields": asks(d)})
	})
	save := func(c *ctx, id int64) error {
		r, d, err := formDoc(c)
		if err != nil {
			return err
		}
		if c.F("name") == "" {
			return userErr("Give the form a name.")
		}
		outs, ids := []outOf{}, []string{}
		for _, o := range outsOf(d) {
			if slices.Contains(c.R.Form["out"], o.ID) {
				outs, ids = append(outs, outOf{o.ID, platform.Trunc(80, If(c.F("outlabel_"+o.ID) == "", o.Title, c.F("outlabel_"+o.ID)))}), append(ids, o.ID)
			}
		}
		if len(outs) == 0 || len(outs) > 10 {
			return userErr("Choose one to ten results that the form shows.")
		}
		small := d.Slim(ids...)
		fields, err := fieldsFrom(c, small)
		if err != nil {
			return err
		}
		_ = c.F("x")
		if len(fields) < len(c.R.Form["field"]) {
			return userErr("A chosen field has no influence on the chosen results. Untick it.")
		}
		most, keep := atoi(c.F("day_most")), atoi(c.F("keep_days"))
		if most < 1 || most > 5000 {
			return userErr("A form can be used 1 to 5,000 times a day.")
		}
		if keep < 1 || keep > 365 {
			return userErr("Answers are kept for 1 to 365 days.")
		}
		limit, err := micro(c.F("ceiling"))
		if err != nil {
			return err
		}
		if err := s.do(c, func(x *act) error {
			f := Row{"workspace_id": x.ws, "sheet_id": r.I("id"), "name": platform.Trunc(100, c.F("name")), "intro": platform.Trunc(2000, c.F("intro")), "rev": r.I("rev"), "doc": small.JSON(), "fields": asJSON(fields), "outs": asJSON(outs), "day_most": most, "keep_days": keep, "ceiling": limit, "updated_at": platform.Now()}
			if id > 0 {
				if _, err := x.load("forms", id); err != nil {
					return err
				}
				if err := x.Run("UPDATE forms SET name=?,intro=?,rev=?,doc=?,fields=?,outs=?,day_most=?,keep_days=?,ceiling=?,updated_at=? WHERE id=?", f["name"], f["intro"], f["rev"], f["doc"], f["fields"], f["outs"], most, keep, limit, platform.Now(), id); err != nil {
					return err
				}
			} else {
				if err := x.room("forms", "forms"); err != nil {
					return err
				}
				f["token"], f["user_id"], f["created_at"] = platform.Token(16), x.uid, platform.Now()
				if id, err = x.Insert("forms", f); err != nil {
					return err
				}
			}
			return x.useDoc(small, "form", id)
		}); err != nil {
			return err
		}
		c.Audit("form.save", c.F("name"))
		return c.Go(fmt.Sprintf("/app/forms/%d", id), "The form works with the sheet as it is now. Later changes on the sheet do not touch it.")
	}
	a.Member("POST /app/forms", "manager", func(c *ctx) error { return save(c, 0) })
	a.Member("GET /app/forms/{id}", "viewer", func(c *ctx) error {
		f, err := a.Record("forms", c.WSID(), c.ID("id"))
		if err != nil {
			return err
		}
		h, err := a.Record("sheets", c.WSID(), f.I("sheet_id"))
		if err != nil {
			return err
		}
		ls, err := a.DB.All("SELECT * FROM fills WHERE form_id=? ORDER BY id DESC LIMIT 50", f.I("id"))
		if err != nil {
			return err
		}
		for _, l := range ls {
			l["Vals"] = from[[]Row](l.S("vals"))
			l["Outs"] = outRows(l, 3)
		}
		models := 0
		for _, n := range from[sheet.Doc](f.S("doc")).Nodes {
			if sheet.KindOf(n.Kind).Model != "" || n.Kind == "part" {
				models++
			}
		}
		return c.Render("form", Row{"Title": f.S("name"), "F": f, "Sheet": h, "Fields": from[[]sheet.Field](f.S("fields")), "Outs": from[[]outOf](f.S("outs")), "Fills": ls, "Base": a.Cfg.BaseURL, "Models": models, "Spent": dollars(a.DB.Int(spentSum+"form_id=? AND month=?", f.I("id"), monthNow())), "Ceiling": dollars(f.I("ceiling")), "Today": a.DB.Int("SELECT COUNT(*) FROM fills WHERE form_id=? AND created_at>?", f.I("id"), platform.Now()-86400)})
	})
	a.Member("GET /app/forms/{id}/build", "manager", func(c *ctx) error {
		f, err := a.Record("forms", c.WSID(), c.ID("id"))
		if err != nil {
			return err
		}
		h, err := a.Record("sheets", c.WSID(), f.I("sheet_id"))
		if err != nil {
			return err
		}
		d, err := sheet.Parse(h.S("doc"))
		if err != nil {
			return err
		}
		fields := asks(d)
		on := map[string]string{}
		for _, o := range from[[]sheet.Field](f.S("fields")) {
			for i := range fields {
				if fields[i].Node == o.Node && fields[i].Set == o.Set {
					fields[i].Label, fields[i].Help = o.Label, o.Help
					on[fields[i].Key] = "1"
				}
			}
		}
		for _, o := range from[[]outOf](f.S("outs")) {
			on[o.Node] = o.Label
		}
		return c.Render("form_build", Row{"Title": "Change the form", "Sheet": h, "Outs": outsOf(d), "Fields": fields, "F": f, "On": on, "Ceiling": strings.TrimPrefix(dollars(f.I("ceiling")), "$")})
	})
	a.Member("POST /app/forms/{id}", "manager", func(c *ctx) error {
		f, err := a.Record("forms", c.WSID(), c.ID("id"))
		if err != nil {
			return err
		}
		switch c.F("do") {
		case "save":
			c.R.Form.Set("sheet", f.S("sheet_id"))
			return save(c, f.I("id"))
		case "on", "off":
			_, err = a.DB.Run("UPDATE forms SET status=? WHERE id=?", c.F("do"), f.I("id"))
		case "token":
			_, err = a.DB.Run("UPDATE forms SET token=? WHERE id=?", platform.Token(16), f.I("id"))
		case "delete":
			if a.DB.Int("SELECT COUNT(*) FROM fills WHERE form_id=? AND status='running'", f.I("id")) > 0 {
				return userErr("Somebody is using the form right now. Switch it off and try again in a minute.")
			}
			s.forget("f.id=?", f.I("id"))
			_, _ = a.DB.Run("DELETE FROM asset_use WHERE kind='form' AND ref=?", f.I("id"))
			_, err = a.DB.Run("DELETE FROM forms WHERE id=?", f.I("id"))
			if err == nil {
				c.Audit("form.delete", f.S("name"))
				return c.Go("/app/forms", "The form and its answers are deleted.")
			}
		default:
			return userErr("This action is not known.")
		}
		if err != nil {
			return err
		}
		c.Audit("form."+c.F("do"), f.S("name"))
		return c.Go(fmt.Sprintf("/app/forms/%d", f.I("id")), "Saved.")
	})

	a.Member("GET /app/shares", "viewer", func(c *ctx) error {
		rs, err := a.DB.All("SELECT h.id,h.name,h.token,h.rev,h.status,h.sheet_id,h.created_at,h.pages,u.name AS who FROM shares h JOIN users u ON u.id=h.user_id WHERE h.workspace_id=? ORDER BY h.id DESC", c.WSID())
		if err != nil {
			return err
		}
		for _, r := range rs {
			r["Count"] = len(from[[]page](r.S("pages")))
		}
		return c.Render("shares", Row{"Title": "Presentations", "Rows": rs, "Base": a.Cfg.BaseURL})
	})
	a.Member("POST /app/shares/{id}", "editor", func(c *ctx) error {
		r, err := a.Record("shares", c.WSID(), c.ID("id"))
		if err != nil {
			return err
		}
		if c.F("do") == "delete" {
			_, _ = a.DB.Run("DELETE FROM asset_use WHERE kind='share' AND ref=?", r.I("id"))
			_, err = a.DB.Run("DELETE FROM shares WHERE id=?", r.I("id"))
		} else {
			_, err = a.DB.Run("UPDATE shares SET status=? WHERE id=?", If(c.F("do") == "on", "on", "off"), r.I("id"))
		}
		if err != nil {
			return err
		}
		c.Audit("presentation."+If(c.F("do") == "delete", "delete", If(c.F("do") == "on", "on", "off")), r.S("name"))
		return c.Go("/app/shares", "Saved.")
	})

	a.Member("GET /app/makings", "viewer", func(c *ctx) error {
		pg := max(1, atoi(c.F("page")))
		rs, err := a.DB.All("SELECT m.id,m.status,m.say,m.sheet_id,m.fill_id,m.rev,m.created_at,m.ended_at,h.name AS sheet,COALESCE(u.name,'') AS who,(SELECT COUNT(*) FROM jobs j WHERE j.making_id=m.id) AS jobs,(SELECT SUM(CASE WHEN j.status IN ('sent','doubt') THEN j.bound ELSE j.cost END) FROM jobs j WHERE j.making_id=m.id) AS cost FROM makings m JOIN sheets h ON h.id=m.sheet_id LEFT JOIN users u ON u.id=m.user_id WHERE m.workspace_id=? AND (m.fill_id=0 OR EXISTS(SELECT 1 FROM jobs j WHERE j.making_id=m.id)) ORDER BY m.id DESC LIMIT 31 OFFSET ?", c.WSID(), (pg-1)*30)
		if err != nil {
			return err
		}
		more := len(rs) > 30
		rs = rs[:min(30, len(rs))]
		for _, r := range rs {
			r["Cost"] = dollars(r.I("cost"))
		}
		ds, err := a.DB.All("SELECT j.*,h.name AS sheet FROM jobs j JOIN sheets h ON h.id=j.sheet_id WHERE j.workspace_id=? AND j.status='doubt' ORDER BY j.id", c.WSID())
		if err != nil {
			return err
		}
		return c.Render("makings", Row{"Title": "Model requests", "Rows": rs, "Doubts": costs(ds), "Page": pg, "Prev": pg - 1, "Next": pg + 1, "More": more})
	})
	a.Member("GET /app/makings/{id}", "viewer", func(c *ctx) error {
		m, err := a.Record("makings", c.WSID(), c.ID("id"))
		if err != nil {
			return err
		}
		h, err := a.Record("sheets", c.WSID(), m.I("sheet_id"))
		if err != nil {
			return err
		}
		js, err := a.DB.All("SELECT * FROM jobs WHERE making_id=? ORDER BY id DESC LIMIT 200", m.I("id"))
		if err != nil {
			return err
		}
		n, _ := a.DB.One("SELECT COUNT(*) AS n,COALESCE(SUM(status='done'),0) AS done,COALESCE(SUM(status='sent'),0) AS sent,COALESCE(SUM(CASE WHEN status IN ('sent','doubt') THEN bound ELSE cost END),0) AS cost FROM jobs WHERE making_id=?", m.I("id"))
		who := ""
		if u, _ := a.DB.One("SELECT name FROM users WHERE id=?", m.I("user_id")); u != nil {
			who = u.S("name")
		}
		if m.S("status") == "running" || m.S("status") == "stopping" {
			c.W.Header().Set("Refresh", "3")
		}
		return c.Render("making", Row{"Title": fmt.Sprintf("Making %d", m.I("id")), "M": m, "Sheet": h, "Jobs": costs(js), "Sum": n, "Cost": dollars(n.I("cost")), "Ceiling": dollars(m.I("ceiling")), "Who": who})
	})
	a.Member("POST /app/makings/{id}/stop", "editor", partly(func(c *ctx) error {
		if err := s.stop(c.WSID(), c.ID("id")); err != nil {
			return err
		}
		c.Audit("making.stop", c.R.PathValue("id"))
		if c.F("part") != "" {
			return c.JSON(200, Row{"ok": true})
		}
		return c.Go(fmt.Sprintf("/app/makings/%d", c.ID("id")), "Nothing more is sent. What is out already is finished and kept, because it has to be paid anyway.")
	}))
	a.Member("POST /app/jobs/{id}", "editor", func(c *ctx) error {
		if err := s.settleDoubt(c.WSID(), c.UID(), c.ID("id")); err != nil {
			return err
		}
		c.Audit("request.settle", c.R.PathValue("id"))
		return c.Go("/app/makings", "The request counts as paid. The node can be made again now.")
	})

	a.Member("GET /app/money", "viewer", func(c *ctx) error {
		m := monthNow()
		by := func(q string) ([]Row, error) {
			rs, err := a.DB.All(q, c.WSID(), m)
			top := int64(1)
			for _, r := range rs {
				top = max(top, r.I("cost"))
			}
			for _, r := range rs {
				r["Cost"], r["Pct"] = dollars(r.I("cost")), r.I("cost")*100/top
			}
			return rs, err
		}
		const sum = "SUM(CASE WHEN j.status IN ('sent','doubt') THEN j.bound ELSE j.cost END) AS cost,COUNT(*) AS n"
		sh, err := by("SELECT h.id,h.name," + sum + " FROM jobs j JOIN sheets h ON h.id=j.sheet_id WHERE j.workspace_id=? AND j.month=? GROUP BY h.id ORDER BY cost DESC,h.id LIMIT 50")
		if err != nil {
			return err
		}
		cn, err := by("SELECT j.conn AS name,j.model," + sum + " FROM jobs j WHERE j.workspace_id=? AND j.month=? GROUP BY j.conn,j.model ORDER BY cost DESC LIMIT 50")
		if err != nil {
			return err
		}
		desk := a.DB.Int("SELECT COALESCE((SELECT ceiling FROM desks WHERE workspace_id=?),?)", c.WSID(), usualCeiling)
		used := a.DB.Int(spentSum+"workspace_id=? AND month=?", c.WSID(), m)
		return c.Render("money", Row{"Title": "Money", "Sheets": sh, "Conns": cn, "Used": dollars(used), "Ceiling": dollars(desk), "Plain": strings.TrimPrefix(dollars(desk), "$"), "UsedN": used, "CeilingN": max(desk, 1), "Month": time.Now().UTC().Format("January 2006"), "Doubts": a.DB.Int("SELECT COUNT(*) FROM jobs WHERE workspace_id=? AND status='doubt'", c.WSID())})
	})
	a.Member("POST /app/money", "manager", func(c *ctx) error {
		n, err := micro(c.F("ceiling"))
		if err != nil {
			return err
		}
		if _, err := a.DB.Run("INSERT INTO desks(workspace_id,ceiling) VALUES(?,?) ON CONFLICT(workspace_id) DO UPDATE SET ceiling=excluded.ceiling", c.WSID(), n); err != nil {
			return err
		}
		c.Audit("money.limit", dollars(n))
		return c.Go("/app/money", "The monthly limit is saved.")
	})
}

func costs(js []Row) []Row {
	for _, j := range js {
		j["Cost"], j["Bound"] = dollars(j.I("cost")), dollars(j.I("bound"))
	}
	return js
}

func outRows(l Row, rows int) []Row {
	out := []Row{}
	for _, o := range from[[]filledOut](l.S("outs")) {
		out = append(out, Row{"Label": o.Label, "Val": shown(o.Value, rows)})
	}
	return out
}

func (s *service) publicRoutes() {
	a := s.a
	form := func(c *ctx) (Row, error) {
		f, err := a.DB.One("SELECT f.*,w.name AS house,w.status AS alive FROM forms f JOIN workspaces w ON w.id=f.workspace_id WHERE f.token=? AND f.status='on'", c.R.PathValue("token"))
		if err == nil && (f == nil || f.S("alive") != "active") {
			err = platform.ErrNotFound
		}
		c.W.Header().Set("Referrer-Policy", "no-referrer")
		c.W.Header().Set("X-Robots-Tag", "noindex")
		return f, err
	}
	ask := func(c *ctx, f Row, bad string) error {
		d := from[sheet.Doc](f.S("doc"))
		fields := []Row{}
		for _, fd := range from[[]sheet.Field](f.S("fields")) {
			st := *sheet.KindOf(d.Nodes[fd.Node].Kind).Setting(fd.Set)
			val := fd.Usual
			if bad != "" && st.Type != "picture" {
				val = c.F(fd.Key)
			}
			fields = append(fields, Row{"Key": fd.Key, "Label": fd.Label, "Help": fd.Help, "Type": st.Type, "Options": st.Options, "Value": val})
		}
		if bad != "" {
			c.W.WriteHeader(http.StatusUnprocessableEntity)
		}
		return c.Render("ask", Row{"Title": f.S("name"), "F": f, "Fields": fields, "Bad": bad})
	}
	a.Public("GET /f/{token}", func(c *ctx) error {
		f, err := form(c)
		if err != nil {
			return err
		}
		return ask(c, f, "")
	})
	a.Public("POST /f/{token}", func(c *ctx) error {
		f, err := form(c)
		if err != nil {
			return err
		}
		if c.F("website") != "" { // only programs fill in this field
			return c.Go("/f/"+f.S("token"), "")
		}
		if !a.Allow("form:"+c.IP(), 20, time.Hour) {
			return ask(c, f, "You have sent this form very often. Try again in an hour.")
		}
		t, err := s.fillForm(f, c)
		if err != nil {
			if ue, ok := err.(platform.UserError); ok {
				return ask(c, f, ue.Error())
			}
			return err
		}
		return c.Go("/f/"+f.S("token")+"/"+t, "")
	})
	answer := func(c *ctx) (Row, Row, error) {
		f, err := form(c)
		if err != nil {
			return nil, nil, err
		}
		l, err := a.DB.One("SELECT * FROM fills WHERE token=? AND form_id=?", c.R.PathValue("fill"), f.I("id"))
		if err == nil && l == nil {
			err = platform.ErrNotFound
		}
		return f, l, err
	}
	a.Public("GET /f/{token}/{fill}", func(c *ctx) error {
		f, l, err := answer(c)
		if err != nil {
			return err
		}
		if l.S("status") == "running" {
			c.W.Header().Set("Refresh", "2")
		}
		return c.Render("answer", Row{"Title": f.S("name"), "F": f, "L": l, "Outs": outRows(l, 200), "Pics": "/f/" + f.S("token") + "/" + l.S("token") + "/"})
	})
	a.Public("GET /f/{token}/{fill}/{hash}", func(c *ctx) error {
		f, l, err := answer(c)
		if err != nil {
			return err
		}
		h := c.R.PathValue("hash")
		for i, o := range from[[]filledOut](l.S("outs")) {
			if h == "table"+strconv.Itoa(i+1)+".csv" && o.Value.Kind == "table" {
				c.W.Header().Set("Content-Type", "text/csv; charset=utf-8")
				attach(c, fileName(o.Label)+".csv")
				_, err := c.W.Write(o.Value.CSV(func(string) string { return "(picture)" }))
				return err
			}
			if slices.Contains(o.Value.Pics(), h) {
				return s.send(c, f.I("workspace_id"), h, "picture")
			}
		}
		return platform.ErrNotFound
	})
	pres := func(c *ctx) (Row, []page, error) {
		r, err := a.DB.One("SELECT h.*,w.name AS house,w.status AS alive FROM shares h JOIN workspaces w ON w.id=h.workspace_id WHERE h.token=? AND h.status='on'", c.R.PathValue("token"))
		if err == nil && (r == nil || r.S("alive") != "active") {
			err = platform.ErrNotFound
		}
		c.W.Header().Set("Referrer-Policy", "no-referrer")
		c.W.Header().Set("X-Robots-Tag", "noindex")
		return r, from[[]page](r.S("pages")), err
	}
	a.Public("GET /p/{token}", func(c *ctx) error {
		r, ps, err := pres(c)
		if err != nil {
			return err
		}
		return c.Render("present", Row{"Title": r.S("name"), "Pages": show(ps, 60), "Open": []string{}, "Pics": "/p/" + r.S("token") + "/", "Outside": true, "House": r.S("house"), "At": r.I("created_at")})
	})
	a.Public("GET /p/{token}/{hash}", func(c *ctx) error {
		r, ps, err := pres(c)
		if err != nil {
			return err
		}
		h := c.R.PathValue("hash")
		for _, p := range ps {
			if slices.Contains(p.Value.Pics(), h) {
				return s.send(c, r.I("workspace_id"), h, "picture")
			}
		}
		return platform.ErrNotFound
	})
}

// api lets other programs read sheets and use forms.
func (s *service) api() {
	a := s.a
	sheetRow := func(r Row) Row {
		return Row{"id": r.I("id"), "name": r.S("name"), "step": r.I("rev"), "status": r.S("status"), "updated_at": r.I("updated_at")}
	}
	a.API("GET /api/v1/sheets", "viewer", func(c *ctx) error {
		rs, err := a.DB.All("SELECT id,name,rev,status,updated_at FROM sheets WHERE workspace_id=? ORDER BY id DESC LIMIT 200", c.WSID())
		if err != nil {
			return err
		}
		out := []Row{}
		for _, r := range rs {
			out = append(out, sheetRow(r))
		}
		return c.JSON(200, Row{"data": out})
	})
	a.API("GET /api/v1/sheets/{id}", "viewer", func(c *ctx) error {
		r, err := s.sheet(c)
		if err != nil {
			return err
		}
		v, err := s.look(c.WSID(), r)
		if err != nil {
			return err
		}
		out := sheetRow(r)
		ns := []Row{}
		for _, id := range v.doc.Order() {
			n, nv := v.doc.Nodes[id], v.view.Nodes[id]
			ns = append(ns, Row{"id": id, "title": n.Title, "kind": n.Kind, "state": nv.State, "note": nv.Say, "result": apiValue(nv.Value, 0)})
		}
		out["nodes"] = ns
		return c.JSON(200, out)
	})
	a.API("GET /api/v1/sheets/{id}/nodes/{node}", "viewer", func(c *ctx) error {
		r, err := s.sheet(c)
		if err != nil {
			return err
		}
		v, err := s.look(c.WSID(), r)
		if err != nil {
			return err
		}
		n := v.doc.Nodes[c.R.PathValue("node")]
		if n == nil {
			return platform.ErrNotFound
		}
		nv := v.view.Nodes[n.ID]
		return c.JSON(200, Row{"id": n.ID, "title": n.Title, "kind": n.Kind, "state": nv.State, "note": nv.Say, "settings": settingsOf(n), "inputs": nv.From, "result": apiValue(nv.Value, sheet.MaxRows)})
	})
	a.API("GET /api/v1/pictures/{hash}", "viewer", func(c *ctx) error {
		return s.send(c, c.WSID(), c.R.PathValue("hash"), "picture")
	})
	a.API("GET /api/v1/forms", "viewer", func(c *ctx) error {
		rs, err := a.DB.All("SELECT * FROM forms WHERE workspace_id=? ORDER BY id", c.WSID())
		if err != nil {
			return err
		}
		out := []Row{}
		for _, f := range rs {
			fs := []Row{}
			for _, x := range from[[]sheet.Field](f.S("fields")) {
				fs = append(fs, Row{"key": x.Key, "label": x.Label, "usual": x.Usual})
			}
			out = append(out, Row{"id": f.I("id"), "name": f.S("name"), "status": f.S("status"), "fields": fs})
		}
		return c.JSON(200, Row{"data": out})
	})
	a.API("POST /api/v1/forms/{id}/answers", "editor", func(c *ctx) error {
		f, err := a.Record("forms", c.WSID(), c.ID("id"))
		if err != nil {
			return err
		}
		if f.S("status") != "on" {
			return userErr("This form is switched off.")
		}
		_ = c.F("x")
		t, err := s.fillForm(f, c)
		if err != nil {
			return err
		}
		return c.JSON(202, Row{"answer": t, "status": "running"})
	})
	a.API("GET /api/v1/answers/{token}", "viewer", func(c *ctx) error {
		l, err := a.DB.One("SELECT * FROM fills WHERE token=? AND workspace_id=?", c.R.PathValue("token"), c.WSID())
		if err != nil {
			return err
		}
		if l == nil {
			return platform.ErrNotFound
		}
		outs := []Row{}
		for _, o := range from[[]filledOut](l.S("outs")) {
			outs = append(outs, Row{"label": o.Label, "result": apiValue(o.Value, sheet.MaxRows)})
		}
		return c.JSON(200, Row{"answer": l.S("token"), "status": l.S("status"), "note": l.S("say"), "results": outs})
	})
}

// apiValue writes a value for other programs. rows is 0 for a short form.
func apiValue(v *sheet.Value, rows int) any {
	if v == nil {
		return nil
	}
	pic := func(h string) string { return "/api/v1/pictures/" + h }
	switch v.Kind {
	case "text":
		return Row{"kind": "text", "text": If(rows == 0, platform.Trunc(500, v.Text), v.Text), "fingerprint": v.Hash()}
	case "picture":
		return Row{"kind": "picture", "picture": pic(v.Pic), "fingerprint": v.Hash()}
	}
	out := Row{"kind": "table", "columns": v.Cols, "count": len(v.Rows), "fingerprint": v.Hash()}
	if rows > 0 {
		rs := make([][]string, len(v.Rows))
		for i, r := range v.Rows {
			for _, cl := range r {
				rs[i] = append(rs[i], If(cl.P != "", pic(cl.P), cl.T))
			}
		}
		out["rows"] = rs
	}
	return out
}
