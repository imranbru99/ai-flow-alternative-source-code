package app

import (
	"errors"
	"fmt"
	"strconv"

	"github.com/imranbru99/ai-flow-alternative-source-code/internal/platform"
	"github.com/imranbru99/ai-flow-alternative-source-code/internal/sheet"
)

// settled makes all exact pictures of a sheet at once and waits for them.
func (s *service) settled(ws, id int64) error {
	for range 40 {
		r, err := s.a.DB.One("SELECT * FROM sheets WHERE id=?", id)
		if err != nil || r == nil {
			return errors.Join(err, platform.ErrNotFound)
		}
		v, err := s.look(ws, r)
		if err != nil {
			return err
		}
		js := heavy(v.view.Need)
		if len(js) == 0 {
			s.cover(ws, id, v.doc, v.view)
			return nil
		}
		if err := s.exact(ws, id, 0, sheetScope(id), v.rev, js, func() {}); err != nil {
			return err
		}
	}
	return errors.New("the sheet does not come to rest")
}

const (
	dusk   = "#f7d9a8 #ee8a4a #a8607a #5b4a78 #28304f"
	meadow = "#fdf3dc #d7263d #f2b134 #3f7d58 #1c4a3a"
	lake   = "#e8f3ee #f2b134 #7fb7a3 #2f7f79 #12423f"
	night  = "#1f2a4d #f6e27a #3d4f7d #2a3a63 #101833"
)

