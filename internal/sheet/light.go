package sheet

import (
	"cmp"
	"errors"
	"fmt"
	"math/big"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"

	"github.com/imranbru99/ai-flow-alternative-source-code/internal/pic"
)

var sentenceEnd = regexp.MustCompile(`([.!?…]["”»’)]*)\s+`)

// light does the work that needs no background: texts, tables and numbers.
func light(k *Kind, set map[string]string, in map[string]*Value, env *Env) (*Value, error) {
	table := func() (*Value, error) {
		v := in["table"]
		if v == nil {
			return nil, unset("Link a table.")
		}
		if v.Kind != "table" {
			return nil, unset("The input is not a table.")
		}
		return v, nil
	}
	column := func(v *Value, name string) (int, error) {
		i := v.Col(name)
		if i < 0 {
			return 0, unset("The table has no column “%s”.", clip(name, 40))
		}
		return i, nil
	}
	switch k.Key {
	case "text":
		if strings.TrimSpace(set["text"]) == "" {
			return nil, unset("Write something.")
		}
		return Text(strings.ReplaceAll(set["text"], "\r\n", "\n")), nil
	case "template":
		if strings.TrimSpace(set["text"]) == "" {
			return nil, unset("Write the text with its {{names}}.")
		}
		return Text(strings.ReplaceAll(set["text"], "\r\n", "\n")), nil
	case "page":
		if set["text"] == "" {
			return nil, unset("Write the address and press Read.")
		}
		return Text(set["text"]), nil
	case "table":
		if strings.TrimSpace(set["csv"]) == "" {
			return nil, unset("Write or upload a table.")
		}
		return ReadTable(set["csv"])
	case "picture":
		if set["file"] == "" {
			return nil, unset("Upload a picture.")
		}
		if !env.Has(set["file"]) {
			return nil, unset("This picture is not here any more. Upload it again.")
		}
		return Picture(set["file"]), nil

	case "split":
		v := in["text"]
		if v == nil {
			return nil, unset("Link a text.")
		}
		if v.Kind != "text" {
			return nil, unset("The input is not a text.")
		}
		s := strings.ReplaceAll(v.Text, "\r\n", "\n")
		var parts []string
		switch set["how"] {
		case "line":
			parts = strings.Split(s, "\n")
		case "paragraph":
			parts = regexp.MustCompile(`\n[ \t]*\n+`).Split(s, -1)
		case "sentence":
			parts = strings.Split(sentenceEnd.ReplaceAllString(s, "$1\x00"), "\x00")
		default:
			if set["mark"] == "" {
				return nil, unset("Write the mark at which the text is split.")
			}
			parts = strings.Split(s, set["mark"])
		}
		name := strings.TrimSpace(set["name"])
		if name == "" {
			name = "text"
		}
		o := &Value{Kind: "table", Cols: []string{clip(name, 60)}}
		for _, p := range parts {
			if p = strings.TrimSpace(p); p != "" {
				o.Rows = append(o.Rows, []Cell{{T: p}})
			}
		}
		return o, nil

	case "join":
		v, err := table()
		if err != nil {
			return nil, err
		}
		if len(v.Cols) == 0 {
			return nil, unset("The table has no columns.")
		}
		mark := map[string]string{"new line": "\n", "empty line": "\n\n", "comma": ", ", "space": " ", "nothing": ""}[set["mark"]]
		var b strings.Builder
		for i, r := range v.Rows {
			if i > 0 {
				b.WriteString(mark)
			}
			if set["text"] == "" {
				b.WriteString(r[0].T)
			} else {
				s, err := fill(set["text"], nil, v, r)
				if err != nil {
					return nil, err
				}
				b.WriteString(s)
			}
			if b.Len() > MaxText {
				return nil, errors.New("the text would become longer than 400,000 signs")
			}
		}
		return Text(b.String()), nil

	case "calc":
		v, err := table()
		if err != nil {
			return nil, err
		}
		if strings.TrimSpace(set["formula"]) == "" {
			return nil, unset("Write a formula.")
		}
		places, err := strconv.Atoi(set["places"])
		if err != nil || places < 0 || places > 12 {
			return nil, unset("The decimal places must lie between 0 and 12.")
		}
		f, err := parseFormula(set["formula"])
		if err != nil {
			return nil, wrong("%s.", upper(err.Error()))
		}
		name := strings.TrimSpace(set["name"])
		if name == "" {
			name = "result"
		}
		o := &Value{Kind: "table", Cols: append(slices.Clone(v.Cols), fresh(v.Cols, clip(name, 60)))}
		for i, r := range v.Rows {
			x, err := f.value(func(col string) (*big.Rat, error) {
				c := v.Col(col)
				if c < 0 {
					return nil, fmt.Errorf("the table has no column “%s”", clip(col, 40))
				}
				return number(r[c].T)
			}, 0)
			if err != nil {
				return nil, wrong("Row %d: %s.", i+1, err)
			}
			if x.Num().BitLen() > 4000 || x.Denom().BitLen() > 40000 {
				return nil, wrong("Row %d: the number is too large.", i+1)
			}
			o.Rows = append(o.Rows, append(slices.Clone(r), Cell{T: decimal(x, places)}))
		}
		return o, nil

	case "filter":
		v, err := table()
		if err != nil {
			return nil, err
		}
		o := &Value{Kind: "table", Cols: v.Cols}
		at := 0
		if set["how"] != "anything" {
			if set["column"] == "" {
				return nil, unset("Choose the column to look at.")
			}
			if at, err = column(v, set["column"]); err != nil {
				return nil, err
			}
		}
		for _, r := range v.Rows {
			if set["how"] == "anything" || keep(r[at], set["how"], set["value"]) {
				o.Rows = append(o.Rows, r)
			}
		}
		if set["sort"] != "" {
			i, err := column(v, set["sort"])
			if err != nil {
				return nil, err
			}
			slices.SortStableFunc(o.Rows, func(a, b []Cell) int {
				c := compare(a[i].T, b[i].T)
				if set["down"] == "down" {
					return -c
				}
				return c
			})
		}
		if n := int(num(set["first"])); n > 0 && n < len(o.Rows) {
			o.Rows = o.Rows[:n]
		}
		return o, nil

	case "check":
		v := in["text"]
		if v == nil {
			return nil, unset("Link a text or a table.")
		}
		most, least := int(num(set["most"])), int(num(set["least"]))
		words := slices.Clone(env.Avoid)
		for _, w := range strings.Split(set["avoid"], ",") {
			if w = strings.TrimSpace(w); w != "" {
				words = append(words, w)
			}
		}
		judge := func(s string) (int, string) {
			n := len([]rune(s))
			var say []string
			if most > 0 && n > most {
				say = append(say, fmt.Sprintf("%d signs too long", n-most))
			}
			if n < least {
				say = append(say, fmt.Sprintf("%d signs too short", least-n))
			}
			for _, w := range words {
				if hasWord(s, w) {
					say = append(say, "contains “"+w+"”")
				}
			}
			if say == nil {
				return n, "good"
			}
			return n, strings.Join(say, "; ")
		}
		switch v.Kind {
		case "text":
			n, say := judge(v.Text)
			return &Value{Kind: "table", Cols: []string{"signs", "words", "check"}, Rows: [][]Cell{{{T: strconv.Itoa(n)}, {T: strconv.Itoa(len(strings.Fields(v.Text)))}, {T: say}}}}, nil
		case "table":
			i := -1
			if set["column"] != "" {
				if i, err := column(v, set["column"]); err != nil {
					return nil, err
				} else {
					set["column"] = v.Cols[i]
				}
				i = v.Col(set["column"])
			} else {
				for c := range v.Cols {
					if slices.ContainsFunc(v.Rows, func(r []Cell) bool { return r[c].T != "" }) {
						i = c
					}
				}
			}
			if i < 0 {
				return nil, unset("The table has no texts.")
			}
			cols := append(slices.Clone(v.Cols), fresh(v.Cols, "signs"))
			o := &Value{Kind: "table", Cols: append(cols, fresh(cols, "check"))}
			for _, r := range v.Rows {
				n, say := judge(r[i].T)
				o.Rows = append(o.Rows, append(slices.Clone(r), Cell{T: strconv.Itoa(n)}, Cell{T: say}))
			}
			return o, nil
		}
		return nil, unset("The input is a picture.")

	case "contrast":
		a, err := pic.Hex(set["front"])
		if err != nil {
			return nil, err
		}
		b, err := pic.Hex(set["back"])
		if err != nil {
			return nil, err
		}
		r := float64(int(pic.Contrast(a, b)*100)) / 100 // cut, never rounded up over a limit
		say := "too weak for text"
		switch {
		case r >= 7:
			say = "good for all text (AAA)"
		case r >= 4.5:
			say = "good for normal text (AA)"
		case r >= 3:
			say = "only for large text (AA)"
		}
		return Text(fmt.Sprintf("%.2f : 1, %s", r, say)), nil
	}
	return nil, errors.New("this kind of node cannot be made")
}

