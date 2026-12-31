// Package app contains the product: sheets, results, versions, parts, forms, presentations and the money they may cost.
package app

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/imranbru99/ai-flow-alternative-source-code/internal/platform"
	"github.com/imranbru99/ai-flow-alternative-source-code/internal/sheet"
)

type (
	// Row is a database record.
	Row = platform.Row
	ctx = platform.Ctx
)

func userErr(f string, a ...any) error { return platform.UserError(fmt.Sprintf(f, a...)) }

// told turns an error of the pure packages into one that people may read.
func told(err error) error {
	if err == nil {
		return nil
	}
	s := upper(err.Error())
	if !strings.HasSuffix(s, ".") {
		s += "."
	}
	return platform.UserError(s)
}

func upper(s string) string {
	r := []rune(s)
	if len(r) == 0 {
		return s
	}
	return strings.ToUpper(string(r[:1])) + string(r[1:])
}

const schema = `
CREATE TABLE IF NOT EXISTS sheets(id INTEGER PRIMARY KEY AUTOINCREMENT, workspace_id INTEGER NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE, name TEXT NOT NULL, doc TEXT NOT NULL, rev INTEGER NOT NULL DEFAULT 0, ceiling INTEGER NOT NULL DEFAULT 0, cover TEXT NOT NULL DEFAULT '[]', status TEXT NOT NULL DEFAULT 'open' CHECK(status IN ('open','archived')), user_id INTEGER NOT NULL, created_at INTEGER NOT NULL, updated_at INTEGER NOT NULL);
CREATE INDEX IF NOT EXISTS ix_sheets ON sheets(workspace_id,updated_at);
CREATE TABLE IF NOT EXISTS edits(id INTEGER PRIMARY KEY AUTOINCREMENT, sheet_id INTEGER NOT NULL REFERENCES sheets(id) ON DELETE CASCADE, rev INTEGER NOT NULL, user_id INTEGER NOT NULL, say TEXT NOT NULL, ops TEXT NOT NULL, back TEXT NOT NULL, way TEXT NOT NULL DEFAULT 'edit' CHECK(way IN ('edit','undo','redo')), undoes INTEGER NOT NULL DEFAULT 0, undone INTEGER NOT NULL DEFAULT 0, created_at INTEGER NOT NULL, UNIQUE(sheet_id,rev));
CREATE TABLE IF NOT EXISTS stands(sheet_id INTEGER NOT NULL REFERENCES sheets(id) ON DELETE CASCADE, rev INTEGER NOT NULL, doc TEXT NOT NULL, PRIMARY KEY(sheet_id,rev)) WITHOUT ROWID;
CREATE TABLE IF NOT EXISTS marks(id INTEGER PRIMARY KEY AUTOINCREMENT, sheet_id INTEGER NOT NULL REFERENCES sheets(id) ON DELETE CASCADE, rev INTEGER NOT NULL, name TEXT NOT NULL, user_id INTEGER NOT NULL, created_at INTEGER NOT NULL);
CREATE TABLE IF NOT EXISTS assets(id INTEGER PRIMARY KEY AUTOINCREMENT, workspace_id INTEGER NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE, hash TEXT NOT NULL, type TEXT NOT NULL, w INTEGER NOT NULL, h INTEGER NOT NULL, bytes INTEGER NOT NULL, data BLOB NOT NULL, thumb BLOB NOT NULL, ttype TEXT NOT NULL, created_at INTEGER NOT NULL, UNIQUE(workspace_id,hash));
CREATE INDEX IF NOT EXISTS ix_assets_bytes ON assets(workspace_id,bytes);
CREATE TABLE IF NOT EXISTS asset_use(workspace_id INTEGER NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE, hash TEXT NOT NULL, kind TEXT NOT NULL, ref INTEGER NOT NULL, PRIMARY KEY(workspace_id,hash,kind,ref)) WITHOUT ROWID;
CREATE INDEX IF NOT EXISTS ix_asset_use ON asset_use(kind,ref);
CREATE TABLE IF NOT EXISTS results(id INTEGER PRIMARY KEY AUTOINCREMENT, workspace_id INTEGER NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE, sheet_id INTEGER NOT NULL REFERENCES sheets(id) ON DELETE CASCADE, scope TEXT NOT NULL, fp TEXT NOT NULL, path TEXT NOT NULL, take TEXT NOT NULL, row TEXT NOT NULL, kind TEXT NOT NULL, status TEXT NOT NULL CHECK(status IN ('done','bad')), value TEXT NOT NULL, say TEXT NOT NULL DEFAULT '', made TEXT NOT NULL, origin TEXT NOT NULL DEFAULT 'made' CHECK(origin IN ('made','file')), cost INTEGER NOT NULL DEFAULT 0, user_id INTEGER NOT NULL DEFAULT 0, created_at INTEGER NOT NULL);
CREATE UNIQUE INDEX IF NOT EXISTS ux_results ON results(scope,fp) WHERE origin='made';
CREATE INDEX IF NOT EXISTS ix_results ON results(sheet_id,path,id);
CREATE TABLE IF NOT EXISTS makings(id INTEGER PRIMARY KEY AUTOINCREMENT, workspace_id INTEGER NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE, sheet_id INTEGER NOT NULL REFERENCES sheets(id) ON DELETE CASCADE, fill_id INTEGER NOT NULL DEFAULT 0, scope TEXT NOT NULL, rev INTEGER NOT NULL, doc TEXT NOT NULL DEFAULT '', targets TEXT NOT NULL DEFAULT '[]', ceiling INTEGER NOT NULL, status TEXT NOT NULL CHECK(status IN ('running','stopping','done','stopped','failed')), say TEXT NOT NULL DEFAULT '', user_id INTEGER NOT NULL DEFAULT 0, created_at INTEGER NOT NULL, ended_at INTEGER NOT NULL DEFAULT 0);
CREATE INDEX IF NOT EXISTS ix_makings ON makings(workspace_id,id);
CREATE INDEX IF NOT EXISTS ix_makings_status ON makings(status);
CREATE TABLE IF NOT EXISTS jobs(id INTEGER PRIMARY KEY AUTOINCREMENT, workspace_id INTEGER NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE, sheet_id INTEGER NOT NULL REFERENCES sheets(id) ON DELETE CASCADE, making_id INTEGER NOT NULL REFERENCES makings(id) ON DELETE CASCADE, form_id INTEGER NOT NULL DEFAULT 0, scope TEXT NOT NULL, fp TEXT NOT NULL, path TEXT NOT NULL, take TEXT NOT NULL, row TEXT NOT NULL, n INTEGER NOT NULL DEFAULT 0, title TEXT NOT NULL, conn_id INTEGER NOT NULL, conn TEXT NOT NULL, model TEXT NOT NULL, status TEXT NOT NULL CHECK(status IN ('sent','done','failed','doubt','dropped')), bound INTEGER NOT NULL, cost INTEGER NOT NULL DEFAULT 0, say TEXT NOT NULL DEFAULT '', result_id INTEGER NOT NULL DEFAULT 0, month TEXT NOT NULL, created_at INTEGER NOT NULL, ended_at INTEGER NOT NULL DEFAULT 0);
CREATE UNIQUE INDEX IF NOT EXISTS ux_jobs_out ON jobs(scope,fp) WHERE status IN ('sent','doubt');
CREATE INDEX IF NOT EXISTS ix_jobs ON jobs(making_id,id);
CREATE INDEX IF NOT EXISTS ix_jobs_scope ON jobs(scope,fp,id);
CREATE INDEX IF NOT EXISTS ix_jobs_month ON jobs(workspace_id,month);
CREATE TABLE IF NOT EXISTS comments(id INTEGER PRIMARY KEY AUTOINCREMENT, workspace_id INTEGER NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE, sheet_id INTEGER NOT NULL REFERENCES sheets(id) ON DELETE CASCADE, node TEXT NOT NULL, title TEXT NOT NULL, user_id INTEGER NOT NULL, body TEXT NOT NULL, status TEXT NOT NULL DEFAULT 'open' CHECK(status IN ('open','done')), created_at INTEGER NOT NULL);
CREATE INDEX IF NOT EXISTS ix_comments ON comments(sheet_id,node);
CREATE TABLE IF NOT EXISTS parts(id INTEGER PRIMARY KEY AUTOINCREMENT, workspace_id INTEGER NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE, name TEXT NOT NULL, help TEXT NOT NULL DEFAULT '', n INTEGER NOT NULL DEFAULT 1, user_id INTEGER NOT NULL, created_at INTEGER NOT NULL, updated_at INTEGER NOT NULL);
CREATE TABLE IF NOT EXISTS part_versions(id INTEGER PRIMARY KEY AUTOINCREMENT, part_id INTEGER NOT NULL REFERENCES parts(id) ON DELETE CASCADE, n INTEGER NOT NULL, doc TEXT NOT NULL, fields TEXT NOT NULL, out TEXT NOT NULL, user_id INTEGER NOT NULL, created_at INTEGER NOT NULL, UNIQUE(part_id,n));
CREATE TABLE IF NOT EXISTS forms(id INTEGER PRIMARY KEY AUTOINCREMENT, workspace_id INTEGER NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE, sheet_id INTEGER NOT NULL REFERENCES sheets(id) ON DELETE CASCADE, name TEXT NOT NULL, intro TEXT NOT NULL DEFAULT '', token TEXT NOT NULL UNIQUE, rev INTEGER NOT NULL, doc TEXT NOT NULL, fields TEXT NOT NULL, outs TEXT NOT NULL, day_most INTEGER NOT NULL, ceiling INTEGER NOT NULL DEFAULT 0, keep_days INTEGER NOT NULL DEFAULT 30, status TEXT NOT NULL DEFAULT 'on' CHECK(status IN ('on','off')), user_id INTEGER NOT NULL, created_at INTEGER NOT NULL, updated_at INTEGER NOT NULL);
CREATE TABLE IF NOT EXISTS fills(id INTEGER PRIMARY KEY AUTOINCREMENT, workspace_id INTEGER NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE, form_id INTEGER NOT NULL REFERENCES forms(id) ON DELETE CASCADE, token TEXT NOT NULL UNIQUE, vals TEXT NOT NULL, status TEXT NOT NULL CHECK(status IN ('running','done','failed')), say TEXT NOT NULL DEFAULT '', outs TEXT NOT NULL DEFAULT '[]', created_at INTEGER NOT NULL, ended_at INTEGER NOT NULL DEFAULT 0);
CREATE INDEX IF NOT EXISTS ix_fills ON fills(form_id,created_at);
CREATE TABLE IF NOT EXISTS shares(id INTEGER PRIMARY KEY AUTOINCREMENT, workspace_id INTEGER NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE, sheet_id INTEGER NOT NULL REFERENCES sheets(id) ON DELETE CASCADE, name TEXT NOT NULL, token TEXT NOT NULL UNIQUE, rev INTEGER NOT NULL, pages TEXT NOT NULL, status TEXT NOT NULL DEFAULT 'on' CHECK(status IN ('on','off')), user_id INTEGER NOT NULL, created_at INTEGER NOT NULL);
CREATE TABLE IF NOT EXISTS uploads(id INTEGER PRIMARY KEY AUTOINCREMENT, workspace_id INTEGER NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE, user_id INTEGER NOT NULL, token TEXT NOT NULL UNIQUE, name TEXT NOT NULL, bits INTEGER NOT NULL DEFAULT 0, bytes INTEGER NOT NULL DEFAULT 0, created_at INTEGER NOT NULL);
CREATE TABLE IF NOT EXISTS upload_bits(upload_id INTEGER NOT NULL REFERENCES uploads(id) ON DELETE CASCADE, n INTEGER NOT NULL, data BLOB NOT NULL, PRIMARY KEY(upload_id,n));
CREATE TABLE IF NOT EXISTS desks(workspace_id INTEGER PRIMARY KEY REFERENCES workspaces(id) ON DELETE CASCADE, ceiling INTEGER NOT NULL);
`

