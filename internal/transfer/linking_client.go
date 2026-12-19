package transfer

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"time"

	"github.com/se0wtf/filescan/internal/library"
)

// RemoteLibrary is a library visible through authenticated discovery.
type RemoteLibrary struct {
	ID           string     `json:"id"`
	Name         string     `json:"name"`
	Kind         string     `json:"kind"`
	LastScanDate *time.Time `json:"last_scan_date,omitempty"`
}

// RemoteScope is the reviewable scope of a remote library.
type RemoteScope struct {
	SnapshotID    string   `json:"snapshot_id"`
	Exclusions    []string `json:"exclusions"`
	IncludeHidden bool     `json:"include_hidden"`
	Captured      string   `json:"captured_at"`
}

// ListRemote fetches bounded pages of eligible remote libraries.
func (c Connection) ListRemote(ctx context.Context, limit, offset int) ([]RemoteLibrary, error) {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	url := fmt.Sprintf("%s/api/v1/uploads/libraries?limit=%d&offset=%d", c.URL, limit, offset)
	req, err := http.NewRequestWithContext(ctx, "GET", url, nil)
	if err != nil {
		return nil, errors.New("invalid request")
	}
	req.Header.Set("Authorization", "Bearer "+c.Token)
	reply, err := client.Do(req)
	if err != nil {
		return nil, errors.New("server unreachable")
	}
	defer reply.Body.Close()
	if reply.StatusCode == http.StatusUnauthorized {
		return nil, errors.New("invalid or expired ingest token")
	}
	if reply.StatusCode != 200 {
		return nil, fmt.Errorf("server returned HTTP %d", reply.StatusCode)
	}
	var result struct {
		Libraries []RemoteLibrary `json:"libraries"`
	}
	if json.NewDecoder(io.LimitReader(reply.Body, 1<<20)).Decode(&result) != nil {
		return nil, errors.New("invalid server response")
	}
	return result.Libraries, nil
}

// GetRemoteScope fetches the latest completed snapshot's scope for a library.
func (c Connection) GetRemoteScope(ctx context.Context, id string) (RemoteScope, error) {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	url := fmt.Sprintf("%s/api/v1/uploads/libraries/%s/scope", c.URL, id)
	req, err := http.NewRequestWithContext(ctx, "GET", url, nil)
	if err != nil {
		return RemoteScope{}, errors.New("invalid request")
	}
	req.Header.Set("Authorization", "Bearer "+c.Token)
	reply, err := client.Do(req)
	if err != nil {
		return RemoteScope{}, errors.New("server unreachable")
	}
	defer reply.Body.Close()
	if reply.StatusCode == http.StatusUnauthorized {
		return RemoteScope{}, errors.New("invalid or expired ingest token")
	}
	if reply.StatusCode == http.StatusNotFound {
		return RemoteScope{}, errors.New("library not found or not eligible")
	}
	if reply.StatusCode != 200 {
		return RemoteScope{}, fmt.Errorf("server returned HTTP %d", reply.StatusCode)
	}
	var result RemoteScope
	if json.NewDecoder(io.LimitReader(reply.Body, 1<<20)).Decode(&result) != nil {
		return RemoteScope{}, errors.New("invalid server response")
	}
	return result, nil
}

// AuthorizeRemoteRoot confirms a local root identity with the remote library.
func (c Connection) AuthorizeRemoteRoot(ctx context.Context, id string, root library.Root, kind, reviewedSnapshot string) error {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	url := fmt.Sprintf("%s/api/v1/uploads/libraries/%s/links", c.URL, id)
	body, err := json.Marshal(map[string]any{
		"snapshot_id": reviewedSnapshot,
		"kind":        kind,
		"root":        root,
	})
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, "POST", url, bytes.NewReader(body))
	if err != nil {
		return errors.New("invalid request")
	}
	req.Header.Set("Authorization", "Bearer "+c.Token)
	req.Header.Set("Content-Type", "application/json")
	reply, err := client.Do(req)
	if err != nil {
		return errors.New("server unreachable")
	}
	defer reply.Body.Close()
	if reply.StatusCode == http.StatusUnauthorized {
		return errors.New("invalid or expired ingest token")
	}
	if reply.StatusCode == http.StatusConflict {
		return errors.New("library scope changed during review; refresh and reconfirm")
	}
	if reply.StatusCode != 200 {
		return fmt.Errorf("server returned HTTP %d", reply.StatusCode)
	}
	return nil
}
