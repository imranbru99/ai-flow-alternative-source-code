package sheet

import (
	"slices"

	"github.com/imranbru99/ai-flow-alternative-source-code/internal/pic"
)

// Setting is one thing that a person decides on a node.
type Setting struct {
	Key, Label, Type, Default, Help string // Type: line, long, number, choice, colour, table, picture, model, column, hidden
	Options                         []string
	Fill                            bool // may contain {{names}}
	Max                             int  // longest text, 0 means 2,000
}

// Port is a fixed input of a node.
type Port struct{ Key, Label, Takes, Help string }

// Kind describes what a node can do.
type Kind struct {
	Key, Label, Group, Does, Gives string
	Ports                          []Port
	Free                           bool   // takes any number of named inputs for {{names}}
	Rows                           bool   // can work once for every row of a table
	Model                          string // "text" or "picture" if it asks a model
	Heavy                          bool   // is made in the background and stored
	Ver                            int    // goes up when the same settings would give another result
	Settings                       []Setting
}

var (
	picPort = Port{"picture", "Picture", "picture", "The picture to change"}
	picCol  = Setting{Key: "pic_col", Label: "Column with the picture", Type: "column", Help: "Only when the node works on every row. Empty means the last column with pictures."}
	fillTip = "Write {{name}} to put in an input, or a column when the node works on every row."
)

