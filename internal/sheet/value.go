// Package sheet holds the rules of a creative sheet: its nodes and links, how several people change it, and how
// results follow from inputs and settings. It has no side effects: what costs time or money is only listed as needed.
package sheet

import (
	"bytes"
	"crypto/sha256"
	"encoding/csv"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"
)

// Limits of one value.
const (
	MaxText  = 400_000
	MaxRows  = 5000
	MaxCols  = 60
	MaxTable = 3_000_000
)

// Cell is one field of a table: a text or a picture. A text can never pretend to be a picture.
type Cell struct {
	T string `json:"t,omitempty"`
	P string `json:"p,omitempty"`
}

// Value is what a node gives to the next one.
type Value struct {
	Kind string   `json:"kind"` // text, table or picture
	Text string   `json:"text,omitempty"`
	Pic  string   `json:"pic,omitempty"`
	Cols []string `json:"cols,omitempty"`
	Rows [][]Cell `json:"rows,omitempty"`
	hash string
}

// Text makes a text value.
func Text(s string) *Value { return &Value{Kind: "text", Text: s} }

// Picture makes a picture value from the number of its content.
func Picture(h string) *Value { return &Value{Kind: "picture", Pic: h} }

// Hash is the fingerprint of the content.
func (v *Value) Hash() string {
	if v.hash == "" {
		b, _ := json.Marshal(v)
		v.hash = sum(b)
	}
	return v.hash
}

func sum(b []byte) string { h := sha256.Sum256(b); return hex.EncodeToString(h[:16]) }

// Size is the weight of a value in bytes.
func (v *Value) Size() int {
	if v == nil {
		return 0
	}
	n := len(v.Text) + 40
	for _, r := range v.Rows {
		for _, c := range r {
			n += len(c.T) + len(c.P) + 8
		}
	}
	return n
}

func (v *Value) fits() error {
	switch {
	case len(v.Text) > MaxText:
		return errors.New("the text would become longer than 400,000 signs")
	case len(v.Rows) > MaxRows:
		return errors.New("the table would have more than 5,000 rows")
	case len(v.Cols) > MaxCols:
		return errors.New("the table would have more than 60 columns")
	case v.Size() > MaxTable:
		return errors.New("the table would become larger than 3 MB")
	}
	return nil
}

// Pics lists the pictures inside a value.
func (v *Value) Pics() (out []string) {
	if v == nil {
		return nil
	}
	if v.Pic != "" {
		out = append(out, v.Pic)
	}
	for _, r := range v.Rows {
		for _, c := range r {
			if c.P != "" {
				out = append(out, c.P)
			}
		}
	}
	return out
}

// Col finds a column by its name, first exactly, then without looking at capital letters.
func (v *Value) Col(name string) int { return find(v.Cols, name) }

func find(cols []string, name string) int {
	name = strings.TrimSpace(name)
	if i := slices.Index(cols, name); i >= 0 {
		return i
	}
	return slices.IndexFunc(cols, func(c string) bool { return strings.EqualFold(c, name) })
}

// ReadTable reads comma, semicolon or tab separated text whose first line holds the names of the columns.
func ReadTable(s string) (*Value, error) {
	s = strings.TrimPrefix(s, "\ufeff")
	if strings.TrimSpace(s) == "" {
		return nil, errors.New("the table is empty; write the names of the columns in the first line")
	}
	if len(s) > MaxTable {
		return nil, errors.New("the table is larger than 3 MB")
	}
	if !utf8.ValidString(s) {
		return nil, errors.New("the table is not written in UTF-8; save it again as “CSV UTF-8”")
	}
	first, _, _ := strings.Cut(strings.TrimLeft(s, "\r\n"), "\n")
	sep, best := ',', 0
	for _, r := range []rune{',', ';', '\t'} {
		if n := strings.Count(first, string(r)); n > best {
			sep, best = r, n
		}
	}
	rd := csv.NewReader(strings.NewReader(s))
	rd.Comma, rd.FieldsPerRecord, rd.LazyQuotes = sep, -1, true
	v := &Value{Kind: "table"}
	for {
		rec, err := rd.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("the table cannot be read: %s", strings.TrimPrefix(err.Error(), "parse error on "))
		}
		if v.Cols == nil {
			if len(rec) > MaxCols {
				return nil, errors.New("the table has more than 60 columns")
			}
			for i, c := range rec {
				c = strings.TrimSpace(c)
				if c == "" {
					c = "column " + strconv.Itoa(i+1)
				}
				v.Cols = append(v.Cols, fresh(v.Cols, clip(c, 60)))
			}
			continue
		}
		if len(rec) == 1 && strings.TrimSpace(rec[0]) == "" {
			continue
		}
		if len(rec) > len(v.Cols) {
			return nil, fmt.Errorf("row %d has %d fields, but there are only %d columns", len(v.Rows)+1, len(rec), len(v.Cols))
		}
		row := make([]Cell, len(v.Cols))
		for i, c := range rec {
			row[i].T = c
		}
		if v.Rows = append(v.Rows, row); len(v.Rows) > MaxRows {
			return nil, errors.New("the table has more than 5,000 rows")
		}
	}
	return v, nil
}

// fresh finds a name for a column that is not used yet.
func fresh(cols []string, name string) string {
	n := name
	for i := 2; find(cols, n) >= 0; i++ {
		n = name + " " + strconv.Itoa(i)
	}
	return n
}

func clip(s string, n int) string {
	if r := []rune(s); len(r) > n {
		return string(r[:n-1]) + "…"
	}
	return s
}

// CSV writes a table. Cells that a spreadsheet would run as a formula get an apostrophe; pic names the picture files.
func (v *Value) CSV(pic func(string) string) []byte {
	var b bytes.Buffer
	b.WriteString("\ufeff")
	w := csv.NewWriter(&b)
	head := make([]string, len(v.Cols))
	for i, c := range v.Cols {
		head[i] = Safe(c)
	}
	_ = w.Write(head)
	for _, r := range v.Rows {
		rec := make([]string, len(r))
		for i, c := range r {
			if c.P != "" {
				rec[i] = pic(c.P)
			} else {
				rec[i] = Safe(c.T)
			}
		}
		_ = w.Write(rec)
	}
	w.Flush()
	return b.Bytes()
}

// Safe stops spreadsheet programs from running a text as a formula.
func Safe(s string) string {
	t := strings.TrimLeft(s, " \t\r\n\u00a0\ufeff\u3000")
	if t != "" && strings.ContainsRune("=+-@＝＋－＠", []rune(t)[0]) || s != "" && strings.ContainsRune("\t\r", rune(s[0])) {
		if _, err := strconv.ParseFloat(s, 64); err != nil {
			return "'" + s
		}
	}
	return s
}
