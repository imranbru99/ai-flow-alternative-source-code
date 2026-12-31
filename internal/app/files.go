package app

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"io"
	"net/http"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/imranbru99/ai-flow-alternative-source-code/internal/agent"
	"github.com/imranbru99/ai-flow-alternative-source-code/internal/pic"
	"github.com/imranbru99/ai-flow-alternative-source-code/internal/platform"
	"github.com/imranbru99/ai-flow-alternative-source-code/internal/sheet"
)

const (
	pieceMost  = 4 << 20
	fileMost   = 25 << 20
	sheetMost  = 60 << 20
	fileFormat = "pasteup-sheet-1"
)

// Large files arrive in pieces, because one request may carry 6 MB at most.
func (s *service) openUpload(c *ctx) error {
	if s.a.DB.Int("SELECT SUM(bytes) FROM uploads WHERE workspace_id=?", c.WSID()) > 200<<20 {
		return userErr("Too many unfinished uploads. They are removed after a day.")
	}
	if !s.a.Allow(fmt.Sprint("upload:", c.UID()), 60, time.Hour) {
		return userErr("Too many uploads in one hour.")
	}
	t := platform.Token(16)
	if _, err := s.a.DB.Insert("uploads", Row{"workspace_id": c.WSID(), "user_id": c.UID(), "token": t, "name": platform.Trunc(200, c.F("name")), "created_at": platform.Now()}); err != nil {
		return err
	}
	return c.JSON(200, Row{"token": t})
}

func (s *service) addPiece(c *ctx) error {
	b, err := io.ReadAll(io.LimitReader(c.R.Body, pieceMost+1))
	if err != nil {
		return userErr("The piece did not arrive.")
	}
	if len(b) == 0 || len(b) > pieceMost {
		return userErr("A piece holds 1 byte to 4 MB.")
	}
	return s.do(c, func(x *act) error {
		u, err := x.One("SELECT * FROM uploads WHERE token=? AND workspace_id=? AND user_id=?", c.R.PathValue("token"), x.ws, x.uid)
		if err != nil {
			return err
		}
		if u == nil {
			return platform.ErrNotFound
		}
		if c.ID("n") != u.I("bits") {
			return userErr("The pieces have to arrive in order.")
		}
		if u.I("bytes")+int64(len(b)) > sheetMost {
			return userErr("The file is larger than 60 MB.")
		}
		if _, err := x.Insert("upload_bits", Row{"upload_id": u.I("id"), "n": u.I("bits"), "data": b}); err != nil {
			return err
		}
		x.later(func() { _ = c.JSON(200, Row{"ok": true}) })
		return x.Run("UPDATE uploads SET bits=bits+1,bytes=bytes+? WHERE id=?", len(b), u.I("id"))
	})
}

// arrived reads an uploaded file, whether it came in pieces or with the form.
func (s *service) arrived(c *ctx, most int64) (b []byte, name string, err error) {
	if t := c.F("upload"); t != "" {
		u, err := s.a.DB.One("SELECT * FROM uploads WHERE token=? AND workspace_id=? AND user_id=?", t, c.WSID(), c.UID())
		if err != nil || u == nil {
			return nil, "", errors.Join(err, userErr("This upload is not here any more."))
		}
		if u.I("bytes") > most {
			return nil, "", userErr("The file is larger than %d MB.", most>>20)
		}
		rs, err := s.a.DB.Query("SELECT data FROM upload_bits WHERE upload_id=? ORDER BY n", u.I("id"))
		if err != nil {
			return nil, "", err
		}
		defer rs.Close()
		var all bytes.Buffer
		for rs.Next() {
			var p []byte
			if err := rs.Scan(&p); err != nil {
				return nil, "", err
			}
			all.Write(p)
		}
		if err := rs.Err(); err != nil {
			return nil, "", err
		}
		rs.Close()
		_, _ = s.a.DB.Run("DELETE FROM uploads WHERE id=?", u.I("id"))
		return all.Bytes(), u.S("name"), nil
	}
	return sentFile(c, "file", most)
}

