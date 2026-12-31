package app

import (
	"context"
	"regexp"
	"strings"
	"time"

	"github.com/imranbru99/ai-flow-alternative-source-code/internal/pic"
	"github.com/imranbru99/ai-flow-alternative-source-code/internal/platform"
	"github.com/imranbru99/ai-flow-alternative-source-code/internal/sheet"
)

var services = map[*platform.App]*service{} // for the sample data

// Setup adds the product to the platform.
func Setup(bg context.Context, a *platform.App) error {
	s, err := setup(bg, a)
	if err != nil {
		return err
	}
	if err := s.resume(); err != nil {
		return err
	}
	a.Every(bg, time.Hour, func(context.Context) { s.tidy() })
	return nil
}

func setup(bg context.Context, a *platform.App) (*service, error) {
	s := newService(bg, a)
	services[a] = s
	for _, r := range modules() {
		if err := a.AddResource(r); err != nil {
			return nil, err
		}
	}
	if _, err := a.DB.Exec(schema); err != nil {
		return nil, err
	}
	s.routes()
	a.Dashboard = s.dashboard
	a.Starter = func(ws, owner int64) error {
		d, err := starter("poster")
		if err != nil {
			return err
		}
		return s.change(ws, owner, func(x *act) error {
			id, err := x.addSheet("My first sheet", d)
			x.later(func() { s.settle(ws, id) })
			return err
		})
	}
	return s, nil
}

var priceForm = regexp.MustCompile(`^\d{1,5}(\.\d{1,6})?$`)

func modules() []*platform.Resource {
	return []*platform.Resource{
		{Key: "colours", Title: "House colours", Singular: "colour", Icon: "layers", Desc: "Colours of your house. They are offered wherever a node asks for a colour.", Order: "name", Fields: []platform.Field{
			{Name: "name", Label: "Name", Type: "text", Required: true, List: true},
			{Name: "hex", Label: "Colour", Type: "text", Required: true, List: true, Help: "Written like #1b6ea8."},
			{Name: "used_for", Label: "Used for", Type: "text", List: true}},
			Check: func(c *ctx, r Row) error {
				if _, err := pic.Hex(r.S("hex")); err != nil {
					return told(err)
				}
				r["hex"] = "#" + strings.ToLower(strings.TrimPrefix(r.S("hex"), "#"))
				return nil
			}},
		{Key: "words", Title: "Words to avoid", Singular: "word", Icon: "book", Desc: "Words that your house does not use. The node “Check copy” finds them on every sheet.", Order: "word", Fields: []platform.Field{
			{Name: "word", Label: "Word or phrase", Type: "text", Required: true, List: true},
			{Name: "instead", Label: "Better", Type: "text", List: true}}},
		{Key: "connections", Title: "Model connections", Singular: "connection", Icon: "brain", Write: "manager", Desc: "Services that speak the OpenAI protocol. Prices are needed to tell the cost before anything is asked.", Fields: []platform.Field{
			{Name: "name", Label: "Name", Type: "text", Required: true, List: true},
			{Name: "kind", Label: "Gives", Type: "select", Options: []string{"text", "picture"}, Default: "text", Required: true, List: true},
			{Name: "address", Label: "Address", Type: "url", Required: true, Help: "Up to and including /v1, for example https://api.openai.com/v1."},
			{Name: "model", Label: "Model", Type: "text", Required: true, List: true},
			{Name: "secret", Label: "Key", Type: "secret"},
			{Name: "price_in", Label: "Dollars for a million tokens sent", Type: "text", Default: "0", Help: "For text models. Look it up in the price list of the service."},
			{Name: "price_out", Label: "Dollars for a million tokens received", Type: "text", Default: "0"},
			{Name: "price_picture", Label: "Dollars for one picture", Type: "text", Default: "0", Help: "For picture models. Take the price of the largest size you use."},
			{Name: "most_in", Label: "Longest task in tokens", Type: "number", Default: "8000"},
			{Name: "parallel", Label: "Requests at the same time", Type: "number", Default: "3"},
			{Name: "status", Label: "State", Type: "select", Options: []string{"on", "off"}, Default: "on", List: true}},
			Check: func(c *ctx, r Row) error {
				for _, k := range []string{"price_in", "price_out", "price_picture"} {
					if v := r.S(k); v != "" && !priceForm.MatchString(v) {
						return userErr("Write prices like 0.15.")
					}
				}
				if n := r.I("most_in"); n < 100 || n > 1_000_000 {
					return userErr("The longest task must lie between 100 and 1,000,000 tokens.")
				}
				if n := r.I("parallel"); n < 1 || n > 10 {
					return userErr("One to ten requests can be out at the same time.")
				}
				r["address"] = strings.TrimRight(r.S("address"), "/")
				return nil
			}},
	}
}