// Seed fills the demo workspace with the work of an invented garden.
func Seed(a *platform.App, ws, owner int64) error {
	s := services[a]
	who := map[string]int64{"owner": owner}
	for _, r := range []string{"manager", "editor", "viewer"} {
		who[r] = a.DB.Int("SELECT user_id FROM members WHERE workspace_id=? AND role=?", ws, r)
	}
	now := platform.Now()
	for i, p := range [][3]string{
		{"Why the pale blue lines do not show", "Boards for pasting up pages had a grid that the camera could not see. A good tool stays out of the picture in the same way.", "For most of the last century a page was glued together before it was printed. The board underneath had fine lines in a light blue. Film for printing did not react to that blue, so the lines helped the person at the table and were gone in the result.\n\nThe same is true for the lines on a sheet in Pasteup. They connect a headline with the poster it stands on. Nobody who sees the poster has to know that they exist.\n\nIt is a useful question for every helper in a process: does it show in the result? If it does, was that wanted?"},
		{"Count before you ask", "Many jobs that go to a language model are counting, cutting and comparing. Rules do them exactly and for nothing.", "Is this text shorter than 280 signs? Which of these rows is out of stock? What is 8.40 with nineteen percent on top? Can people read yellow on white?\n\nNone of these questions needs a model. A rule gives the same answer every time, at once, and without a bill. A model gives an answer that is often right.\n\nIt pays to sort the work first. Everything with one correct answer goes to a rule. Everything with several good answers, such as a headline or the mood of a picture, may go to a person or a model. And whatever comes back goes through the rules once more: is it short enough, does it contain a word we avoid, does it fit on the label?"},
	} {
		if _, err := a.DB.Insert("posts", Row{"slug": []string{"pale-blue-lines", "count-before-you-ask"}[i], "title": p[0], "summary": p[1], "body": p[2], "published": 1, "created_at": now - int64(40-i*17)*86400}); err != nil {
			return err
		}
	}
	for _, c := range [][3]string{{"Lake green", "#12423f", "Text and panels"}, {"Dusk orange", "#ee8a4a", "Sun and accents"}, {"Night blue", "#101833", "Evening events"}, {"Poppy", "#d7263d", "Prices only"}, {"Paper", "#fdf3dc", "Ground"}} {
		if _, err := a.DB.Insert("colours", Row{"workspace_id": ws, "name": c[0], "hex": c[1], "used_for": c[2], "created_at": now - 30*86400, "updated_at": now - 30*86400}); err != nil {
			return err
		}
	}
	for _, w := range [][2]string{{"unforgettable", "Say what happens"}, {"cheap", "low price"}, {"once in a lifetime", ""}} {
		if _, err := a.DB.Insert("words", Row{"workspace_id": ws, "word": w[0], "instead": w[1], "created_at": now - 30*86400, "updated_at": now - 30*86400}); err != nil {
			return err
		}
	}
	conn, err := a.DB.Insert("connections", Row{"workspace_id": ws, "name": "Sample text model", "kind": "text", "address": "https://models.example.invalid/v1", "model": "sample-small", "secret": a.Seal("not-a-real-key"), "price_in": "0.15", "price_out": "0.60", "price_picture": "0", "most_in": 8000, "parallel": 3, "status": "on", "created_at": now - 20*86400, "updated_at": now - 20*86400})
	if err != nil {
		return err
	}
	paint, err := a.DB.Insert("connections", Row{"workspace_id": ws, "name": "Sample picture model", "kind": "picture", "address": "https://models.example.invalid/v1", "model": "sample-painter", "secret": a.Seal("not-a-real-key"), "price_in": "0", "price_out": "0", "price_picture": "0.04", "most_in": 4000, "parallel": 2, "status": "on", "created_at": now - 20*86400, "updated_at": now - 20*86400})
	if err != nil {
		return err
	}
	add := func(role, name string, b *builder, show ...string) (id int64, err error) {
		b.d.Show = show
		err = s.change(ws, who[role], func(x *act) error { id, err = x.addSheet(name, b.d); return err })
		return id, err
	}
	step := func(role string, id int64, ops ...sheet.Op) {
		if err == nil {
			_, err = s.step(ws, who[role], id, ops, false)
		}
		err = errors.Join(err, s.settled(ws, id)) // the history shows the results of every step
	}
	set := func(id, key, was, to string) sheet.Op {
		return sheet.Op{Do: "set", ID: id, Key: key, To: to, Was: &was}
	}

	// the poster
	b := newBuilder()
	b.add("brief", "text", "What it has to do", 0, 0, "text", "Say to somebody who rides past on a bicycle: there is music in the garden on Thursday evenings in July.")
	b.add("dates", "text", "When", 0, 190, "text", "Thursdays in July\n7 pm to 10 pm")
	b.add("head", "template", "Headline", 0, 350, "text", "An evening in the garden").take("b2", "", "text", "Stay until\nit is dark").take("c3", "", "text", "Summer\nevenings")
	b.add("scene", "drawing", "Scene", 0, 640, "motif", "hills", "colours", dusk, "number", "7", "width", "1200", "height", "1500").take("b2", "", "motif", "blooms", "colours", meadow, "number", "12").take("c3", "", "motif", "waves", "colours", lake, "number", "5")
	b.add("title", "letter", "With the headline", 580, 300, "text", "{{headline}}", "size", "150", "place", "top left", "width", "86", "colour", "#28304f").in("picture", "scene").in("headline", "head")
	b.add("poster", "letter", "Poster", 900, 300, "text", "{{when}}\nNorthgate Garden", "size", "54", "place", "bottom left", "font", "medium", "colour", "#ffffff").in("picture", "title").in("when", "dates")
	b.add("web", "crop", "For the website", 1220, 60, "ratio", "16:9", "place", "top").in("picture", "poster")
	b.add("square", "crop", "Square", 1220, 330, "ratio", "1:1", "place", "top").in("picture", "poster")
	b.add("colours", "palette", "Its colours", 1220, 700, "count", "5").in("picture", "poster")
	b.add("read", "contrast", "Can everybody read it?", 900, 830, "front", "#28304f", "back", "#f7d9a8")
	b.add("shorter", "write", "Shorter headlines from a model", 580, 20, "model", strconv.FormatInt(conn, 10), "role", "You write for a public garden. Plain words, no exclamation marks.", "text", "Give three headlines of at most four words.\n\n{{brief}}\n{{when}}", "most", "120").in("brief", "brief").in("when", "dates")
	b.add("hint", "note", "For the printer", 1540, 60, "text", "Print the poster, not the square. The square is for the newsletter.")
	b.d.Nodes["head"].Chosen = "c3"
	poster, err := add("editor", "Summer evenings: poster", b, "poster", "web", "square", "read")
	if err != nil {
		return err
	}
	step("editor", poster, set("poster", "text", "{{when}}\nNorthgate Garden", "{{when}}\nNorthgate Garden, east gate"))
	step("manager", poster, set("title", "size", "150", "170"))
	step("editor", poster, sheet.Op{Do: "choose", ID: "scene", To: "c3", Was: ptr("a1")}, set("title", "colour", "#28304f", "#12423f"))
	step("owner", poster, sheet.Op{Do: "choose", ID: "scene", To: "a1", Was: ptr("c3")}, set("title", "colour", "#12423f", "#28304f"))
	step("editor", poster, sheet.Op{Do: "move", ID: "read", X: 900, Y: 870})
	if err = errors.Join(err, s.settled(ws, poster)); err != nil {
		return err
	}
	for _, m := range []struct {
		rev  int
		name string
		who  string
	}{{3, "The green one", "editor"}, {5, "As shown to the printer", "manager"}} {
		if _, err := a.DB.Insert("marks", Row{"sheet_id": poster, "rev": m.rev, "name": m.name, "user_id": who[m.who], "created_at": now - 86400*int64(8-m.rev)}); err != nil {
			return err
		}
	}

	// eight evenings
	b = newBuilder()
	b.add("list", "table", "Evenings", 0, 0, "csv", "date,title,with,mood,number\n2 July,Lantern walk,Ida Brandt,"+night+",3\n9 July,Brass on the lawn,Hollow Lane Band,"+dusk+",7\n16 July,Bats and moths,Night Group,"+night+",11\n23 July,Songs from the islands,Tove & Ansel,"+lake+",5\n30 July,Open rehearsal,Garden Choir,"+meadow+",9\n6 August,Star map,Observatory Club,"+night+",21\n13 August,Slow supper,Kitchen Garden Team,"+dusk+",17\n20 August,Last light,Hollow Lane Band,"+dusk+",30\n")
	b.add("line", "template", "Post", 0, 420, "text", "{{date}}: {{title}} with {{with}}. The gate opens at 7 pm. Bring something to sit on.", "as", "post").each("list")
	b.add("checked", "check", "Short enough, no banned words", 380, 420, "column", "post", "most", "110").in("text", "line")
	b.add("ground", "drawing", "Ground", 380, 0, "motif", "hills", "colours", "{{mood}}", "number", "{{number}}", "width", "800", "height", "1000", "as", "ground").each("list").take("b2", "", "motif", "waves", "colours", "#1f2a4d #f6e27a #3d4f7d #2a3a63 #101833")
	b.add("cards", "letter", "Posters", 840, 0, "text", "{{title}}\n{{date}}, 7 pm", "size", "92", "place", "bottom left", "width", "88", "as", "poster", "cover", "55", "panel", "#101833").each("ground")
	b.add("all", "grid", "All of them", 1220, 0, "cols", "4", "cell", "420", "gap", "24")
	b.in("table", "cards")
	b.add("posts", "write", "Friendlier posts from a model", 840, 520, "model", strconv.FormatInt(conn, 10), "role", "You write short posts for a public garden. Never invent facts.", "text", "Write one post of at most 200 signs.\n{{date}}, {{title}}, with {{with}}, 7 pm, east gate", "most", "120", "as", "post").each("list")
	b.d.Nodes["ground"].Pick = map[string]string{}
	each, err := add("editor", "Eight evenings, eight posters", b, "all", "checked")
	if err != nil {
		return err
	}
	if err := s.settled(ws, each); err != nil {
		return err
	}
	r, err := a.DB.One("SELECT * FROM sheets WHERE id=?", each)
	if err != nil {
		return err
	}
	v, err := s.look(ws, r)
	if err != nil {
		return err
	}
	rows := v.view.Nodes["ground"].Takes[0].Rows
	for _, i := range []int{3, 7} {
		step("manager", each, sheet.Op{Do: "pick", ID: "ground", Key: rows[i].Key, To: "b2", Was: ptr("")})
	}
	if err = errors.Join(err, s.settled(ws, each)); err != nil {
		return err
	}

	// the plant sale
	b = newBuilder()
	b.add("plants", "table", "Plants", 0, 0, "csv", "plant,net,left,light\nWood sage,3.60,24,half shade\nBlue fescue,2.90,40,sun\nLady fern,5.20,0,shade\nPurple coneflower,4.80,18,sun\nCreeping thyme,2.40,65,sun\nTurk's cap lily,7.50,6,half shade\n")
	b.add("here", "filter", "Only what is there", 360, 0, "column", "left", "how", "more than", "value", "0", "sort", "plant").in("table", "plants")
	b.add("price", "calc", "Price with tax", 720, 0, "formula", "round(net * 1.07, 2)", "name", "price").in("table", "here")
	b.add("post", "template", "Post", 1080, 0, "text", "{{plant}} for ${{price}}. Likes {{light}}, {{left}} left. Plant sale on Saturday, 9 am to 1 pm.", "as", "post").each("price")
	b.add("ok", "check", "Copy check", 1460, 0, "column", "post", "most", "100").in("text", "post")
	b.add("paper", "drawing", "Ground for the labels", 360, 420, "motif", "leaves", "colours", "#fdf3dc #3f7d58 #1c4a3a #f2b134", "number", "8", "width", "900", "height", "600")
	b.add("label", "letter", "Labels", 720, 420, "text", "{{plant}}\n${{price}}", "size", "150", "place", "middle", "width", "80", "cover", "92", "panel", "#12423f", "as", "label").each("price").in("picture", "paper")
	b.add("sheet", "grid", "To print", 1080, 420, "cols", "2", "cell", "620", "gap", "30").in("table", "label")
	sale, err := add("manager", "Plant sale: posts and labels", b, "sheet", "ok")
	if err != nil {
		return err
	}
	if err := s.settled(ws, sale); err != nil {
		return err
	}

	// a part, and a sheet for partners with a form
	b = newBuilder()
	b.add("ground", "drawing", "Ground", 0, 0, "motif", "hills", "colours", lake, "number", "4", "width", "1080", "height", "1350")
	b.add("card", "letter", "Card", 360, 0, "text", "Name of the evening", "size", "120", "place", "top left", "width", "86", "colour", "#ffffff", "cover", "90", "panel", "#12423f").in("picture", "ground")
	b.add("signed", "letter", "Signed", 720, 0, "text", "Northgate Garden", "size", "48", "place", "bottom right", "font", "medium", "cover", "90", "panel", "#12423f").in("picture", "card")
	fields := []sheet.Field{{Key: "field1", Label: "Words on the card", Node: "card", Set: "text", Usual: "Name of the evening"}, {Key: "field2", Label: "Motif", Node: "ground", Set: "motif", Usual: "hills"}, {Key: "field3", Label: "Number of the drawing", Node: "ground", Set: "number", Usual: "4", Help: "Another number gives another drawing."}}
	var part int64
	if err := s.change(ws, who["manager"], func(x *act) error {
		part, err = x.addPart("Garden card", "A signed card with any words, for posts and doors", b.d, fields, "signed", 0)
		return err
	}); err != nil {
		return err
	}
	b = newBuilder()
	b.add("words", "text", "What", 0, 0, "text", "Reading under the lime trees")
	b.add("when", "text", "When", 0, 190, "text", "Sunday, 3 pm")
	b.add("card", "part", "Card", 360, 0, "part", strconv.FormatInt(part, 10), "v", "1", "f_field1", "{{what}}\n{{when}}", "f_field2", "leaves", "f_field3", "6").in("what", "words").in("when", "when")
	b.add("story", "resize", "For the phone", 720, 0, "width", "1080", "height", "1920", "how", "pad", "edge", "#12423f").in("picture", "card")
	b.add("text", "template", "Short text", 360, 480, "text", "{{what}}. {{when}} at Northgate Garden. Free entry.").in("what", "words").in("when", "when")
	partner, err := add("manager", "Cards for partner groups", b, "card", "story", "text")
	if err != nil {
		return err
	}
	if err := s.settled(ws, partner); err != nil {
		return err
	}
	b = newBuilder()
	b.add("fern", "drawing", "Pattern", 0, 0, "motif", "tiles", "colours", meadow, "number", "14", "width", "1000", "height", "1000").take("b2", "", "motif", "rays").take("c3", "", "motif", "leaves")
	b.add("motif", "paint", "Botanical plate from a model", 560, 0, "model", strconv.FormatInt(paint, 10), "text", "An old botanical plate of a wood sage on cream paper, without letters", "size", "1024x1536")
	b.add("bag", "letter", "Seed bag", 560, 260, "text", "Wood sage\nsow in April", "size", "110", "place", "middle", "cover", "90", "panel", "#1c4a3a").in("picture", "fern")
	bags, err := add("editor", "Seed bags, first ideas", b, "bag")
	if err != nil {
		return err
	}
	if err := s.settled(ws, bags); err != nil {
		return err
	}

	if err := seedOutside(s, ws, who, poster, partner); err != nil {
		return err
	}
	for _, m := range []struct {
		sheet            int64
		node, title, who string
		body, status     string
		ago              int64
	}{
		{poster, "scene", "Scene", "viewer", "The hills say evening at once. With the flowers I think of a morning.", "open", 26},
		{poster, "scene", "Scene", "editor", "Agreed, I keep the flowers on the sheet for the spring programme.", "open", 25},
		{poster, "head", "Headline", "owner", "Two words are enough from a bicycle.", "done", 50},
		{each, "ground", "Ground", "manager", "I took the water for the island songs and for the last evening.", "open", 7},
		{sale, "label", "Labels", "viewer", "Can the price be a little larger next year?", "open", 3},
	} {
		if _, err := a.DB.Insert("comments", Row{"workspace_id": ws, "sheet_id": m.sheet, "node": m.node, "title": m.title, "user_id": who[m.who], "body": m.body, "status": m.status, "created_at": now - m.ago*3600}); err != nil {
			return err
		}
	}
	// the work was spread over some days
	for i, id := range []int64{bags, partner, sale, each, poster} {
		start := now - int64(9-i)*86400
		for _, q := range []string{"UPDATE sheets SET created_at=?1,updated_at=?1+rev*9000 WHERE id=?2", "UPDATE edits SET created_at=?1+rev*9000 WHERE sheet_id=?2", "UPDATE results SET created_at=?1+min(id*7,3000) WHERE sheet_id=?2"} {
			if _, err := a.DB.Run(q, start, id); err != nil {
				return err
			}
		}
	}
	return nil
}

