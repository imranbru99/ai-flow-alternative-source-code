package sheet

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"
)

// Limits of a sheet.
const (
	MaxNodes = 1000
	MaxTakes = 8
	MaxFree  = 24
	MaxShow  = 100
)

// Take is one version of a node. It changes some settings and leaves the others as they are.
type Take struct {
	ID    string            `json:"id"`
	Name  string            `json:"name,omitempty"`
	Set   map[string]string `json:"set,omitempty"`
	Round int               `json:"round,omitempty"` // a model is asked again for every new round
	Hold  map[string]int64  `json:"hold,omitempty"`  // results kept by a person: row (or "") to number
}

// Node is one box on the sheet.
type Node struct {
	ID     string            `json:"id"`
	Kind   string            `json:"kind"`
	Title  string            `json:"title"`
	X      int               `json:"x"`
	Y      int               `json:"y"`
	Set    map[string]string `json:"set,omitempty"`
	In     map[string]string `json:"in,omitempty"`   // input to the node it comes from
	Each   string            `json:"each,omitempty"` // the table whose rows this node works through
	Takes  []Take            `json:"takes"`
	Chosen string            `json:"chosen"`
	Pick   map[string]string `json:"pick,omitempty"` // row to version, where a row differs from Chosen
	Lit    map[string]bool   `json:"lit,omitempty"`  // settings that were filled in from outside: {{names}} in them stay as they are
}

// literally marks a setting as filled in from outside and makes it count for every version.
func (n *Node) literally(key string) {
	if n.Lit == nil {
		n.Lit = map[string]bool{}
	}
	n.Lit[key] = true
	for i := range n.Takes {
		delete(n.Takes[i].Set, key)
	}
}

// FillIn puts the answers of a form into a sheet. Answers are data: nothing in them is looked up or carried out.
func (d *Doc) FillIn(f Field, val string) error {
	n := d.Nodes[f.Node]
	if n == nil || KindOf(n.Kind) == nil {
		return errors.New("this field leads nowhere")
	}
	if err := KindOf(n.Kind).checkSetting(f.Set, val); err != nil {
		return err
	}
	if n.Set == nil {
		n.Set = map[string]string{}
	}
	n.Set[f.Set] = val
	n.literally(f.Set)
	return nil
}

// Slim keeps only what the given nodes need, and only the chosen version of each.
func (d *Doc) Slim(ids ...string) *Doc {
	want, c := d.Before(ids...), d.Clone()
	c.Show = nil
	for id, n := range c.Nodes {
		if !want[id] {
			delete(c.Nodes, id)
			continue
		}
		t := *n.Take(n.Chosen)
		n.Takes, n.Pick = []Take{t}, nil
		n.Takes[0].Hold = nil
	}
	return c
}

// Doc is a whole sheet.
type Doc struct {
	Nodes map[string]*Node `json:"nodes"`
	Show  []string         `json:"show,omitempty"` // nodes in the order of the presentation
}

// New is an empty sheet.
func New() *Doc { return &Doc{Nodes: map[string]*Node{}} }

// Clone copies a sheet, so that a refused change leaves nothing behind.
func (d *Doc) Clone() *Doc {
	c := &Doc{Nodes: make(map[string]*Node, len(d.Nodes)), Show: slices.Clone(d.Show)}
	for k, n := range d.Nodes {
		c.Nodes[k] = n.clone()
	}
	return c
}

func (n *Node) clone() *Node {
	c := *n
	c.Set, c.In, c.Pick, c.Lit, c.Takes = maps.Clone(n.Set), maps.Clone(n.In), maps.Clone(n.Pick), maps.Clone(n.Lit), slices.Clone(n.Takes)
	for i := range c.Takes {
		c.Takes[i].Set, c.Takes[i].Hold = maps.Clone(c.Takes[i].Set), maps.Clone(c.Takes[i].Hold)
	}
	return &c
}

// Take finds a version of a node.
func (n *Node) Take(id string) *Take {
	for i := range n.Takes {
		if n.Takes[i].ID == id {
			return &n.Takes[i]
		}
	}
	return nil
}

// Get is a setting of a version: its own value, else that of the node, else the usual one.
func (n *Node) Get(t *Take, key string) string {
	if t != nil {
		if v, ok := t.Set[key]; ok {
			return v
		}
	}
	if v, ok := n.Set[key]; ok {
		return v
	}
	if k := KindOf(n.Kind); k != nil {
		if s := k.Setting(key); s != nil {
			return s.Default
		}
	}
	return ""
}

