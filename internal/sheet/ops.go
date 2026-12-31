package sheet

import (
	"errors"
	"fmt"
	"maps"
	"reflect"
	"slices"
	"strconv"
)

// Op is one small change. It says what its author saw before, so that nobody overwrites the work of somebody else.
type Op struct {
	Do    string      `json:"do"`
	ID    string      `json:"id,omitempty"`
	Key   string      `json:"key,omitempty"` // a setting, an input or a row
	Take  string      `json:"take,omitempty"`
	To    string      `json:"to,omitempty"`
	Was   *string     `json:"was,omitempty"`
	X     int         `json:"x,omitempty"`
	Y     int         `json:"y,omitempty"`
	N     int64       `json:"n,omitempty"`
	Node  *Node       `json:"node,omitempty"`
	T     *Take       `json:"t,omitempty"`
	List  []string    `json:"list,omitempty"`
	Seen  []string    `json:"seen,omitempty"`
	Back  [][2]string `json:"back,omitempty"`  // links that come back with a removed node
	Doc   *Doc        `json:"doc,omitempty"`   // the whole sheet, for returning to an earlier state
	Unset bool        `json:"unset,omitempty"` // the setting had no own value before
}

// Conflict tells that somebody else changed the same thing first. Nothing is overwritten.
type Conflict struct {
	ID, Key, Take, Now, Yours, What string
}

func (c *Conflict) Error() string {
	return c.What + " was changed by somebody else in the meantime. Nothing was overwritten."
}

// Moves reports whether a change only touches places on the sheet, not results.
func (o Op) Moves() bool { return o.Do == "move" || o.Do == "name" || o.Do == "show" }

func ptr(s string) *string { return &s }