type service struct {
	a     *platform.App
	bg    context.Context
	mu    sync.Mutex
	known map[string]*index    // results by scope
	gens  map[string]int64     // goes up with every change of a scope or of the things a workspace shares
	views map[int64]*seen      // the last worked out state of a sheet
	busy  map[string]bool      // exact work in progress
	again map[string]bool      // and wanted once more
	stuck map[int64]string     // why exact work of a sheet does not go on
	wait  map[string]chan bool // closed when a scope changes
	locks map[int64]*sync.Mutex
	hands chan bool // exact work at the same time
	out   chan bool // model requests at the same time
	moved map[string]time.Time
}

type seen struct {
	rev, gen int64
	sig      string
	view     *sheet.View
	doc      *sheet.Doc
}

func newService(bg context.Context, a *platform.App) *service {
	return &service{a: a, bg: bg, known: map[string]*index{}, gens: map[string]int64{}, views: map[int64]*seen{}, busy: map[string]bool{}, again: map[string]bool{}, stuck: map[int64]string{}, wait: map[string]chan bool{}, locks: map[int64]*sync.Mutex{}, hands: make(chan bool, 3), out: make(chan bool, 12), moved: map[string]time.Time{}}
}

// store offers the helpers of the database inside a transaction.
type store struct{ tx *sql.Tx }