// Sources lists the nodes that a node reads.
func (n *Node) Sources() []string {
	out := []string{}
	for _, k := range slices.Sorted(maps.Keys(n.In)) {
		out = append(out, n.In[k])
	}
	if n.Each != "" {
		out = append(out, n.Each)
	}
	return out
}

// Order sorts the nodes so that each comes after its sources. Equal ones follow their place on the sheet.
func (d *Doc) Order() []string {
	keys := slices.SortedFunc(maps.Keys(d.Nodes), func(a, b string) int {
		x, y := d.Nodes[a], d.Nodes[b]
		if x.X != y.X {
			return x.X - y.X
		}
		if x.Y != y.Y {
			return x.Y - y.Y
		}
		return strings.Compare(a, b)
	})
	out, state := make([]string, 0, len(keys)), map[string]int{}
	var visit func(string)
	visit = func(id string) {
		if state[id] != 0 || d.Nodes[id] == nil {
			return
		}
		state[id] = 1
		for _, s := range d.Nodes[id].Sources() {
			visit(s)
		}
		state[id] = 2
		out = append(out, id)
	}
	for _, k := range keys {
		visit(k)
	}
	return out
}

// Before collects a node and everything it depends on.
func (d *Doc) Before(ids ...string) map[string]bool {
	ids, seen := slices.Clone(ids), map[string]bool{} // the list of the caller stays as it is
	for len(ids) > 0 {
		id := ids[len(ids)-1]
		ids = ids[:len(ids)-1]
		if n := d.Nodes[id]; n != nil && !seen[id] {
			seen[id] = true
			ids = append(ids, n.Sources()...)
		}
	}
	return seen
}

var (
	idForm   = regexp.MustCompile(`^[a-z][a-z0-9]{1,15}$`)
	rowForm  = regexp.MustCompile(`^[0-9a-f]{12}$`)
	hashForm = regexp.MustCompile(`^[0-9a-f]{32}$`)
	nameForm = regexp.MustCompile(`^[\p{L}\p{N}][\p{L}\p{M}\p{N} _.-]{0,39}$`)
)

// fixed names cannot be used for free inputs.
var fixed = []string{"each", "picture", "table", "text"}

func (k *Kind) takesInput(key string) error {
	if k.Port(key) != nil {
		return nil
	}
	if !k.Free {
		return fmt.Errorf("“%s” has no input called “%s”", k.Label, clip(key, 40))
	}
	if !nameForm.MatchString(key) {
		return errors.New("an input needs a short name of letters and numbers")
	}
	if slices.Contains(fixed, strings.ToLower(key)) {
		return fmt.Errorf("“%s” has a fixed meaning; choose another name for the input", key)
	}
	return nil
}

func (k *Kind) checkSetting(key, val string) error {
	if k.Rows && key == "as" {
		if len([]rune(val)) > 60 {
			return errors.New("the name of the column is too long")
		}
		return nil
	}
	if k.Key == "part" && strings.HasPrefix(key, "f_") {
		if !nameForm.MatchString(key[2:]) || len(val) > 100000 {
			return errors.New("this field of the part cannot hold that")
		}
		return nil
	}
	s := k.Setting(key)
	if s == nil {
		return fmt.Errorf("“%s” has no setting called “%s”", k.Label, clip(key, 40))
	}
	m := s.Max
	if m == 0 {
		m = 2000
	}
	if len(val) > m {
		return fmt.Errorf("“%s” is too long: at most %d signs", s.Label, m)
	}
	if strings.ContainsRune(val, 0) {
		return errors.New("a text contains a sign that cannot be stored")
	}
	if s.Type == "choice" && !s.Fill && !slices.Contains(s.Options, val) {
		return fmt.Errorf("“%s” is not one of the choices for “%s”", clip(val, 40), s.Label)
	}
	if s.Type == "picture" && val != "" && !hashForm.MatchString(val) {
		return errors.New("this is not one of your pictures")
	}
	return nil
}

