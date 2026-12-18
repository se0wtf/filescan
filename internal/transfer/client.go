package transfer

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/se0wtf/filescan/internal/catalog"
	"github.com/se0wtf/filescan/internal/config"
	"golang.org/x/sys/unix"
)

type Connection struct{ URL, Token string }

func (c Connection) valid() bool {
	u, err := url.Parse(c.URL)
	return err == nil && (u.Scheme == "http" || u.Scheme == "https") && u.Hostname() != "" && u.User == nil && u.RawQuery == "" && u.Fragment == "" &&
		len(c.Token) > 0 && len(c.Token) <= 4096 && !strings.ContainsAny(c.Token, " \t\r\n")
}

func Save(store *catalog.Store, c config.Config, server, token string) error {
	conn := Connection{strings.TrimRight(server, "/"), token}
	if !conn.valid() || c.Database == c.Connection {
		return errors.New("invalid server URL or ingest token")
	}
	if err := store.ProtectOutput(c.Connection, c.Roots); err != nil {
		return err
	}
	f, err := os.CreateTemp(filepath.Dir(c.Connection), ".connection-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	err = json.NewEncoder(f).Encode(conn)
	if err = errors.Join(err, f.Sync(), f.Close()); err != nil {
		return err
	}
	return os.Rename(f.Name(), c.Connection)
}

func Load(path string) (Connection, error) {
	var c Connection
	f, err := os.OpenFile(path, os.O_RDONLY|unix.O_NOFOLLOW|unix.O_NONBLOCK, 0)
	if err != nil {
		return c, err
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil || !st.Mode().IsRegular() || st.Mode().Perm()&0077 != 0 || st.Size() > 16384 || json.NewDecoder(f).Decode(&c) != nil || !c.valid() {
		return Connection{}, errors.New("invalid or insecure saved connection")
	}
	return c, nil
}

var client = &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}

func (c Connection) request(ctx context.Context, method, suffix string, offset int64, body []byte, desc descriptor) (response, error) {
	var res response
	timeout := 45 * time.Second
	if strings.HasSuffix(suffix, "/complete") {
		timeout = 31 * time.Minute
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, method, c.URL+endpoint+suffix, bytes.NewReader(body))
	if err != nil {
		return res, errors.New("invalid request")
	}
	req.Header.Set("Authorization", "Bearer "+c.Token)
	if method == "PATCH" {
		req.Header.Set("Upload-Offset", strconv.FormatInt(offset, 10))
		req.Header.Set("Content-Type", "application/octet-stream")
	} else {
		req.Header.Set("Content-Type", "application/json")
	}
	reply, err := client.Do(req)
	if err != nil {
		return res, errors.New("server unreachable or transfer interrupted")
	}
	defer reply.Body.Close()
	if reply.StatusCode != 200 {
		return res, fmt.Errorf("server returned HTTP %d", reply.StatusCode)
	}
	if json.NewDecoder(io.LimitReader(reply.Body, 4096)).Decode(&res) != nil || res.descriptor != desc || res.Offset < 0 || res.Offset > desc.Size {
		return res, errors.New("invalid upload response")
	}
	return res, nil
}

func (c Connection) Send(ctx context.Context, d *catalog.Delivery, progress func(offset, rate int64)) (string, error) {
	f, err := catalog.OpenInventory(ctx, d)
	if err != nil {
		return "", err
	}
	defer f.Close()
	desc := descriptor{d.ID, d.Size, d.Digest}
	body, err := json.Marshal(desc)
	if err != nil {
		return "", err
	}
	res, err := c.request(ctx, "POST", "", 0, body, desc)
	if err != nil {
		return "", err
	}
	start, last := time.Now(), time.Now()
	base := res.Offset
	buf := make([]byte, chunkSize)
	for res.Offset < d.Size {
		offset := res.Offset
		chunk := buf[:min(int64(len(buf)), d.Size-offset)]
		if _, err = f.ReadAt(chunk, offset); err != nil {
			return "", err
		}
		res, err = c.request(ctx, "PATCH", "/"+d.ID, offset, chunk, desc)
		if err != nil {
			return "", err
		}
		if res.Offset != offset+int64(len(chunk)) {
			return "", errors.New("invalid acknowledged offset")
		}
		if time.Since(last) >= time.Second && res.Offset < d.Size {
			last = time.Now()
			progress(res.Offset, int64(float64(res.Offset-base)/last.Sub(start).Seconds()))
		}
	}
	if res.Accepted == "" {
		res, err = c.request(ctx, "POST", "/"+d.ID+"/complete", 0, nil, desc)
		if err != nil {
			return "", err
		}
	}
	if _, err = time.Parse(time.RFC3339Nano, res.Accepted); err != nil || res.Offset != d.Size {
		return "", errors.New("invalid receipt")
	}
	return res.Accepted, nil
}