func (s store) All(q string, args ...any) ([]Row, error) {
	rows, err := s.tx.Query(q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	cols, err := rows.Columns()
	if err != nil {
		return nil, err
	}
	out := []Row{}
	for rows.Next() {
		vals, ptrs := make([]any, len(cols)), make([]any, len(cols))
		for i := range vals {
			ptrs[i] = &vals[i]
		}
		if err := rows.Scan(ptrs...); err != nil {
			return nil, err
		}
		r := Row{}
		for i, c := range cols {
			if b, ok := vals[i].([]byte); ok {
				r[c] = string(b)
			} else {
				r[c] = vals[i]
			}
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

func (s store) One(q string, args ...any) (Row, error) {
	rs, err := s.All(q, args...)
	if err != nil || len(rs) == 0 {
		return nil, err
	}
	return rs[0], nil
}

func (s store) Int(q string, args ...any) int64 {
	var n sql.NullInt64
	if s.tx.QueryRow(q, args...).Scan(&n) != nil {
		return 0
	}
	return n.Int64
}

func (s store) Run(q string, args ...any) error { _, err := s.tx.Exec(q, args...); return err }

func (s store) Changed(q string, args ...any) (int64, error) {
	r, err := s.tx.Exec(q, args...)
	if err != nil {
		return 0, err
	}
	return r.RowsAffected()
}

func (s store) Insert(table string, r Row) (int64, error) {
	cols, marks, args := []string{}, []string{}, []any{}
	for k, v := range r {
		cols, marks, args = append(cols, k), append(marks, "?"), append(args, v)
	}
	res, err := s.tx.Exec("INSERT INTO "+table+"("+strings.Join(cols, ",")+") VALUES("+strings.Join(marks, ",")+")", args...)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

// act is one change: everything in it happens or nothing.
type act struct {
	store
	s     *service
	ws    int64
	uid   int64
	after []func()
}

func (x *act) later(fn func()) { x.after = append(x.after, fn) }

// change is the only way to alter the data of the product.
func (s *service) change(ws, uid int64, fn func(*act) error) error {
	t, err := s.a.DB.Begin()
	if err != nil {
		return err
	}
	defer func() { _ = t.Rollback() }()
	x := &act{store: store{t}, s: s, ws: ws, uid: uid}
	if err := fn(x); err != nil {
		return err
	}
	if err := t.Commit(); err != nil {
		return err
	}
	for _, f := range x.after {
		f()
	}
	return nil
}

func (s *service) do(c *ctx, fn func(*act) error) error { return s.change(c.WSID(), c.UID(), fn) }

func (x *act) load(table string, id int64) (Row, error) {
	r, err := x.One("SELECT * FROM "+table+" WHERE id=? AND workspace_id=?", id, x.ws)
	if err == nil && r == nil {
		err = platform.ErrNotFound
	}
	return r, err
}

// spend counts against the plan inside of the change, so that a burst cannot pass the limit and a failed change costs nothing.
func (x *act) spend(metric string) error {
	w, err := x.One("SELECT * FROM workspaces WHERE id=?", x.ws)
	if err != nil {
		return err
	}
	if w.S("status") != "active" {
		return userErr("This workspace is suspended.")
	}
	month := monthNow()
	if lim, ok := x.s.a.PlanOf(w).Limits[metric]; ok && lim >= 0 && x.Int("SELECT n FROM usage WHERE workspace_id=? AND metric=? AND month=?", x.ws, metric, month) >= lim {
		return userErr("Your plan includes %s %s per month and they are used up.", platform.Big(lim), x.s.a.Brand.Metrics[metric])
	}
	return x.Run("INSERT INTO usage(workspace_id,metric,month,n) VALUES(?,?,?,1) ON CONFLICT(workspace_id,metric,month) DO UPDATE SET n=n+1", x.ws, metric, month)
}

// room checks the plan before one more record is added.
func (x *act) room(table, limit string) error {
	w, err := x.One("SELECT * FROM workspaces WHERE id=?", x.ws)
	if err != nil {
		return err
	}
	if lim, ok := x.s.a.PlanOf(w).Limits[limit]; ok && lim >= 0 && x.Int("SELECT COUNT(*) FROM "+table+" WHERE workspace_id=?", x.ws) >= lim {
		return userErr("Your plan includes %d %s. Upgrade to add more.", lim, limit)
	}
	return nil
}

func monthNow() string { return time.Now().UTC().Format("2006-01") }
