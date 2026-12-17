// Package transfer delivers finalized FileScan inventories over HTTP.
package transfer

import (
	"bytes"
	"context"
	"crypto/subtle"
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"sync"
	"time"

	"github.com/se0wtf/filescan/internal/catalog"
	"github.com/se0wtf/filescan/internal/config"
	"golang.org/x/sys/unix"
)

const chunkSize = 1 << 20
const endpoint = "/api/v1/uploads"

type descriptor struct {
	ID     string `json:"scan_id"`
	Size   int64  `json:"size"`
	Digest string `json:"sha256"`
}

type response struct {
	descriptor
	Offset   int64  `json:"offset"`
	Accepted string `json:"accepted_at,omitempty"`
}

type receiver struct {
	store  *catalog.Store
	config config.Config
	auth   []byte
	mu     sync.Mutex
}

func Register(mux *http.ServeMux, store *catalog.Store, c config.Config) error {
	token, err := os.ReadFile(c.Database + ".token")
	if err != nil {
		return err
	}
	if len(bytes.TrimSpace(token)) < 32 {
		return errors.New("invalid ingest credential")
	}
	r := &receiver{store: store, config: c, auth: append([]byte("Bearer "), bytes.TrimSpace(token)...)}
	for _, pattern := range []string{"POST " + endpoint, "GET " + endpoint + "/{id}", "PATCH " + endpoint + "/{id}", "POST " + endpoint + "/{id}/complete"} {
		mux.Handle(pattern, r)
	}
	return nil
}

func (r *receiver) ServeHTTP(w http.ResponseWriter, req *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	if subtle.ConstantTimeCompare([]byte(req.Header.Get("Authorization")), r.auth) != 1 {
		http.Error(w, "authentication required", http.StatusUnauthorized)
		return
	}
	if !r.mu.TryLock() {
		http.Error(w, "ingestion busy", http.StatusServiceUnavailable)
		return
	}
	defer r.mu.Unlock()
	ctx, cancel := context.WithTimeout(req.Context(), 30*time.Minute)
	defer cancel()
	if req.Method == "POST" && req.PathValue("id") != "" {
		// Final validation can take longer than the ordinary server write deadline.
		_ = http.NewResponseController(w).SetWriteDeadline(time.Now().Add(31 * time.Minute))
	}
	result, err := r.receive(ctx, req)
	if err != nil {
		code := http.StatusInternalServerError
		switch {
		case errors.Is(err, catalog.ErrConflict):
			code = http.StatusConflict
		case errors.Is(err, catalog.ErrInventory):
			code = http.StatusBadRequest
		case errors.Is(err, sql.ErrNoRows):
			code = http.StatusNotFound
		}
		http.Error(w, http.StatusText(code), code)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(result)
}

func (r *receiver) receive(ctx context.Context, req *http.Request) (response, error) {
	var d catalog.Delivery
	var err error
	id := req.PathValue("id")
	if id == "" {
		var desc descriptor
		data, e := io.ReadAll(io.LimitReader(req.Body, 4097))
		dec := json.NewDecoder(bytes.NewReader(data))
		dec.DisallowUnknownFields()
		if e != nil || len(data) > 4096 || dec.Decode(&desc) != nil || dec.Decode(new(any)) != io.EOF {
			return response{}, catalog.ErrInventory
		}
		d, err = r.store.BeginDelivery(ctx, catalog.Delivery{ID: desc.ID, Digest: desc.Digest, Size: desc.Size})
	} else {
		d, err = r.store.Incoming(ctx, id)
	}
	if err != nil {
		return response{}, err
	}
	res := response{descriptor: descriptor{d.ID, d.Size, d.Digest}, Accepted: d.Accepted}
	if d.Accepted != "" {
		res.Offset = d.Size
		return res, nil
	}
	file := filepath.Join(r.config.Database+".uploads", d.ID+".part")
	if err = r.store.ProtectOutput(file, r.config.Roots); err != nil {
		return res, err
	}
	f, err := os.OpenFile(file, os.O_CREATE|os.O_RDWR|unix.O_NOFOLLOW, 0600)
	if err != nil {
		return res, err
	}
	defer f.Close()
	if err = unix.Flock(int(f.Fd()), unix.LOCK_EX|unix.LOCK_NB); err != nil {
		return res, err
	}
	size, err := f.Seek(0, io.SeekEnd)
	if err != nil {
		return res, err
	}
	res.Offset = size
	if id == "" || req.Method == http.MethodGet {
		return res, nil
	}
	if req.Method == http.MethodPatch {
		offset, e := strconv.ParseInt(req.Header.Get("Upload-Offset"), 10, 64)
		if e != nil || offset != size {
			return res, catalog.ErrConflict
		}
		data, e := io.ReadAll(io.LimitReader(req.Body, chunkSize+1))
		if e != nil || len(data) == 0 || len(data) > chunkSize || size+int64(len(data)) > d.Size {
			return res, catalog.ErrInventory
		}
		if _, err = f.Write(data); err != nil {
			return res, err
		}
		res.Offset += int64(len(data))
		return res, f.Sync()
	}
	if size != d.Size {
		return res, catalog.ErrConflict
	}
	if _, err = f.Seek(0, io.SeekStart); err != nil {
		return res, err
	}
	digest, err := catalog.FileDigest(ctx, f)
	if err != nil {
		return res, err
	}
	if digest != d.Digest {
		if err = f.Truncate(0); err != nil {
			return res, err
		}
		return res, catalog.ErrInventory
	}
	stored, err := r.store.Retention(ctx)
	if err != nil {
		return res, err
	}
	receipt, err := r.store.Import(ctx, file, d, r.config.Retention(stored).Value)
	if errors.Is(err, catalog.ErrInventory) && ctx.Err() == nil {
		if e := os.Remove(file); e != nil {
			return res, e
		}
		if e := r.store.RejectDelivery(ctx, d); e != nil {
			return res, e
		}
	}
	if err != nil {
		return res, err
	}
	res.Accepted = receipt.Accepted
	os.Remove(file)
	return res, nil
}