func sentFile(c *ctx, field string, most int64) ([]byte, string, error) {
	f, h, err := c.R.FormFile(field)
	if errors.Is(err, http.ErrMissingFile) || errors.Is(err, http.ErrNotMultipart) {
		return nil, "", nil
	}
	if err != nil {
		return nil, "", userErr("The file did not arrive. One request carries at most 6 MB.")
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, most+1))
	if err != nil {
		return nil, "", err
	}
	if int64(len(b)) > most {
		return nil, "", userErr("The file is larger than %d MB.", most>>20)
	}
	return b, h.Filename, nil
}

// placeFile turns an uploaded file into a node, or gives it to a node that is there already.
func (s *service) placeFile(c *ctx, id int64) (string, error) {
	b, name, err := s.arrived(c, fileMost)
	if err != nil {
		return "", err
	}
	if len(b) == 0 {
		return "", userErr("Choose a file.")
	}
	title := platform.Trunc(80, strings.TrimSpace(strings.TrimSuffix(path.Base(strings.ReplaceAll(name, "\\", "/")), path.Ext(name))))
	if title == "" || title == "." || title == "/" {
		title = "File"
	}
	var kind, key, val string
	var kept *pic.Kept
	head := strings.ToLower(string(bytes.TrimSpace(b[:min(len(b), 400)])))
	switch {
	case pic.Kind(b) != "":
		if err := pic.Guard(func() (e error) { kept, e = pic.Keep(b); return e }); err != nil {
			return "", told(err)
		}
		kind, key = "picture", "file"
	case strings.Contains(head, "<svg") || strings.HasSuffix(strings.ToLower(name), ".svg"):
		return "", userErr("SVG files are not accepted because they can contain programs. Save the picture as PNG.")
	case !utf8.Valid(b) || bytes.ContainsRune(b, 0):
		return "", userErr("This file is neither a text, nor a table, nor a PNG, JPEG, GIF or WebP picture.")
	case strings.HasSuffix(strings.ToLower(name), ".csv") || strings.HasSuffix(strings.ToLower(name), ".tsv"):
		if _, err := sheet.ReadTable(string(b)); err != nil {
			return "", told(err)
		}
		kind, key, val = "table", "csv", string(b)
	default:
		kind, key, val = "text", "text", string(b)
	}
	nid := c.F("node")
	err = s.change(c.WSID(), c.UID(), func(x *act) error {
		r, err := x.load("sheets", id)
		if err != nil {
			return err
		}
		if kept != nil {
			if val, err = x.keep(kept, "sheet", id); err != nil {
				return told(err)
			}
		}
		d, err := sheet.Parse(r.S("doc"))
		if err != nil {
			return err
		}
		var ops []sheet.Op
		if nid != "" {
			n := d.Nodes[nid]
			if n == nil {
				return platform.ErrNotFound
			}
			if n.Kind != kind {
				return userErr("This node needs another kind of file.")
			}
			t := n.Take(c.F("take"))
			now := n.Get(t, key)
			ops = []sheet.Op{{Do: "set", ID: nid, Take: c.F("take"), Key: key, To: val, Was: &now}}
		} else {
			nid = newID()
			ops = []sheet.Op{{Do: "add", Node: &sheet.Node{ID: nid, Kind: kind, Title: title, X: atoi(c.F("x")), Y: atoi(c.F("y")), Set: map[string]string{key: val}, Takes: []sheet.Take{{ID: "a1"}}, Chosen: "a1"}}}
		}
		_, err = x.alter(id, ops, describe(d, ops), "edit", 0)
		return err
	})
	return nid, err
}

func atoi(s string) int { n, _ := strconv.Atoi(strings.TrimSpace(s)); return n }

var (
	titleTag = regexp.MustCompile(`(?is)<title[^>]*>(.*?)</title>`)
	bodyTag  = regexp.MustCompile(`(?i)<body`)
)