// hasWord looks for whole words without looking at capital letters.
func hasWord(s, w string) bool {
	split := func(x string) []string {
		return strings.FieldsFunc(strings.ToLower(x), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsNumber(r) && !unicode.IsMark(r) })
	}
	a, b := split(s), split(w)
	if len(b) == 0 {
		return false
	}
	for i := 0; i+len(b) <= len(a); i++ {
		if slices.Equal(a[i:i+len(b)], b) {
			return true
		}
	}
	return false
}

func compare(a, b string) int {
	x, e1 := number(a)
	y, e2 := number(b)
	switch {
	case e1 == nil && e2 == nil:
		return x.Cmp(y)
	case e1 == nil:
		return -1
	case e2 == nil:
		return 1
	}
	if c := cmp.Compare(strings.ToLower(a), strings.ToLower(b)); c != 0 {
		return c
	}
	return cmp.Compare(a, b)
}

func keep(c Cell, how, val string) bool {
	t, v := strings.TrimSpace(c.T), strings.TrimSpace(val)
	equal := func() bool {
		x, e1 := number(t)
		y, e2 := number(v)
		if e1 == nil && e2 == nil {
			return x.Cmp(y) == 0
		}
		return strings.EqualFold(t, v)
	}
	switch how {
	case "equal to":
		return equal()
	case "not equal to":
		return !equal()
	case "containing":
		return strings.Contains(strings.ToLower(t), strings.ToLower(v))
	case "not containing":
		return !strings.Contains(strings.ToLower(t), strings.ToLower(v))
	case "more than", "less than":
		x, e1 := number(t)
		y, e2 := number(v)
		if e1 != nil || e2 != nil {
			return false
		}
		return x.Cmp(y) == If(how == "more than", 1, -1)
	case "filled in":
		return t != "" || c.P != ""
	case "empty":
		return t == "" && c.P == ""
	}
	return true
}

