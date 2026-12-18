package config

import (
	"errors"
	"net"
	"net/url"
	"regexp"
	"strings"
)

// Only variable names live in the TOML file. Credentials are resolved by
// the server at scan time, never when running a filesystem CLI command.
type S3Connection struct {
	SinglePartETagMD5 bool   `toml:"singlepart_etag_md5"`
	Endpoint          string `toml:"endpoint"`
	Region            string `toml:"region"`
	AccessKeyEnv      string `toml:"access_key_env"`
	SecretKeyEnv      string `toml:"secret_key_env"`
	SessionTokenEnv   string `toml:"session_token_env"`
}

var identifier = regexp.MustCompile("^[A-Za-z_][A-Za-z0-9_]*$")
var connectionName = regexp.MustCompile("^[A-Za-z0-9][A-Za-z0-9._-]*$")

func validateS3(connections map[string]S3Connection) error {
	invalid := errors.New("invalid S3 connection configuration")
	for name, c := range connections {
		if !connectionName.MatchString(name) || !connectionName.MatchString(c.Region) ||
			!identifier.MatchString(c.AccessKeyEnv) || !identifier.MatchString(c.SecretKeyEnv) ||
			c.SessionTokenEnv != "" && !identifier.MatchString(c.SessionTokenEnv) {
			return invalid
		}
		u, err := url.Parse(c.Endpoint)
		if err != nil || u.Hostname() == "" || u.User != nil || u.Path != "" && u.Path != "/" ||
			u.RawQuery != "" || u.ForceQuery || u.Fragment != "" {
			return invalid
		}
		if u.Scheme != "https" && !(u.Scheme == "http" && net.ParseIP(u.Hostname()).IsLoopback()) {
			return invalid
		}
		host := strings.ToLower(strings.TrimSuffix(u.Hostname(), "."))
		port := u.Port()
		if port != "" && !(port == "443" && u.Scheme == "https" || port == "80" && u.Scheme == "http") {
			host = net.JoinHostPort(host, port)
		} else if strings.Contains(host, ":") {
			host = "[" + host + "]"
		}
		c.Endpoint = u.Scheme + "://" + host
		connections[name] = c
	}
	return nil
}