// readPage loads a public page as text. Private addresses are refused, also behind a redirect.
func (s *service) readPage(address string) (string, error) {
	if !strings.HasPrefix(address, "https://") && !strings.HasPrefix(address, "http://") {
		return "", userErr("Write a full address that begins with https://.")
	}
	limit, cancel := context.WithTimeout(s.bg, 30*time.Second)
	defer cancel()
	rq, err := http.NewRequestWithContext(limit, "GET", address, nil)
	if err != nil {
		return "", userErr("This address is not valid.")
	}
	rq.Header.Set("User-Agent", "Mozilla/5.0 (compatible; PasteupReader/1.0)")
	cl := agent.Client(s.a.Cfg.AllowPrivateNet, 30*time.Second)
	defer cl.CloseIdleConnections()
	rs, err := cl.Do(rq)
	if err != nil {
		return "", userErr("The page could not be reached. Private and local addresses are blocked.")
	}
	defer rs.Body.Close()
	if rs.StatusCode != 200 {
		return "", userErr("The page answered with status %d.", rs.StatusCode)
	}
	b, err := io.ReadAll(io.LimitReader(rs.Body, 3<<20))
	if err != nil {
		return "", userErr("The page broke off.")
	}
	t, ct := strings.ToValidUTF8(string(b), "�"), rs.Header.Get("Content-Type")
	switch {
	case strings.Contains(ct, "html"):
		head := ""
		if m := titleTag.FindStringSubmatch(t); m != nil {
			words, _, _ := strings.Cut(m[1], "<") // a title holds no elements
			head = strings.Join(strings.Fields(html.UnescapeString(words)), " ") + "\n"
		}
		if at := bodyTag.FindStringIndex(t); at != nil {
			t = t[at[0]:]
		}
		t = head + agent.Text(t)
	case strings.HasPrefix(ct, "text/"), strings.Contains(ct, "json"):
	default:
		return "", userErr("This address does not lead to a text.")
	}
	t = strings.TrimSpace(strings.ReplaceAll(t, "\x00", ""))
	if t == "" {
		return "", userErr("The page has no text. It may be built by a program in the browser.")
	}
	for len(t) > 90000 {
		t = platform.Trunc(len([]rune(t))*9/10, t)
	}
	return t, nil
}

// fileName makes a harmless name for a file out of a title.
func fileName(s string) string {
	s = strings.Map(func(r rune) rune {
		if unicode.IsLetter(r) || unicode.IsDigit(r) || unicode.IsMark(r) {
			return r
		}
		return '-'
	}, s)
	for strings.Contains(s, "--") {
		s = strings.ReplaceAll(s, "--", "-")
	}
	r := []rune(strings.Trim(s, "-"))
	if len(r) > 50 {
		r = r[:50]
	}
	if len(r) == 0 {
		return "result"
	}
	return string(r)
}

func ext(kind string) string { return If(kind == "image/png", ".png", ".jpg") }

// results writes everything that is ready as one ZIP file, with a list of what it was made from.
func (s *service) results(w io.Writer, ws int64, r Row, only string) error {
	v, err := s.look(ws, r)
	if err != nil {
		return err
	}
	z := zip.NewWriter(w)
	now := time.Now()
	put := func(name string, b []byte) error {
		f, err := z.CreateHeader(&zip.FileHeader{Name: name, Method: zip.Deflate, Modified: now})
		if err == nil {
			_, err = f.Write(b)
		}
		return err
	}
	list := []Row{}
	no := 0
	for _, id := range v.doc.Order() {
		n, nv := v.doc.Nodes[id], v.view.Nodes[id]
		if n.Kind == "note" || only != "" && id != only {
			continue
		}
		no++
		base := fmt.Sprintf("%02d-%s", no, fileName(n.Title))
		entry := Row{"title": n.Title, "kind": n.Kind, "state": nv.State, "settings": settingsOf(n), "inputs": nv.From}
		if len(n.Takes) > 1 {
			entry["version"] = takeName(n, n.Chosen)
		}
		if val := nv.Value; val != nil {
			entry["fingerprint"] = val.Hash()
			switch val.Kind {
			case "text":
				entry["file"] = base + ".txt"
				err = put(base+".txt", []byte(val.Text))
			case "picture":
				b, kind, e := s.data(ws, val.Pic, false)
				if e != nil {
					continue
				}
				entry["file"] = base + ext(kind)
				err = put(base+ext(kind), b)
			case "table":
				names := map[string]string{}
				for i, row := range val.Rows {
					for _, cell := range row {
						if cell.P == "" || names[cell.P] != "" {
							continue
						}
						b, kind, e := s.data(ws, cell.P, false)
						if e != nil {
							continue
						}
						label := ""
						for _, t := range row {
							if t.T != "" {
								label = "-" + fileName(t.T)
								break
							}
						}
						names[cell.P] = fmt.Sprintf("%s/%04d%s%s", base, i+1, label, ext(kind))
						if err := put(names[cell.P], b); err != nil {
							return err
						}
					}
				}
				entry["file"] = base + ".csv"
				err = put(base+".csv", val.CSV(func(h string) string { return names[h] }))
			}
			if err != nil {
				return err
			}
		}
		list = append(list, entry)
	}
	b, _ := json.MarshalIndent(Row{"sheet": r.S("name"), "step": v.rev, "written": now.UTC().Format(time.RFC3339), "nodes": list}, "", "  ")
	if err := put("made-from.json", b); err != nil {
		return err
	}
	return z.Close()
}