// Apply makes one change and returns the changes that take it back. A refused change leaves the sheet as it was.
func (d *Doc) Apply(o Op) (undo []Op, err error) {
	n := d.Nodes[o.ID]
	if n != nil {
		old := n.clone()
		defer func() {
			if err != nil {
				*n = *old
			}
		}()
	}
	switch o.Do {
	case "add", "restore", "show", "doc":
	default:
		if n == nil {
			return nil, errors.New("this node is not on the sheet any more")
		}
	}
	was := func(now, what string) error {
		if o.Was == nil {
			return errors.New("the change does not say what was there before")
		}
		if *o.Was != now && now != o.To {
			return &Conflict{ID: o.ID, Key: o.Key, Take: o.Take, Now: now, Yours: o.To, What: what}
		}
		return nil
	}
	switch o.Do {
	case "add":
		if o.Node == nil || d.Nodes[o.Node.ID] != nil {
			return nil, errors.New("the new node is not valid")
		}
		if len(d.Nodes) >= MaxNodes {
			return nil, fmt.Errorf("a sheet holds at most %d nodes", MaxNodes)
		}
		c := o.Node.clone()
		if err := d.fits(c); err != nil {
			return nil, err
		}
		d.Nodes[c.ID] = c
		return []Op{{Do: "remove", ID: c.ID, Node: c.clone()}}, nil

	case "remove":
		if o.Node != nil { // taking back an addition: only while nobody else has worked with it
			a, b := *n, *o.Node
			a.X, a.Y, b.X, b.Y = 0, 0, 0, 0
			if !same(&a, &b) {
				return nil, &Conflict{ID: o.ID, What: "“" + n.Title + "”"}
			}
			for _, m := range d.Nodes {
				if slices.Contains(m.Sources(), o.ID) {
					return nil, &Conflict{ID: o.ID, What: "A link to “" + n.Title + "”"}
				}
			}
		}
		back := [][2]string{}
		for _, id := range slices.Sorted(maps.Keys(d.Nodes)) {
			m := d.Nodes[id]
			for _, k := range slices.Sorted(maps.Keys(m.In)) {
				if m.In[k] == o.ID {
					back = append(back, [2]string{id, k})
					delete(m.In, k)
				}
			}
			if m.Each == o.ID {
				back = append(back, [2]string{id, "each"})
				m.Each = ""
			}
		}
		list := []string(nil)
		if i := slices.Index(d.Show, o.ID); i >= 0 {
			list = []string{strconv.Itoa(i)}
			d.Show = slices.Delete(slices.Clone(d.Show), i, i+1)
		}
		delete(d.Nodes, o.ID)
		return []Op{{Do: "restore", Node: n, Back: back, List: list}}, nil

	case "restore":
		if o.Node == nil || d.Nodes[o.Node.ID] != nil {
			return nil, errors.New("the node is there already")
		}
		c := o.Node.clone()
		for k, from := range c.In { // sources that are gone by now stay unlinked
			if d.Nodes[from] == nil {
				delete(c.In, k)
			}
		}
		if d.Nodes[c.Each] == nil {
			c.Each = ""
		}
		if err := d.fits(c); err != nil {
			return nil, err
		}
		d.Nodes[c.ID] = c
		for _, b := range o.Back {
			m := d.Nodes[b[0]]
			if m == nil {
				continue
			}
			now := m.In[b[1]]
			if b[1] == "each" {
				now = m.Each
			}
			if now != "" {
				return nil, &Conflict{ID: m.ID, Key: b[1], What: "The input of “" + m.Title + "”"}
			}
			if d.Before(c.ID)[m.ID] {
				return nil, errCircle
			}
			m.link(b[1], c.ID)
		}
		if len(o.List) == 1 {
			i, _ := strconv.Atoi(o.List[0])
			d.Show = slices.Insert(slices.Clone(d.Show), min(max(i, 0), len(d.Show)), c.ID)
		}
		return []Op{{Do: "remove", ID: c.ID}}, nil

	case "move":
		undo = []Op{{Do: "move", ID: o.ID, X: n.X, Y: n.Y}}
		n.X, n.Y = o.X, o.Y
		return undo, n.check()

	case "name":
		if err := was(n.Title, "The title"); err != nil {
			return nil, err
		}
		undo = []Op{{Do: "name", ID: o.ID, To: n.Title, Was: ptr(o.To)}}
		n.Title = o.To
		return undo, n.check()

	case "set", "unset":
		k := KindOf(n.Kind)
		m, what := n.Set, "“"+label(k, o.Key)+"” of “"+n.Title+"”"
		var t *Take
		if o.Take != "" {
			if t = n.Take(o.Take); t == nil {
				return nil, errors.New("this version is not there any more")
			}
			m = t.Set
		}
		old, had := m[o.Key]
		if o.Do == "unset" {
			o.To = n.Get(nil, o.Key)
		}
		if err := was(n.Get(t, o.Key), what); err != nil {
			return nil, err
		}
		if m == nil {
			m = map[string]string{}
			if t != nil {
				t.Set = m
			} else {
				n.Set = m
			}
		}
		if o.Do == "unset" {
			delete(m, o.Key)
		} else {
			if err := k.checkSetting(o.Key, o.To); err != nil {
				return nil, err
			}
			m[o.Key] = o.To
		}
		u := Op{Do: "set", ID: o.ID, Take: o.Take, Key: o.Key, To: old, Was: ptr(n.Get(t, o.Key))}
		if !had {
			u.Do = "unset"
		}
		return []Op{u}, nil

	case "link":
		now := n.In[o.Key]
		if o.Key == "each" {
			now = n.Each
		}
		if err := was(now, "The input “"+o.Key+"” of “"+n.Title+"”"); err != nil {
			return nil, err
		}
		if o.To != "" {
			src := d.Nodes[o.To]
			if src == nil {
				return nil, errors.New("the node on the other side is not on the sheet any more")
			}
			if src.Kind == "note" {
				return nil, errors.New("a note has no result to link")
			}
			if d.Before(o.To)[o.ID] {
				return nil, errCircle
			}
		}
		n.link(o.Key, o.To)
		return []Op{{Do: "link", ID: o.ID, Key: o.Key, To: now, Was: ptr(o.To)}}, n.check()

	case "take+":
		if o.T == nil {
			return nil, errors.New("the new version is not valid")
		}
		t := *o.T
		t.Set, t.Hold = maps.Clone(t.Set), maps.Clone(t.Hold)
		at := len(n.Takes)
		if o.N > 0 && int(o.N) <= at {
			at = int(o.N) - 1
		}
		n.Takes = slices.Insert(slices.Clone(n.Takes), at, t)
		return []Op{{Do: "take-", ID: o.ID, Take: t.ID, T: o.T}}, n.check()

	case "take-":
		t := n.Take(o.Take)
		if t == nil {
			return nil, errors.New("this version is not there any more")
		}
		if o.T != nil && !sameTake(t, o.T) {
			return nil, &Conflict{ID: o.ID, Take: o.Take, What: "This version of “" + n.Title + "”"}
		}
		if n.Chosen == o.Take || slices.Contains(slices.Collect(maps.Values(n.Pick)), o.Take) {
			if len(n.Takes) == 1 {
				return nil, errors.New("a node keeps at least one version")
			}
			return nil, errors.New("this version is the chosen one; choose another one first")
		}
		i := slices.IndexFunc(n.Takes, func(x Take) bool { return x.ID == o.Take })
		gone := n.Takes[i]
		n.Takes = slices.Delete(slices.Clone(n.Takes), i, i+1)
		return []Op{{Do: "take+", ID: o.ID, T: &gone, N: int64(i + 1)}}, nil

	case "takename":
		t := n.Take(o.Take)
		if t == nil {
			return nil, errors.New("this version is not there any more")
		}
		if err := was(t.Name, "The name of this version"); err != nil {
			return nil, err
		}
		undo = []Op{{Do: "takename", ID: o.ID, Take: o.Take, To: t.Name, Was: ptr(o.To)}}
		t.Name = o.To
		return undo, n.check()

	case "round":
		t := n.Take(o.Take)
		if t == nil {
			return nil, errors.New("this version is not there any more")
		}
		if err := was(strconv.Itoa(t.Round), "The round of “"+n.Title+"”"); err != nil {
			return nil, err
		}
		to, err := strconv.Atoi(o.To)
		if err != nil {
			return nil, errors.New("the round is not a number")
		}
		undo = []Op{{Do: "round", ID: o.ID, Take: o.Take, To: strconv.Itoa(t.Round), Was: ptr(o.To)}}
		t.Round = to
		return undo, n.check()

	case "hold": // N is the number of the result, 0 lets it go
		t := n.Take(o.Take)
		if t == nil {
			return nil, errors.New("this version is not there any more")
		}
		now := t.Hold[o.Key]
		o.To = strconv.FormatInt(o.N, 10)
		if err := was(strconv.FormatInt(now, 10), "The kept result of “"+n.Title+"”"); err != nil {
			return nil, err
		}
		if t.Hold == nil {
			t.Hold = map[string]int64{}
		}
		if o.N == 0 {
			delete(t.Hold, o.Key)
		} else {
			t.Hold[o.Key] = o.N
		}
		return []Op{{Do: "hold", ID: o.ID, Take: o.Take, Key: o.Key, N: now, Was: ptr(o.To)}}, n.check()

	case "choose":
		if err := was(n.Chosen, "The choice for “"+n.Title+"”"); err != nil {
			return nil, err
		}
		undo = []Op{{Do: "choose", ID: o.ID, To: n.Chosen, Was: ptr(o.To)}}
		n.Chosen = o.To
		return undo, n.check()

	case "pick":
		now := n.Pick[o.Key]
		if err := was(now, "The choice for this row"); err != nil {
			return nil, err
		}
		if n.Pick == nil {
			n.Pick = map[string]string{}
		}
		if o.To == "" {
			delete(n.Pick, o.Key)
		} else {
			n.Pick[o.Key] = o.To
		}
		return []Op{{Do: "pick", ID: o.ID, Key: o.Key, To: now, Was: ptr(o.To)}}, n.check()

	case "show":
		if !slices.Equal(o.Seen, d.Show) && !slices.Equal(o.List, d.Show) {
			return nil, &Conflict{What: "The order of the presentation"}
		}
		if err := checkShow(d, o.List); err != nil {
			return nil, err
		}
		undo = []Op{{Do: "show", List: d.Show, Seen: slices.Clone(o.List)}}
		d.Show = slices.Clone(o.List)
		return undo, nil

	case "doc":
		if o.Doc == nil {
			return nil, errors.New("this change is not valid")
		}
		if err := o.Doc.Check(); err != nil {
			return nil, err
		}
		if o.Node != nil {
			return nil, errors.New("this change is not valid")
		}
		old, c := d.Clone(), o.Doc.Clone()
		d.Nodes, d.Show = c.Nodes, c.Show
		return []Op{{Do: "doc", Doc: old}}, nil
	}
	return nil, errors.New("this change is not known")
}