func (n *Node) check() error {
	k := KindOf(n.Kind)
	if k == nil {
		return fmt.Errorf("there is no kind of node called “%s”", clip(n.Kind, 40))
	}
	if !idForm.MatchString(n.ID) {
		return errors.New("a node has a wrong number")
	}
	if len([]rune(n.Title)) > 120 {
		return errors.New("a title may have 120 signs")
	}
	if n.X < -200000 || n.X > 200000 || n.Y < -200000 || n.Y > 200000 {
		return errors.New("a node lies outside of the sheet")
	}
	for key, v := range n.Set {
		if err := k.checkSetting(key, v); err != nil {
			return err
		}
	}
	free := 0
	for key, from := range n.In {
		if err := k.takesInput(key); err != nil {
			return err
		}
		if k.Port(key) == nil {
			free++
		}
		if from == n.ID {
			return errCircle
		}
	}
	if free > MaxFree {
		return fmt.Errorf("a node takes at most %d named inputs", MaxFree)
	}
	if n.Each != "" && !k.Rows {
		return fmt.Errorf("“%s” cannot work on every row", k.Label)
	}
	if len(n.Takes) < 1 || len(n.Takes) > MaxTakes {
		return fmt.Errorf("a node has one to %d versions", MaxTakes)
	}
	seen := map[string]bool{}
	for _, t := range n.Takes {
		if !idForm.MatchString(t.ID) || seen[t.ID] || len([]rune(t.Name)) > 60 || t.Round < 0 || t.Round > 1_000_000 {
			return errors.New("a version of a node is not valid")
		}
		seen[t.ID] = true
		for key, v := range t.Set {
			if err := k.checkSetting(key, v); err != nil {
				return err
			}
		}
		if len(t.Hold) > MaxRows {
			return errors.New("too many kept results")
		}
		for r := range t.Hold {
			if k.Model == "" || r != "" && !rowForm.MatchString(r) {
				return errors.New("a kept result does not fit its node")
			}
		}
	}
	if !seen[n.Chosen] {
		return errors.New("the chosen version of a node does not exist")
	}
	if len(n.Pick) > MaxRows {
		return errors.New("too many choices for single rows")
	}
	for r, t := range n.Pick {
		if !rowForm.MatchString(r) || !seen[t] {
			return errors.New("a choice for a row is not valid")
		}
	}
	return nil
}

var errCircle = errors.New("this link would make a circle: a node cannot wait for its own result")

// Check looks at a whole sheet that came from outside.
func (d *Doc) Check() error {
	if d == nil || d.Nodes == nil {
		return errors.New("the sheet is empty")
	}
	if len(d.Nodes) > MaxNodes {
		return fmt.Errorf("a sheet holds at most %d nodes", MaxNodes)
	}
	for id, n := range d.Nodes {
		if n == nil || n.ID != id {
			return errors.New("the nodes of the sheet are mixed up")
		}
		if err := n.check(); err != nil {
			return fmt.Errorf("%s (node “%s”)", err, clip(n.Title, 40))
		}
		for _, s := range n.Sources() {
			if d.Nodes[s] == nil {
				return errors.New("a link comes from a node that does not exist")
			}
			if d.Nodes[s].Kind == "note" {
				return errors.New("a note has no result to link")
			}
		}
	}
	// a circle exists if somebody can come back to a node
	state := map[string]int{}
	var visit func(string) bool
	visit = func(id string) bool {
		if state[id] == 1 {
			return false
		}
		if state[id] == 2 {
			return true
		}
		state[id] = 1
		for _, s := range d.Nodes[id].Sources() {
			if !visit(s) {
				return false
			}
		}
		state[id] = 2
		return true
	}
	for id := range d.Nodes {
		if !visit(id) {
			return errCircle
		}
	}
	return checkShow(d, d.Show)
}

func checkShow(d *Doc, ids []string) error {
	if len(ids) > MaxShow {
		return fmt.Errorf("a presentation has at most %d pages", MaxShow)
	}
	seen := map[string]bool{}
	for _, id := range ids {
		if n := d.Nodes[id]; n == nil || seen[id] {
			return errors.New("the presentation names a node that is not there")
		}
		seen[id] = true
	}
	return nil
}

// JSON writes a sheet in a stable order.
func (d *Doc) JSON() string { b, _ := json.Marshal(d); return string(b) }

// Parse reads a stored sheet.
func Parse(s string) (*Doc, error) {
	d := New()
	if err := json.Unmarshal([]byte(s), d); err != nil {
		return nil, err
	}
	if d.Nodes == nil {
		d.Nodes = map[string]*Node{}
	}
	return d, nil
}