func settingsOf(n *sheet.Node) map[string]string {
	out := map[string]string{}
	for _, k := range sheet.KindOf(n.Kind).Settings {
		if k.Type != "model" {
			if v := n.Get(n.Take(n.Chosen), k.Key); v != "" {
				out[k.Key] = platform.Trunc(2000, v)
			}
		}
	}
	return out
}

func takeName(n *sheet.Node, id string) string {
	for i, t := range n.Takes {
		if t.ID == id {
			if t.Name != "" {
				return t.Name
			}
			return "Version " + string(rune('A'+i))
		}
	}
	return ""
}

// sheetFile is a whole sheet as one file. Keys and addresses of model connections are never part of it.
type sheetFile struct {
	Format   string               `json:"format"`
	Name     string               `json:"name"`
	Doc      *sheet.Doc           `json:"sheet"`
	Models   map[string]modelHint `json:"models,omitempty"`
	Parts    []partFile           `json:"parts,omitempty"`
	Results  []resultFile         `json:"results,omitempty"`
	Pictures map[string]string    `json:"pictures,omitempty"`
}

type modelHint struct {
	Name, Kind, Model string
}

type partFile struct {
	ID     string        `json:"id"`
	V      string        `json:"v"`
	Name   string        `json:"name"`
	Help   string        `json:"help"`
	Doc    *sheet.Doc    `json:"sheet"`
	Fields []sheet.Field `json:"fields"`
	Out    string        `json:"out"`
}

type resultFile struct {
	Node  string          `json:"node"`
	Take  string          `json:"take"`
	Row   string          `json:"row,omitempty"`
	Value *sheet.Value    `json:"value"`
	Made  json.RawMessage `json:"made"`
}

// eachSet visits the settings of all nodes and versions.
func eachSet(d *sheet.Doc, fn func(n *sheet.Node, set map[string]string)) {
	for _, n := range d.Nodes {
		fn(n, n.Set)
		for i := range n.Takes {
			fn(n, n.Takes[i].Set)
		}
	}
}

