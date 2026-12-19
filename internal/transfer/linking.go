package transfer

import (
	"bytes"
	"crypto/subtle"
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"strconv"

	"github.com/se0wtf/filescan/internal/catalog"
	"github.com/se0wtf/filescan/internal/config"
	"github.com/se0wtf/filescan/internal/library"
)

// linkingReceiver handles authenticated library discovery and root
// authorization under the existing ingest credential. No source paths,
// file listings, digests or credentials are exposed through these routes.
type linkingReceiver struct {
	store *catalog.Store
	auth  []byte
}

// RegisterLinking adds the discovery, scope and linking routes to the mux.
func RegisterLinking(mux *http.ServeMux, store *catalog.Store, c config.Config) error {
	token, err := os.ReadFile(c.Database + ".token")
	if err != nil {
		return err
	}
	if len(bytes.TrimSpace(token)) < 32 {
		return errors.New("invalid ingest credential")
	}
	r := &linkingReceiver{store: store, auth: append([]byte("Bearer "), bytes.TrimSpace(token)...)}
	for _, pattern := range []string{
		"GET /api/v1/uploads/libraries",
		"GET /api/v1/uploads/libraries/{id}/scope",
		"POST /api/v1/uploads/libraries/{id}/links",
	} {
		mux.Handle(pattern, r)
	}
	return nil
}

func (r *linkingReceiver) ServeHTTP(w http.ResponseWriter, req *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	if subtle.ConstantTimeCompare([]byte(req.Header.Get("Authorization")), r.auth) != 1 {
		http.Error(w, "authentication required", http.StatusUnauthorized)
		return
	}
	switch req.Pattern {
	case "GET /api/v1/uploads/libraries":
		r.listLibraries(w, req)
	case "GET /api/v1/uploads/libraries/{id}/scope":
		r.getScope(w, req)
	case "POST /api/v1/uploads/libraries/{id}/links":
		r.authorizeRoot(w, req)
	default:
		http.Error(w, "not found", http.StatusNotFound)
	}
}

func (r *linkingReceiver) listLibraries(w http.ResponseWriter, req *http.Request) {
	limit, _ := strconv.Atoi(req.URL.Query().Get("limit"))
	offset, _ := strconv.Atoi(req.URL.Query().Get("offset"))
	libraries, err := r.store.ListEligibleLibraries(req.Context(), limit, offset)
	if err != nil {
		http.Error(w, "catalog unavailable", http.StatusServiceUnavailable)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]any{"libraries": libraries})
}

func (r *linkingReceiver) getScope(w http.ResponseWriter, req *http.Request) {
	id := req.PathValue("id")
	scope, err := r.store.GetLibraryScope(req.Context(), id)
	if errors.Is(err, sql.ErrNoRows) {
		http.Error(w, "not found", http.StatusNotFound)
		return
	}
	if err != nil {
		http.Error(w, "catalog unavailable", http.StatusServiceUnavailable)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(scope)
}

func (r *linkingReceiver) authorizeRoot(w http.ResponseWriter, req *http.Request) {
	id := req.PathValue("id")
	data, err := io.ReadAll(io.LimitReader(req.Body, 4097))
	if err != nil || len(data) > 4096 {
		http.Error(w, "invalid request", http.StatusBadRequest)
		return
	}
	var body struct {
		SnapshotID string       `json:"snapshot_id"`
		Kind       string       `json:"kind"`
		Root       library.Root `json:"root"`
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if dec.Decode(&body) != nil || dec.Decode(new(any)) != io.EOF {
		http.Error(w, "invalid request", http.StatusBadRequest)
		return
	}
	if body.SnapshotID == "" || body.Kind == "" || body.Root.FS == "" || body.Root.Relative == "" || body.Root.Inode == 0 {
		http.Error(w, "invalid request", http.StatusBadRequest)
		return
	}
	err = r.store.AuthorizeRoot(req.Context(), id, body.Root, body.Kind, body.SnapshotID)
	if err != nil {
		if errors.Is(err, catalog.ErrConflict) {
			http.Error(w, "conflict", http.StatusConflict)
			return
		}
		http.Error(w, "cannot authorize root", http.StatusBadRequest)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]any{"status": "authorized"})
}
