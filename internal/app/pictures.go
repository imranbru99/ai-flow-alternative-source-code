package app

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"image"
	"net/http"
	"strconv"
	"sync"

	"github.com/imranbru99/ai-flow-alternative-source-code/internal/pic"
	"github.com/imranbru99/ai-flow-alternative-source-code/internal/platform"
)

var errFull = errors.New("the storage of your plan is full")

// keep stores a picture for a workspace. The same picture is stored once.
func (x *act) keep(k *pic.Kept, kind string, ref int64) (string, error) {
	h := sha256.Sum256(k.Data)
	hash := hex.EncodeToString(h[:16])
	if x.Int("SELECT COUNT(*) FROM assets WHERE workspace_id=? AND hash=?", x.ws, hash) == 0 {
		w, err := x.One("SELECT * FROM workspaces WHERE id=?", x.ws)
		if err != nil {
			return "", err
		}
		size := int64(len(k.Data) + len(k.Thumb))
		if lim, ok := x.s.a.PlanOf(w).Limits["storage"]; ok && lim >= 0 && x.Int("SELECT SUM(bytes) FROM assets WHERE workspace_id=?", x.ws)+size > lim<<20 {
			return "", errFull
		}
		if _, err := x.Insert("assets", Row{"workspace_id": x.ws, "hash": hash, "type": k.Type, "w": k.W, "h": k.H, "bytes": size, "data": k.Data, "thumb": k.Thumb, "ttype": k.ThumbType, "created_at": platform.Now()}); err != nil {
			return "", err
		}
	}
	return hash, x.use(hash, kind, ref)
}

// purge removes pictures that no sheet, form, part or presentation needs any more.
func (s *service) purge() {
	_, _ = s.a.DB.Run("DELETE FROM assets WHERE created_at<? AND NOT EXISTS(SELECT 1 FROM asset_use u WHERE u.workspace_id=assets.workspace_id AND u.hash=assets.hash)", platform.Now()-3600)
	_, _ = s.a.DB.Run("DELETE FROM uploads WHERE created_at<?", platform.Now()-86400)
}

// opened keeps the last decoded pictures, because many rows often use the same ground.
type opened struct {
	mu   sync.Mutex
	keys []string
	ims  []*image.NRGBA
}

var ready opened

func (s *service) picture(ws int64, hash string) (*image.NRGBA, error) {
	key := strconv.FormatInt(ws, 10) + "/" + hash
	ready.mu.Lock()
	for i, k := range ready.keys {
		if k == key {
			im := ready.ims[i]
			ready.mu.Unlock()
			return im, nil
		}
	}
	ready.mu.Unlock()
	data, _, err := s.data(ws, hash, false)
	if err != nil {
		return nil, err
	}
	im, err := pic.Decode(data)
	if err != nil {
		return nil, err
	}
	if im.Rect.Dx()*im.Rect.Dy() <= 4_000_000 {
		ready.mu.Lock()
		if ready.keys, ready.ims = append(ready.keys, key), append(ready.ims, im); len(ready.keys) > 5 {
			ready.keys, ready.ims = ready.keys[1:], append([]*image.NRGBA(nil), ready.ims[1:]...)
		}
		ready.mu.Unlock()
	}
	return im, nil
}

// data reads the stored bytes of a picture.
func (s *service) data(ws int64, hash string, small bool) (b []byte, kind string, err error) {
	q := "SELECT data,type FROM assets WHERE workspace_id=? AND hash=?"
	if small {
		q = "SELECT thumb,ttype FROM assets WHERE workspace_id=? AND hash=?"
	}
	if s.a.DB.QueryRow(q, ws, hash).Scan(&b, &kind) != nil {
		return nil, "", errors.New("the picture is not here any more")
	}
	return b, kind, nil
}

// send answers with a picture. The type is always one of two that cannot contain programs.
func (s *service) send(c *ctx, ws int64, hash, name string) error {
	b, kind, err := s.data(ws, hash, c.F("small") != "")
	if err != nil {
		return platform.ErrNotFound
	}
	h := c.W.Header()
	h.Set("Content-Type", kind)
	h.Set("Content-Security-Policy", "default-src 'none'; sandbox")
	h.Set("Cache-Control", "private, max-age=86400, immutable")
	h.Set("Content-Length", strconv.Itoa(len(b)))
	if c.F("save") != "" {
		h.Set("Content-Disposition", `attachment; filename="`+name+If(kind == "image/png", ".png", ".jpg")+`"`)
	}
	c.W.WriteHeader(http.StatusOK)
	if c.R.Method != "HEAD" {
		_, _ = c.W.Write(b)
	}
	return nil
}