var numberForm = regexp.MustCompile(`^[+-]?(\d{1,40}(\.\d{0,20})?|\.\d{1,20})$`)

func number(s string) (*big.Rat, error) {
	t := strings.TrimSpace(s)
	if !numberForm.MatchString(t) {
		if t == "" {
			return nil, errors.New("a number is missing")
		}
		return nil, fmt.Errorf("“%s” is not a number like 1250.50", clip(t, 30))
	}
	r, ok := new(big.Rat).SetString(t)
	if !ok {
		return nil, fmt.Errorf("“%s” is not a number", clip(t, 30))
	}
	return r, nil
}

// decimal rounds half away from zero.
func decimal(r *big.Rat, places int) string {
	s := r.FloatString(places) // rounds halves away from zero
	if strings.Trim(s, "-0.") == "" {
		s = strings.TrimPrefix(s, "-")
	}
	return s
}

// formula is a parsed calculation. Names are columns.
type formula struct {
	op   byte // n number, c column, + - * / u (minus), r round, m min, M max
	num  *big.Rat
	col  string
	args []*formula
}

type reader struct {
	s []rune
	i int
	d int
}

func parseFormula(s string) (*formula, error) {
	r := &reader{s: []rune(s)}
	f, err := r.sum()
	if err != nil {
		return nil, err
	}
	if r.skip(); r.i < len(r.s) {
		return nil, fmt.Errorf("the formula cannot be read at “%s”", clip(string(r.s[r.i:]), 20))
	}
	return f, nil
}

func (r *reader) skip() {
	for r.i < len(r.s) && unicode.IsSpace(r.s[r.i]) {
		r.i++
	}
}

func (r *reader) peek() rune {
	if r.skip(); r.i < len(r.s) {
		return r.s[r.i]
	}
	return 0
}

func (r *reader) list(next func() (*formula, error), ops string) (*formula, error) {
	a, err := next()
	for err == nil && r.peek() != 0 && strings.ContainsRune(ops, r.peek()) {
		op := byte(r.s[r.i])
		r.i++
		var b *formula
		if b, err = next(); err == nil {
			a = &formula{op: op, args: []*formula{a, b}}
		}
	}
	return a, err
}