// Kinds lists all nodes in the order in which people see them.
var Kinds = []*Kind{
	{Key: "text", Label: "Text", Group: "Inputs", Does: "A text you write or upload", Gives: "text", Settings: []Setting{{Key: "text", Label: "Text", Type: "long", Max: 100000}}},
	{Key: "table", Label: "Table", Group: "Inputs", Does: "Rows from a list or a CSV file", Gives: "table", Settings: []Setting{{Key: "csv", Label: "Table", Type: "table", Max: 2000000, Help: "The first line holds the names of the columns. Commas, semicolons and tabs work."}}},
	{Key: "picture", Label: "Picture", Group: "Inputs", Does: "A PNG, JPEG, GIF or WebP file", Gives: "picture", Settings: []Setting{{Key: "file", Label: "Picture", Type: "picture"}}},
	{Key: "page", Label: "Web page", Group: "Inputs", Does: "The text of a public page, read when you say so", Gives: "text", Settings: []Setting{{Key: "address", Label: "Address", Type: "line", Help: "The page is read once when you press Read. It does not change by itself afterwards."}, {Key: "text", Label: "What was read", Type: "hidden", Max: 100000}, {Key: "read_at", Label: "Read at", Type: "hidden"}}},
	{Key: "drawing", Label: "Drawing", Group: "Inputs", Does: "A motif drawn by the program from colours and a number", Gives: "picture", Free: true, Rows: true, Heavy: true, Ver: 1, Settings: []Setting{
		{Key: "motif", Label: "Motif", Type: "choice", Default: "hills", Options: pic.Motifs},
		{Key: "colours", Label: "Colours", Type: "line", Default: "#f6e7c8 #f2a65a #7fb7a3 #2f7f79 #12423f", Fill: true, Help: "Two to eight. For hills: sky, sun, then the land from far to near."},
		{Key: "number", Label: "Number", Type: "line", Default: "1", Fill: true, Help: "Another number gives another drawing, the same number the same one."},
		{Key: "width", Label: "Width", Type: "number", Default: "1000"}, {Key: "height", Label: "Height", Type: "number", Default: "1250"}}},

	{Key: "write", Label: "Write with a model", Group: "Models", Does: "Asks a language model", Gives: "text", Free: true, Rows: true, Model: "text", Ver: 1, Ports: []Port{{"picture", "Picture to look at", "picture", "Optional, for models that can see"}}, Settings: []Setting{
		{Key: "model", Label: "Model connection", Type: "model"},
		{Key: "role", Label: "How it should write", Type: "long", Max: 8000, Help: "Tone, language, rules. Inputs do not go here."},
		{Key: "text", Label: "Task", Type: "long", Fill: true, Max: 60000, Help: fillTip},
		{Key: "most", Label: "Longest answer, in tokens", Type: "number", Default: "600"}}},
	{Key: "paint", Label: "Paint with a model", Group: "Models", Does: "Asks a picture model", Gives: "picture", Free: true, Rows: true, Model: "picture", Ver: 1, Settings: []Setting{
		{Key: "model", Label: "Model connection", Type: "model"},
		{Key: "text", Label: "What to paint", Type: "long", Fill: true, Max: 8000, Help: fillTip},
		{Key: "size", Label: "Size", Type: "choice", Default: "1024x1024", Options: []string{"1024x1024", "1024x1536", "1536x1024", "512x512"}}}},

	{Key: "template", Label: "Template", Group: "Text", Does: "Puts inputs into a text", Gives: "text", Free: true, Rows: true, Settings: []Setting{{Key: "text", Label: "Text", Type: "long", Fill: true, Max: 100000, Help: fillTip}}},
	{Key: "split", Label: "Split", Group: "Text", Does: "Makes rows out of one text", Gives: "table", Ports: []Port{{"text", "Text", "text", "The text to split"}}, Settings: []Setting{
		{Key: "how", Label: "At every", Type: "choice", Default: "line", Options: []string{"line", "paragraph", "sentence", "mark"}},
		{Key: "mark", Label: "Mark", Type: "line", Default: ";", Help: "Only for “mark”."}, {Key: "name", Label: "Name of the column", Type: "line", Default: "text"}}},
	{Key: "join", Label: "Join", Group: "Text", Does: "Makes one text out of rows", Gives: "text", Ports: []Port{{"table", "Table", "table", "The rows to join"}}, Settings: []Setting{
		{Key: "text", Label: "Each row as", Type: "long", Fill: true, Help: "For example {{name}}: {{price}}. Empty joins the first column."},
		{Key: "mark", Label: "Between the rows", Type: "choice", Default: "new line", Options: []string{"new line", "empty line", "comma", "space", "nothing"}}}},
	{Key: "check", Label: "Check copy", Group: "Text", Does: "Counts signs and finds words you avoid", Gives: "table", Ports: []Port{{"text", "Text or table", "text or table", "What to check"}}, Settings: []Setting{
		{Key: "column", Label: "Column", Type: "column", Help: "For tables. Empty means the last text column."},
		{Key: "most", Label: "At most this many signs", Type: "number", Default: "280"}, {Key: "least", Label: "At least", Type: "number", Default: "1"},
		{Key: "avoid", Label: "Words to avoid", Type: "line", Help: "With commas. The house list is always included."}}},

	{Key: "calc", Label: "Calculate", Group: "Tables", Does: "Adds a column with exact numbers", Gives: "table", Ports: []Port{{"table", "Table", "table", "The rows to calculate"}}, Settings: []Setting{
		{Key: "formula", Label: "Formula", Type: "line", Default: "", Help: "For example price * 1.19 or round([net price] / 3, 2). Names with spaces stand in [ ]."},
		{Key: "name", Label: "Name of the new column", Type: "line", Default: "result"},
		{Key: "places", Label: "Decimal places", Type: "number", Default: "2"}}},
	{Key: "filter", Label: "Filter and sort", Group: "Tables", Does: "Keeps the rows you need", Gives: "table", Ports: []Port{{"table", "Table", "table", "The rows to look through"}}, Settings: []Setting{
		{Key: "column", Label: "Keep rows where", Type: "column"},
		{Key: "how", Label: "is", Type: "choice", Default: "anything", Options: []string{"anything", "equal to", "not equal to", "containing", "not containing", "more than", "less than", "filled in", "empty"}},
		{Key: "value", Label: "this", Type: "line"}, {Key: "sort", Label: "Sort by", Type: "column"},
		{Key: "down", Label: "Order", Type: "choice", Default: "up", Options: []string{"up", "down"}}, {Key: "first", Label: "Only the first", Type: "number", Default: "0", Help: "0 keeps all."}}},

	{Key: "crop", Label: "Crop", Group: "Pictures", Does: "Cuts a picture to a proportion", Gives: "picture", Rows: true, Heavy: true, Ver: 1, Ports: []Port{picPort}, Settings: []Setting{
		{Key: "ratio", Label: "Proportion", Type: "line", Default: "4:5", Help: "Width to height, for example 1:1, 4:5 or 16:9."}, {Key: "place", Label: "Keep the", Type: "choice", Default: "middle", Options: pic.Places}, picCol}},
	{Key: "resize", Label: "Resize", Group: "Pictures", Does: "Gives a picture an exact size", Gives: "picture", Rows: true, Heavy: true, Ver: 1, Ports: []Port{picPort}, Settings: []Setting{
		{Key: "width", Label: "Width", Type: "number", Default: "1080"}, {Key: "height", Label: "Height", Type: "number", Default: "0", Help: "0 follows from the other side."},
		{Key: "how", Label: "How", Type: "choice", Default: "fit", Options: []string{"fit", "fill", "pad"}, Help: "Fit keeps everything, fill cuts, pad adds an edge."}, {Key: "edge", Label: "Colour of the edge", Type: "colour", Default: "#ffffff"}, picCol}},
	{Key: "letter", Label: "Lettering", Group: "Pictures", Does: "Writes text on a picture", Gives: "picture", Free: true, Rows: true, Heavy: true, Ver: 1, Ports: []Port{picPort}, Settings: []Setting{
		{Key: "text", Label: "Text", Type: "long", Fill: true, Help: fillTip},
		{Key: "place", Label: "Place", Type: "choice", Default: "bottom left", Options: pic.Places}, {Key: "font", Label: "Letters", Type: "choice", Default: "bold", Options: pic.Fonts},
		{Key: "size", Label: "Size", Type: "number", Default: "90", Help: "In thousandths of the shorter side. Smaller letters are used if the text does not fit."},
		{Key: "colour", Label: "Colour", Type: "colour", Default: "#ffffff", Fill: true}, {Key: "width", Label: "Widest line in percent", Type: "number", Default: "80"},
		{Key: "cover", Label: "Panel behind the text, in percent", Type: "number", Default: "0"}, {Key: "panel", Label: "Colour of the panel", Type: "colour", Default: "#000000", Fill: true}, picCol}},
	{Key: "palette", Label: "Main colours", Group: "Pictures", Does: "Finds the main colours of a picture", Gives: "table", Heavy: true, Ver: 1, Ports: []Port{picPort}, Settings: []Setting{{Key: "count", Label: "How many", Type: "number", Default: "5"}}},
	{Key: "contrast", Label: "Contrast", Group: "Pictures", Does: "Can people read this colour on that one?", Gives: "text", Free: true, Rows: true, Settings: []Setting{
		{Key: "front", Label: "Colour of the letters", Type: "colour", Default: "#ffffff", Fill: true}, {Key: "back", Label: "Colour behind them", Type: "colour", Default: "#12423f", Fill: true}}},
	{Key: "grid", Label: "Contact sheet", Group: "Pictures", Does: "Lays the pictures of a table on one sheet", Gives: "picture", Heavy: true, Ver: 1, Ports: []Port{{"table", "Table with pictures", "table", "Every picture gets a place"}}, Settings: []Setting{
		{Key: "column", Label: "Column", Type: "column", Help: "Empty means the last column with pictures."}, {Key: "cols", Label: "Pictures side by side", Type: "number", Default: "4"}, {Key: "cell", Label: "Width of each", Type: "number", Default: "360"}, {Key: "gap", Label: "Gap", Type: "number", Default: "16"}, {Key: "edge", Label: "Ground", Type: "colour", Default: "#ffffff"}}},

	{Key: "choose", Label: "Choose one", Group: "Decide", Does: "Lays several inputs side by side, you take one", Gives: "any", Free: true, Settings: []Setting{{Key: "pick", Label: "Taken", Type: "input"}}},
	{Key: "part", Label: "Part", Group: "Decide", Does: "A group of nodes that you made reusable", Gives: "any", Free: true, Rows: true, Settings: []Setting{{Key: "part", Label: "Part", Type: "hidden"}, {Key: "v", Label: "Version", Type: "hidden"}}},
	{Key: "note", Label: "Note", Group: "Decide", Does: "Words for the others, without a result", Gives: "nothing", Settings: []Setting{{Key: "text", Label: "Note", Type: "long", Max: 5000}}},
}

// KindOf finds a kind by its key.
func KindOf(key string) *Kind {
	if i := slices.IndexFunc(Kinds, func(k *Kind) bool { return k.Key == key }); i >= 0 {
		return Kinds[i]
	}
	return nil
}

// Setting finds a setting by its key.
func (k *Kind) Setting(key string) *Setting {
	if i := slices.IndexFunc(k.Settings, func(s Setting) bool { return s.Key == key }); i >= 0 {
		return &k.Settings[i]
	}
	return nil
}

// Port finds a fixed input by its key.
func (k *Kind) Port(key string) *Port {
	if i := slices.IndexFunc(k.Ports, func(p Port) bool { return p.Key == key }); i >= 0 {
		return &k.Ports[i]
	}
	return nil
}