// seedOutside makes a form with one answer and a shared presentation.
func seedOutside(s *service, ws int64, who map[string]int64, poster, partner int64) error {
	r, err := s.a.DB.One("SELECT * FROM sheets WHERE id=?", partner)
	if err != nil {
		return err
	}
	d, err := sheet.Parse(r.S("doc"))
	if err != nil {
		return err
	}
	fields := []sheet.Field{{Key: "field1", Label: "What is happening?", Node: "words", Set: "text", Usual: "Reading under the lime trees"}, {Key: "field2", Label: "When?", Node: "when", Set: "text", Usual: "Sunday, 3 pm"}, {Key: "field3", Label: "Colour of the edge on the phone picture", Node: "story", Set: "edge", Usual: "#12423f", Help: "Written like #12423f"}}
	outs := []outOf{{"card", "Your card"}, {"story", "For the phone"}, {"text", "A short text to go with it"}}
	now := platform.Now()
	var form, fill, making int64
	filled := d.Clone()
	vals := []Row{}
	for i, v := range []string{"Chess in the orangery", "Every Friday, 5 pm"} {
		if err := filled.FillIn(fields[i], v); err != nil {
			return err
		}
		vals = append(vals, Row{"label": fields[i].Label, "value": v})
	}
	if err := s.change(ws, who["manager"], func(x *act) error {
		if form, err = x.Insert("forms", Row{"workspace_id": ws, "sheet_id": partner, "name": "Make a card for your event", "intro": "For groups that use the garden. Write what happens and when, and take the card along.", "token": platform.Token(16), "rev": r.I("rev"), "doc": d.JSON(), "fields": asJSON(fields), "outs": asJSON(outs), "day_most": 60, "keep_days": 30, "user_id": x.uid, "created_at": now - 5*86400, "updated_at": now - 5*86400}); err != nil {
			return err
		}
		if err := x.useDoc(d, "form", form); err != nil {
			return err
		}
		if fill, err = x.Insert("fills", Row{"workspace_id": ws, "form_id": form, "token": platform.Token(20), "vals": asJSON(vals), "status": "running", "created_at": now - 7000}); err != nil {
			return err
		}
		making, err = x.Insert("makings", Row{"workspace_id": ws, "sheet_id": partner, "fill_id": fill, "scope": fillScope(fill), "rev": r.I("rev"), "doc": filled.JSON(), "targets": asJSON([]string{"card", "story", "text"}), "ceiling": 0, "status": "running", "created_at": now - 7000})
		return err
	}); err != nil {
		return err
	}
	s.drive(making)
	if s.a.DB.Int("SELECT COUNT(*) FROM fills WHERE id=? AND status='done'", fill) != 1 {
		return fmt.Errorf("the sample answer %d was not made", fill)
	}
	if r, err = s.a.DB.One("SELECT * FROM sheets WHERE id=?", poster); err != nil {
		return err
	}
	ps, open, err := s.pages(ws, r)
	if err != nil || len(open) > 0 {
		return errors.Join(err, fmt.Errorf("not ready: %v", open))
	}
	return s.change(ws, who["editor"], func(x *act) error {
		id, err := x.Insert("shares", Row{"workspace_id": ws, "sheet_id": poster, "name": r.S("name"), "token": platform.Token(16), "rev": r.I("rev"), "pages": asJSON(ps), "user_id": x.uid, "created_at": now - 86400})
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
}