func (r *reader) sum() (*formula, error)     { return r.list(r.product, "+-") }
func (r *reader) product() (*formula, error) { return r.list(r.atom, "*/") }

func (r *reader) atom() (*formula, error) {
	if r.d++; r.d > 60 {
		return nil, errors.New("the formula is nested too deeply")
	}
	defer func() { r.d-- }()
	c := r.peek()
	switch {
	case c == 0:
		return nil, errors.New("the formula ends too early")
	case c == '-':
		r.i++
		a, err := r.atom()
		return &formula{op: 'u', args: []*formula{a}}, err
	case c == '(':
		r.i++
		a, err := r.sum()
		if err != nil {
			return nil, err
		}
		if r.peek() != ')' {
			return nil, errors.New("a closing bracket is missing")
		}
		r.i++
		return a, nil
	case c == '[':
		end := slices.Index(r.s[r.i:], ']')
		if end < 2 {
			return nil, errors.New("a name in [ ] is not complete")
		}
		name := string(r.s[r.i+1 : r.i+end])
		r.i += end + 1
		return &formula{op: 'c', col: name}, nil
	case c >= '0' && c <= '9' || c == '.':
		j := r.i
		for j < len(r.s) && (r.s[j] >= '0' && r.s[j] <= '9' || r.s[j] == '.') {
			j++
		}
		n, err := number(string(r.s[r.i:j]))
		r.i = j
		return &formula{op: 'n', num: n}, err
	case unicode.IsLetter(c) || c == '_':
		j := r.i
		for j < len(r.s) && (unicode.IsLetter(r.s[j]) || unicode.IsNumber(r.s[j]) || unicode.IsMark(r.s[j]) || r.s[j] == '_') {
			j++
		}
		name := string(r.s[r.i:j])
		r.i = j
		if r.peek() != '(' {
			return &formula{op: 'c', col: name}, nil
		}
		op, ok := map[string]byte{"round": 'r', "min": 'm', "max": 'M'}[strings.ToLower(name)]
		if !ok {
			return nil, fmt.Errorf("there is no function “%s”; round, min and max exist", clip(name, 20))
		}
		f := &formula{op: op}
		for {
			r.i++
			a, err := r.sum()
			if err != nil {
				return nil, err
			}
			f.args = append(f.args, a)
			if r.peek() == ',' && len(f.args) < 20 {
				continue
			}
			break
		}
		if r.peek() != ')' {
			return nil, errors.New("a closing bracket is missing")
		}
		r.i++
		if op == 'r' && len(f.args) > 2 || op != 'r' && len(f.args) < 2 {
			return nil, fmt.Errorf("“%s” has a wrong number of values", name)
		}
		return f, nil
	}
	return nil, fmt.Errorf("the formula cannot be read at “%s”", clip(string(r.s[r.i:]), 20))
}

func (f *formula) value(col func(string) (*big.Rat, error), depth int) (*big.Rat, error) {
	switch f.op {
	case 'n':
		return f.num, nil
	case 'c':
		return col(f.col)
	}
	v := make([]*big.Rat, len(f.args))
	for i, a := range f.args {
		var err error
		if v[i], err = a.value(col, depth+1); err != nil {
			return nil, err
		}
		if v[i].Num().BitLen()+v[i].Denom().BitLen() > 40000 {
			return nil, errors.New("the number is too large")
		}
	}
	o := new(big.Rat)
	switch f.op {
	case 'u':
		return o.Neg(v[0]), nil
	case '+':
		return o.Add(v[0], v[1]), nil
	case '-':
		return o.Sub(v[0], v[1]), nil
	case '*':
		return o.Mul(v[0], v[1]), nil
	case '/':
		if v[1].Sign() == 0 {
			return nil, errors.New("a division by zero")
		}
		return o.Quo(v[0], v[1]), nil
	case 'r':
		p := 0
		if len(v) == 2 {
			if !v[1].IsInt() || !v[1].Num().IsInt64() || v[1].Num().Int64() < 0 || v[1].Num().Int64() > 12 {
				return nil, errors.New("round needs 0 to 12 decimal places")
			}
			p = int(v[1].Num().Int64())
		}
		o.SetString(decimal(v[0], p))
		return o, nil
	}
	best := v[0]
	for _, x := range v[1:] {
		if x.Cmp(best) == If(f.op == 'm', -1, 1) {
			best = x
		}
	}
	return best, nil
}