func (s *service) export(w io.Writer, ws int64, r Row) error {
	v, err := s.look(ws, r)
	if err != nil {
		return err
	}
	d := v.doc.Clone()
	f := sheetFile{Format: fileFormat, Name: r.S("name"), Doc: d, Models: map[string]modelHint{}, Pictures: map[string]string{}}
	conns, pics := s.conns(ws), []string{}
	need := func(h string) {
		if len(h) == 32 && !slices.Contains(pics, h) {
			pics = append(pics, h)
		}
	}
	var clean func(d *sheet.Doc)
	seen := map[string]bool{}
	clean = func(d *sheet.Doc) {
		eachSet(d, func(n *sheet.Node, set map[string]string) {
			if m := set["model"]; m != "" {
				if c := conns[m]; c != nil {
					f.Models[m] = modelHint{c.Name, c.Kind, c.Model}
				} else {
					set["model"] = ""
				}
			}
			need(set["file"])
			for k, v := range set {
				if strings.HasPrefix(k, "f_") {
					need(v)
				}
			}
		})
		for _, n := range d.Nodes {
			for i := range n.Takes {
				n.Takes[i].Hold = nil
			}
			if n.Kind != "part" {
				continue
			}
			for i := range n.Takes {
				id, ver := n.Get(&n.Takes[i], "part"), n.Get(&n.Takes[i], "v")
				if p := s.part(ws, int64(atoi(id)), atoi(ver)); p != nil && !seen[id+"/"+ver] {
					seen[id+"/"+ver] = true
					clean(p.Doc) // parts inside come first
					help, _ := s.a.DB.One("SELECT help FROM parts WHERE id=?", p.ID)
					f.Parts = append(f.Parts, partFile{id, ver, p.Name, help.S("help"), p.Doc, p.Fields, p.Out})
				}
			}
		}
	}
	clean(d)
	for id, n := range v.doc.Nodes { // answers of models go along, so that nobody has to pay for them again
		if sheet.KindOf(n.Kind).Model == "" {
			continue
		}
		for _, t := range v.view.Nodes[id].Takes {
			add := func(row string, res int64, val *sheet.Value) {
				m, _ := s.a.DB.One("SELECT made FROM results WHERE id=?", res)
				if m == nil || val == nil {
					return
				}
				for _, p := range val.Pics() {
					need(p)
				}
				f.Results = append(f.Results, resultFile{id, t.ID, row, val, json.RawMessage(m.S("made"))})
			}
			if len(t.Rows) == 0 {
				add("", t.Result, t.Value)
			}
			done := map[string]bool{}
			for _, rw := range t.Rows {
				if rw.State == "done" && !done[rw.Key] {
					done[rw.Key] = true
					add(rw.Key, rw.Result, If(rw.Out.P != "", sheet.Picture(rw.Out.P), sheet.Text(rw.Out.T)))
				}
			}
		}
	}
	z := zip.NewWriter(w)
	for _, h := range pics {
		b, kind, err := s.data(ws, h, false)
		if err != nil {
			continue
		}
		f.Pictures[h] = "pictures/" + h + ext(kind)
		p, err := z.CreateHeader(&zip.FileHeader{Name: f.Pictures[h], Method: zip.Store})
		if err != nil {
			return err
		}
		if _, err := p.Write(b); err != nil {
			return err
		}
	}
	p, err := z.Create("sheet.json")
	if err != nil {
		return err
	}
	if err := json.NewEncoder(p).Encode(f); err != nil {
		return err
	}
	return z.Close()
}

var errFile = userErr("This is not a sheet file from Pasteup, or it is damaged.")

