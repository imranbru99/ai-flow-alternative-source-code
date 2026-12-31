package sheet

import (
	"errors"
	"fmt"
	"math/rand/v2"
	"strings"
	"testing"
	"time"
)

func node(id, kind string, set ...string) *Node {
	n := &Node{ID: id, Kind: kind, Title: strings.ToUpper(id), Set: map[string]string{}, In: map[string]string{}, Takes: []Take{{ID: "a1"}}, Chosen: "a1"}
	for i := 0; i+1 < len(set); i += 2 {
		n.Set[set[i]] = set[i+1]
	}
	return n
}

func must(t *testing.T, d *Doc, ops ...Op) {
	t.Helper()
	for _, o := range ops {
		if _, err := d.Apply(o); err != nil {
			t.Fatalf("%s %s: %v", o.Do, o.ID, err)
		}
	}
}

var env = &Env{Find: func(string) *Got { return nil }, Held: func(int64) *Got { return nil }, Part: func(int64, int) *Part { return nil }, Conn: func(id string) (string, string) {
	if id == "1" {
		return "m1", "text"
	}
	return "", ""
}, Has: func(string) bool { return true }}

func TestCirclesAreRefused(t *testing.T) {
	d := New()
	for _, id := range []string{"aa", "bb", "cc"} {
		must(t, d, Op{Do: "add", Node: node(id, "template", "text", "x")})
	}
	link := func(from, to string) Op { return Op{Do: "link", ID: to, Key: "in", To: from, Was: ptr("")} }
	must(t, d, link("aa", "bb"), link("bb", "cc"))
	for _, o := range []Op{link("cc", "aa"), link("aa", "aa"), {Do: "link", ID: "aa", Key: "each", To: "cc", Was: ptr("")}} {
		before := d.JSON()
		if _, err := d.Apply(o); err == nil {
			t.Errorf("%+v made a circle", o)
		}
		if d.JSON() != before {
			t.Error("a refused change has left something behind")
		}
	}
	bad := d.Clone()
	bad.Nodes["aa"].In = map[string]string{"in": "cc"}
	if bad.Check() == nil {
		t.Error("a whole sheet with a circle was accepted")
	}
	n := node("dd", "template")
	n.In["in"] = "dd"
	if _, err := d.Apply(Op{Do: "add", Node: n}); err == nil {
		t.Error("a node that reads itself was accepted")
	}
	// even if one gets into the program some other way, it ends
	done := make(chan bool)
	go func() { bad.Order(); bad.Before("aa"); Eval(bad, env); done <- true }()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("a circle never ends")
	}
}

func TestNothingIsOverwritten(t *testing.T) {
	d := New()
	must(t, d, Op{Do: "add", Node: node("aa", "text", "text", "one")})
	must(t, d, Op{Do: "set", ID: "aa", Key: "text", To: "two", Was: ptr("one")})
	_, err := d.Apply(Op{Do: "set", ID: "aa", Key: "text", To: "three", Was: ptr("one")})
	var c *Conflict
	if !errors.As(err, &c) || c.Now != "two" || c.Yours != "three" {
		t.Fatalf("%v %+v", err, c)
	}
	if d.Nodes["aa"].Set["text"] != "two" {
		t.Error("the word of the first person is gone")
	}
	if _, err := d.Apply(Op{Do: "set", ID: "aa", Key: "text", To: "x"}); err == nil {
		t.Error("a change that does not say what was there was accepted")
	}
	must(t, d, Op{Do: "set", ID: "aa", Key: "text", To: "two", Was: ptr("one")}) // both wanted the same
	must(t, d, Op{Do: "move", ID: "aa", X: 5, Y: 6}, Op{Do: "move", ID: "aa", X: 7, Y: 8})
	if n := d.Nodes["aa"]; n.X != 7 || n.Y != 8 {
		t.Error("the later place wins")
	}
}