func (s *service) dashboard(c *ctx) (string, Row, error) {
	db, ws := s.a.DB, c.WSID()
	rs, err := db.All("SELECT id,name,rev,cover,updated_at FROM sheets WHERE workspace_id=? AND status='open' ORDER BY updated_at DESC,id DESC LIMIT 4", ws)
	if err != nil {
		return "", nil, err
	}
	for _, r := range rs {
		r["Covers"] = from[[]string](r.S("cover"))
	}
	cs, err := db.All("SELECT m.*,u.name AS who,h.name AS sheet FROM comments m JOIN users u ON u.id=m.user_id JOIN sheets h ON h.id=m.sheet_id WHERE m.workspace_id=? AND m.status='open' ORDER BY m.id DESC LIMIT 5", ws)
	if err != nil {
		return "", nil, err
	}
	es, err := db.All("SELECT e.say,e.rev,e.created_at,e.sheet_id,h.name AS sheet,u.name AS who FROM edits e JOIN sheets h ON h.id=e.sheet_id JOIN users u ON u.id=e.user_id WHERE h.workspace_id=? ORDER BY e.id DESC LIMIT 8", ws)
	if err != nil {
		return "", nil, err
	}
	desk := db.Int("SELECT COALESCE((SELECT ceiling FROM desks WHERE workspace_id=?),?)", ws, usualCeiling)
	lim := c.App.PlanOf(c.WS).Limits["storage"]
	return "dashboard", Row{"Title": "Overview", "Rows": rs, "Comments": cs, "Edits": es,
		"Doubts": db.Int("SELECT COUNT(*) FROM jobs WHERE workspace_id=? AND status='doubt'", ws), "Running": db.Int("SELECT COUNT(*) FROM makings WHERE workspace_id=? AND status IN ('running','stopping') AND fill_id=0", ws),
		"Used": dollars(db.Int(spentSum+"workspace_id=? AND month=?", ws, monthNow())), "Ceiling": dollars(desk), "Answers": db.Int("SELECT COUNT(*) FROM fills WHERE workspace_id=? AND created_at>?", ws, platform.Now()-7*86400),
		"Storage": db.Int("SELECT SUM(bytes) FROM assets WHERE workspace_id=?", ws) >> 20, "StorageOf": lim}, nil
}

type startWith struct{ Key, Name, Does string }

var starters = []startWith{{"", "Empty sheet", "Begin with nothing"}, {"poster", "Poster", "A text, a drawing and lettering on it"}, {"posts", "Posts from a list", "One text and one picture for every row"}, {"prices", "Price labels", "Exact prices from a table"}}

// starter makes one of the small sheets to begin with.
func starter(key string) (*sheet.Doc, error) {
	b := newBuilder()
	switch key {
	case "":
	case "poster":
		b.add("line", "text", "Headline", 0, 0, "text", "Open studio\nthis Saturday")
		b.add("ground", "drawing", "Ground", 0, 260, "motif", "leaves", "number", "4", "colours", "#fbf7ec #1f5f8b #d7263d #f2b134")
		b.add("poster", "letter", "Poster", 360, 120, "text", "{{headline}}", "place", "top left", "size", "105", "colour", "#ffffff", "cover", "92", "panel", "#1f5f8b").in("picture", "ground").in("headline", "line")
		b.add("wide", "crop", "For the website", 720, 0, "ratio", "16:9", "place", "top").in("picture", "poster")
		b.add("read", "contrast", "Can everybody read it?", 720, 330, "front", "#ffffff", "back", "#1f5f8b")
	case "posts":
		b.add("list", "table", "Dates", 0, 0, "csv", "day,what,where\nFriday 7 pm,Concert in the yard,Yard\nSaturday 3 pm,Tour behind the scenes,Main door\nSunday 11 am,Drawing for children,Studio 2\n")
		b.add("post", "template", "Post", 360, 0, "text", "{{what}}\n{{day}}, {{where}}. Come as you are.", "as", "post").each("list")
		b.add("ground", "drawing", "Ground", 360, 300, "motif", "tiles", "colours", "#fbf7ec #1f5f8b #d7263d #f2b134", "number", "3")
		b.add("card", "letter", "Card", 720, 120, "text", "{{what}}\n{{day}}", "size", "80", "place", "middle", "cover", "94", "panel", "#1f5f8b", "as", "card").each("post").in("picture", "ground")
		b.add("check", "check", "Not too long?", 1080, 0, "column", "post", "most", "120").in("text", "post")
	case "prices":
		b.add("goods", "table", "Goods", 0, 0, "csv", "name,net\nNotebook,4.20\nPencil,1.05\nBrush,7.90\n")
		b.add("price", "calc", "With tax", 360, 0, "formula", "net * 1.19", "name", "price").in("table", "goods")
		b.add("ground", "drawing", "Ground", 360, 300, "motif", "waves", "colours", "#fbf7ec #1f5f8b #f2b134", "width", "900", "height", "600")
		b.add("label", "letter", "Label", 720, 0, "text", "{{name}}\n$ {{price}}", "size", "150", "place", "middle", "cover", "96", "panel", "#1f5f8b", "as", "label").each("price").in("picture", "ground")
		b.add("print", "grid", "To print", 1080, 0, "cols", "2", "cell", "600").in("table", "label")
	default:
		return nil, userErr("Choose how the sheet begins.")
	}
	return b.d, nil
}

// builder writes sheets in code.
type builder struct {
	d  *sheet.Doc
	at *sheet.Node
}

func newBuilder() *builder { return &builder{d: sheet.New()} }

func (b *builder) add(id, kind, title string, x, y int, set ...string) *builder {
	b.at = &sheet.Node{ID: id, Kind: kind, Title: title, X: x, Y: y, Set: map[string]string{}, In: map[string]string{}, Takes: []sheet.Take{{ID: "a1"}}, Chosen: "a1"}
	for i := 0; i+1 < len(set); i += 2 {
		b.at.Set[set[i]] = set[i+1]
	}
	b.d.Nodes[id] = b.at
	return b
}

func (b *builder) in(key, from string) *builder { b.at.In[key] = from; return b }
func (b *builder) each(from string) *builder    { b.at.Each = from; return b }

func (b *builder) take(id, name string, set ...string) *builder {
	t := sheet.Take{ID: id, Name: name, Set: map[string]string{}, Round: len(b.at.Takes)}
	for i := 0; i+1 < len(set); i += 2 {
		t.Set[set[i]] = set[i+1]
	}
	b.at.Takes = append(b.at.Takes, t)
	return b
}