func (n *Node) link(key, from string) {
	switch {
	case key == "each":
		n.Each = from
	case from == "":
		delete(n.In, key)
	default:
		if n.In == nil {
			n.In = map[string]string{}
		}
		n.In[key] = from
	}
}

// fits checks a node before it joins the sheet.
func (d *Doc) fits(n *Node) error {
	if err := n.check(); err != nil {
		return err
	}
	for _, s := range n.Sources() {
		if d.Nodes[s] == nil || d.Nodes[s].Kind == "note" {
			return errors.New("the node on the other side is not on the sheet any more")
		}
	}
	return nil
}

func same(a, b *Node) bool {
	x, y := a.clone(), b.clone()
	for _, n := range []*Node{x, y} {
		if len(n.Set) == 0 {
			n.Set = nil
		}
		if len(n.In) == 0 {
			n.In = nil
		}
		if len(n.Pick) == 0 {
			n.Pick = nil
		}
		for i := range n.Takes {
			tidy(&n.Takes[i])
		}
	}
	return reflect.DeepEqual(x, y)
}

func tidy(t *Take) {
	if len(t.Set) == 0 {
		t.Set = nil
	}
	if len(t.Hold) == 0 {
		t.Hold = nil
	}
}

func sameTake(a, b *Take) bool {
	x, y := *a, *b
	tidy(&x)
	tidy(&y)
	return reflect.DeepEqual(x, y)
}

func label(k *Kind, key string) string {
	if s := k.Setting(key); s != nil {
		return s.Label
	}
	if len(key) > 2 && key[:2] == "f_" {
		return key[2:]
	}
	return key
}