// Any mix of changes can be taken back exactly.
func TestEveryChangeCanBeTakenBack(t *testing.T) {
	r := rand.New(rand.NewPCG(4, 2))
	kinds := []string{"text", "template", "filter", "crop", "letter", "drawing", "write", "note", "table"}
	for round := range 60 {
		d := New()
		type st struct {
			before string
			back   []Op
		}
		var steps []st
		ids := []string{"zz"}
		any := func() string { return ids[r.IntN(len(ids))] }
		for i := range 60 {
			id := any()
			n := d.Nodes[id]
			var o Op
			switch r.IntN(13) {
			case 0, 1, 2:
				id = fmt.Sprintf("n%d", i)
				ids = append(ids, id)
				o = Op{Do: "add", Node: node(id, kinds[r.IntN(len(kinds))])}
			case 3:
				o = Op{Do: "remove", ID: id}
			case 4:
				o = Op{Do: "move", ID: id, X: r.IntN(900), Y: r.IntN(900)}
			case 5, 6:
				key := []string{"text", "ratio", "colour", "number", "column"}[r.IntN(5)]
				take := ""
				if n != nil && r.IntN(2) == 0 {
					take = n.Takes[r.IntN(len(n.Takes))].ID
				}
				val := []string{"1", "4:5", "#aabbcc", "hello"}[r.IntN(4)]
				if n != nil {
					o = Op{Do: "set", ID: id, Key: key, Take: take, To: val, Was: ptr(n.Get(n.Take(take), key))}
				}
			case 7, 8:
				key := []string{"in", "picture", "table", "each", "text"}[r.IntN(5)]
				if n != nil {
					was := n.In[key]
					if key == "each" {
						was = n.Each
					}
					o = Op{Do: "link", ID: id, Key: key, To: any(), Was: &was}
				}
			case 9:
				o = Op{Do: "take+", ID: id, T: &Take{ID: fmt.Sprintf("t%d", i), Set: map[string]string{}}}
			case 10:
				if n != nil {
					o = Op{Do: "take-", ID: id, Take: n.Takes[r.IntN(len(n.Takes))].ID}
				}
			case 11:
				if n != nil {
					o = Op{Do: "choose", ID: id, To: n.Takes[r.IntN(len(n.Takes))].ID, Was: ptr(n.Chosen)}
				}
			case 12:
				o = Op{Do: "show", List: []string{any()}, Seen: d.Show}
			}
			if o.Do == "" {
				continue
			}
			before := d.JSON()
			back, err := d.Apply(o)
			if err != nil {
				if d.JSON() != before {
					t.Fatalf("round %d: refused %s left something behind: %v", round, o.Do, err)
				}
				continue
			}
			if err := d.Check(); err != nil {
				t.Fatalf("round %d: after %s the sheet is broken: %v", round, o.Do, err)
			}
			steps = append(steps, st{before, back})
		}
		if len(steps) < 15 {
			t.Fatalf("only %d changes worked", len(steps))
		}
		for i := len(steps) - 1; i >= 0; i-- {
			for _, o := range steps[i].back {
				if _, err := d.Apply(o); err != nil {
					t.Fatalf("round %d: taking back %s: %v", round, o.Do, err)
				}
			}
			if d.JSON() != steps[i].before {
				t.Fatalf("round %d step %d:\n%s\n%s", round, i, d.JSON(), steps[i].before)
			}
		}
	}
}

func text(t *testing.T, d *Doc, id string) string {
	t.Helper()
	v := Eval(d, env).Nodes[id]
	if v == nil || v.Value == nil {
		t.Fatalf("%s has no result: %+v", id, v)
	}
	if v.Value.Kind == "text" {
		return v.Value.Text
	}
	return string(v.Value.CSV(func(h string) string { return h }))
}

func TestExactNodes(t *testing.T) {
	d := New()
	must(t, d, Op{Do: "add", Node: node("ta", "table", "csv", "name,net,left\nApple,0.10,3\nBeet,1.005,0\nİ̇stanbul,3,12\n")})
	calc := node("ca", "calc", "formula", "round(net * 3, 2) + 0.2", "name", "sum", "places", "2")
	calc.In["table"] = "ta"
	must(t, d, Op{Do: "add", Node: calc})
	if got := text(t, d, "ca"); !strings.Contains(got, "Apple,0.10,3,0.50") || !strings.Contains(got, "Beet,1.005,0,3.22") {
		t.Error(got) // 3 * 1.005 is 3.015, rounded 3.02
	}
	f := node("fi", "filter", "column", "left", "how", "more than", "value", "0", "sort", "left", "down", "down")
	f.In["table"] = "ta"
	must(t, d, Op{Do: "add", Node: f})
	if got := text(t, d, "fi"); strings.Contains(got, "Beet") || strings.Index(got, "stanbul") > strings.Index(got, "Apple") {
		t.Error(got)
	}
	te := node("te", "template", "text", "{{name}}: {{net}} {{ name }}")
	te.Each = "ta"
	must(t, d, Op{Do: "add", Node: te})
	if got := text(t, d, "te"); !strings.Contains(got, "Apple: 0.10 Apple") || !strings.Contains(got, "İ̇stanbul: 3") {
		t.Error(got)
	}
	j := node("jo", "join", "text", "{{name}}", "mark", "comma")
	j.In["table"] = "fi"
	must(t, d, Op{Do: "add", Node: j})
	if got := text(t, d, "jo"); got != "İ̇stanbul, Apple" {
		t.Error(got)
	}
	ch := node("ch", "check", "most", "8", "avoid", "beet")
	ch.In["text"], ch.Set["column"] = "ta", "name"
	must(t, d, Op{Do: "add", Node: ch})
	if got := text(t, d, "ch"); !strings.Contains(got, "Beet") || strings.Count(got, "good") != 1 {
		t.Error(got)
	}
	for f, ok := range map[string]bool{"net/0": false, "1/3": true, "((((net": false, "net net": false, "[net]+1": true, "nope*2": false, strings.Repeat("(", 5000) + "1": false, "min(net, 1)": true, "": false} {
		c := d.Clone()
		c.Nodes["ca"].Set["formula"] = f
		v := Eval(c, env).Nodes["ca"]
		if good := v.State == "done" && !strings.Contains(string(v.Value.CSV(nil)), "?"); good != ok {
			t.Errorf("%.20q: %s %s", f, v.State, v.Say)
		}
	}
}