// bring reads a sheet file. Everything in it is checked like input from a stranger.
func (s *service) bring(ws, uid int64, b []byte) (int64, error) {
	z, err := zip.NewReader(bytes.NewReader(b), int64(len(b)))
	if err != nil {
		return 0, errFile
	}
	if len(z.File) > 6000 {
		return 0, userErr("The file holds too many pictures.")
	}
	read := func(name string, most int64) ([]byte, error) {
		for _, f := range z.File {
			if f.Name != name {
				continue
			}
			rc, err := f.Open()
			if err != nil {
				return nil, errFile
			}
			defer rc.Close()
			b, err := io.ReadAll(io.LimitReader(rc, most+1)) // the size in the list of a ZIP file can lie
			if err != nil || int64(len(b)) > most {
				return nil, errFile
			}
			return b, nil
		}
		return nil, errFile
	}
	raw, err := read("sheet.json", 40<<20)
	if err != nil {
		return 0, err
	}
	var f sheetFile
	if json.Unmarshal(raw, &f) != nil || f.Format != fileFormat || f.Doc == nil {
		return 0, errFile
	}
	if len(f.Parts) > 100 || len(f.Results) > 20000 || len(f.Pictures) > 5000 {
		return 0, userErr("The file holds more than this program reads.")
	}
	if err := f.Doc.Check(); err != nil {
		return 0, told(err)
	}
	made := map[string]*pic.Kept{}
	for h, name := range f.Pictures {
		if len(h) != 32 {
			return 0, errFile
		}
		data, err := read(name, fileMost)
		if err != nil {
			return 0, err
		}
		var k *pic.Kept
		if err := pic.Guard(func() (e error) { k, e = pic.Keep(data); return e }); err != nil {
			return 0, told(fmt.Errorf("a picture in the file cannot be used: %w", err))
		}
		made[h] = k
	}
	name := strings.TrimSpace(platform.Trunc(110, f.Name))
	if name == "" {
		name = "Imported sheet"
	}
	conns := s.conns(ws)
	var id int64
	err = s.change(ws, uid, func(x *act) error {
		var err error
		if id, err = x.addSheet(name, sheet.New()); err != nil {
			return err
		}
		now := map[string]string{}
		for h, k := range made {
			if now[h], err = x.keep(k, "sheet", id); err != nil {
				return told(err)
			}
		}
		parts := map[string]int64{}
		fix := func(d *sheet.Doc) error {
			var bad error
			eachSet(d, func(n *sheet.Node, set map[string]string) {
				if m := set["model"]; m != "" {
					hint := f.Models[m]
					set["model"] = ""
					for _, cid := range sortedKeys(conns) {
						if c := conns[cid]; c.Name == hint.Name && c.Kind == hint.Kind && c.Model == hint.Model {
							set["model"] = cid
						}
					}
				}
				if h := set["file"]; h != "" {
					set["file"] = now[h]
				}
				for k, v := range set {
					if strings.HasPrefix(k, "f_") && now[v] != "" {
						set[k] = now[v]
					}
				}
			})
			for _, n := range d.Nodes {
				for i := range n.Takes {
					n.Takes[i].Hold = nil
				}
				if n.Kind != "part" {
					continue
				}
				sets := []map[string]string{n.Set}
				for i := range n.Takes {
					sets = append(sets, n.Takes[i].Set)
				}
				for _, set := range sets {
					if set["part"] == "" {
						continue
					}
					p := parts[set["part"]+"/"+set["v"]]
					if p == 0 {
						bad = userErr("The file names a part that is not in it.")
						return bad
					}
					set["part"], set["v"] = strconv.FormatInt(p, 10), "1"
				}
			}
			return bad
		}
		for _, p := range f.Parts {
			if p.Doc == nil {
				return errFile
			}
			if err := p.Doc.Check(); err != nil {
				return told(err)
			}
			if err := fix(p.Doc); err != nil {
				return err
			}
			pid, err := x.addPart(platform.Trunc(80, p.Name)+" (imported)", platform.Trunc(500, p.Help), p.Doc, p.Fields, p.Out, 0)
			if err != nil {
				return err
			}
			parts[p.ID+"/"+p.V] = pid
		}
		if err := fix(f.Doc); err != nil {
			return err
		}
		used := 0
		for _, r := range f.Results {
			n := f.Doc.Nodes[r.Node]
			if n == nil || r.Value == nil || n.Take(r.Take) == nil || sheet.KindOf(n.Kind).Model == "" || used >= 6000 {
				continue
			}
			v := &sheet.Value{Kind: r.Value.Kind}
			switch {
			case n.Kind == "write" && v.Kind == "text" && len(r.Value.Text) <= sheet.MaxText:
				v.Text = r.Value.Text
			case n.Kind == "paint" && v.Kind == "picture" && now[r.Value.Pic] != "":
				v.Pic = now[r.Value.Pic]
			default:
				return errFile
			}
			m := map[string]any{}
			if len(r.Made) > 200000 || json.Unmarshal(r.Made, &m) != nil {
				m = map[string]any{}
			}
			// a file can claim anything, so its results never stand for work that this server has done itself
			rid, err := x.Insert("results", Row{"workspace_id": ws, "sheet_id": id, "scope": sheetScope(id), "fp": "", "path": r.Node, "take": r.Take, "row": platform.Trunc(12, r.Row), "kind": n.Kind, "status": "done", "value": asJSON(v), "made": asJSON(m), "origin": "file", "user_id": uid, "created_at": platform.Now()})
			if err != nil {
				return err
			}
			t := n.Take(r.Take)
			if t.Hold == nil {
				t.Hold = map[string]int64{}
			}
			t.Hold[r.Row] = rid
			used++
		}
		if err := f.Doc.Check(); err != nil {
			return told(err)
		}
		js := f.Doc.JSON()
		if err := x.Run("UPDATE sheets SET doc=? WHERE id=?", js, id); err != nil {
			return err
		}
		if err := x.useDoc(f.Doc, "sheet", id); err != nil {
			return err
		}
		x.later(func() { s.settle(ws, id) })
		return x.Run("UPDATE stands SET doc=? WHERE sheet_id=? AND rev=0", js, id)
	})
	return id, err
}