func TestInsertedWordsAreNotReadAgain(t *testing.T) {
	d := New()
	a, b := node("aa", "text", "text", "{{secret}} and {{b}}"), node("bb", "text", "text", "inner")
	c := node("cc", "template", "text", "{{a}} / {{b}}")
	c.In = map[string]string{"a": "aa", "b": "bb"}
	must(t, d, Op{Do: "add", Node: a}, Op{Do: "add", Node: b}, Op{Do: "add", Node: c})
	if got := text(t, d, "cc"); got != "{{secret}} and {{b}} / inner" {
		t.Error(got)
	}
	if err := d.FillIn(Field{Node: "cc", Set: "text"}, "{{b}}"); err != nil {
		t.Fatal(err)
	}
	if got := text(t, d, "cc"); got != "{{b}}" {
		t.Error("the answer of a stranger was read as a template:", got)
	}
}

func TestTables(t *testing.T) {
	v, err := ReadTable("\ufeffa;b;a\n=1+1;\"x\ny\";3\n+SUM(A1);-5;@cmd\n")
	if err != nil {
		t.Fatal(err)
	}
	if len(v.Cols) != 3 || v.Cols[0] == v.Cols[2] || len(v.Rows) != 2 {
		t.Fatalf("%q", v.Cols)
	}
	out := string(v.CSV(nil))
	for _, l := range strings.FieldsFunc(out, func(r rune) bool { return strings.ContainsRune(";,\n\"", r) }) {
		if strings.ContainsAny(l[:1], "=+@") {
			t.Errorf("%q can be run by a spreadsheet", l)
		}
	}
	if !strings.Contains(out, "-5") || strings.Contains(out, "'-5") {
		t.Error("a negative number is a number:", out)
	}
	var big strings.Builder
	big.WriteString("n\n")
	for i := range MaxRows + 5 {
		fmt.Fprintln(&big, i)
	}
	if _, err := ReadTable(big.String()); err == nil {
		t.Error("too many rows were accepted")
	}
}

func TestLongListsAndLargeSheetsAreQuick(t *testing.T) {
	d := New()
	var csv strings.Builder
	csv.WriteString("name,net\n")
	for i := range 1000 {
		fmt.Fprintf(&csv, "row %d,%d.10\n", i, i)
	}
	must(t, d, Op{Do: "add", Node: node("ta", "table", "csv", csv.String())})
	last := "ta"
	for i := range 499 {
		id := fmt.Sprintf("n%d", i)
		n := node(id, "template", "text", "{{name}} "+id)
		if i < 5 {
			n.Each = "ta"
		} else {
			n.Set["text"] = "{{x}}."
			if n.In["x"] = last; i == 5 {
				n.Set["text"], n.In = "start", map[string]string{}
			}
		}
		must(t, d, Op{Do: "add", Node: n})
		last = id
	}
	t0 := time.Now()
	v := Eval(d, env)
	took := time.Since(t0)
	if len(v.Nodes) != 500 || v.Nodes["n498"].State != "done" || len(v.Nodes["n0"].Value.Rows) != 1000 {
		t.Fatal("not everything was worked out")
	}
	if took > 2*time.Second {
		t.Error("500 nodes took", took)
	}
	t.Log("500 nodes with 5,000 row results:", took)
	if _, err := Parse(d.JSON()); err != nil {
		t.Error(err)
	}
}

func TestDamagedSheetsAreRefused(t *testing.T) {
	good := New()
	must(t, good, Op{Do: "add", Node: node("aa", "text", "text", "x")})
	for name, s := range map[string]string{
		"no JSON": "{", "null node": `{"nodes":{"aa":null}}`, "other name": strings.Replace(good.JSON(), `"id":"aa"`, `"id":"bb"`, 1),
		"no kind": strings.Replace(good.JSON(), `"text"`, `"script"`, 1), "no version": `{"nodes":{"aa":{"id":"aa","kind":"text","title":"x","takes":[],"chosen":""}}}`,
		"unknown source": `{"nodes":{"aa":{"id":"aa","kind":"template","title":"x","in":{"q":"zz"},"takes":[{"id":"a1"}],"chosen":"a1"}}}`,
		"wrong chosen":   `{"nodes":{"aa":{"id":"aa","kind":"text","title":"x","takes":[{"id":"a1"}],"chosen":"zz"}}}`,
		"hostile id":     `{"nodes":{"../x":{"id":"../x","kind":"text","title":"x","takes":[{"id":"a1"}],"chosen":"a1"}}}`,
	} {
		d, err := Parse(s)
		if err == nil {
			err = d.Check()
		}
		if err == nil {
			t.Error(name, "was accepted")
		}
	}
}
