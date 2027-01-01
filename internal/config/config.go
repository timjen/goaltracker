// Package config reads and validates the GOALTRACKER_* environment variables.
package config

import (
	"fmt"
	"net"
	"regexp"
	"strconv"
	"strings"
)

// Config is the validated runtime configuration.
type Config struct {
	// Host is the public host name, e.g. gt.tim.j6n.eu. Empty means local use on a laptop.
	Host string
	// Port is the TCP port the HTTP listener binds to inside the container.
	Port int
	// Version is set at build time from the Git tag, "dev" for local builds.
	Version string
	// DBPath is the SQLite file under /data.
	DBPath string
	// TokensFile lists the hashes of valid tokens; its directory is mounted read-only.
	TokensFile string
	// MaxBlob is the largest accepted upload in bytes.
	MaxBlob int64
	// PurgeDays is how long data of a removed token is kept.
	PurgeDays int
}

var (
	hostRe    = regexp.MustCompile(`^([a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?\.)+[a-z]{2,63}$`)
	versionRe = regexp.MustCompile(`^[A-Za-z0-9._+-]{1,64}$`)
)

// Load reads the configuration through getenv. Errors name the variable, never its value.
func Load(getenv func(string) string) (Config, error) {
	c := Config{
		Host:       getenv("GOALTRACKER_HOST"),
		Port:       8080,
		Version:    getenv("GOALTRACKER_VERSION"),
		DBPath:     orDefault(getenv("GOALTRACKER_DB_PATH"), "/data/goaltracker.db"),
		TokensFile: orDefault(getenv("GOALTRACKER_TOKENS_FILE"), "/config/tokens.txt"),
		MaxBlob:    4 << 20,
		PurgeDays:  30,
	}
	if c.Host != "" && !hostRe.MatchString(c.Host) {
		return c, fmt.Errorf("GOALTRACKER_HOST must be a lowercase host name without scheme, port or path")
	}
	if p := getenv("GOALTRACKER_PORT"); p != "" {
		n, err := strconv.Atoi(p)
		if err != nil || n < 1 || n > 65535 {
			return c, fmt.Errorf("GOALTRACKER_PORT must be a number between 1 and 65535")
		}
		c.Port = n
	}
	if v := getenv("GOALTRACKER_MAX_BLOB"); v != "" {
		n, err := strconv.ParseInt(v, 10, 64)
		if err != nil || n < 1024 || n > 64<<20 {
			return c, fmt.Errorf("GOALTRACKER_MAX_BLOB must be a byte count between 1024 and 67108864")
		}
		c.MaxBlob = n
	}
	if v := getenv("GOALTRACKER_PURGE_DAYS"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 || n > 3650 {
			return c, fmt.Errorf("GOALTRACKER_PURGE_DAYS must be a number of days between 1 and 3650")
		}
		c.PurgeDays = n
	}
	if !strings.HasPrefix(c.DBPath, "/") || !strings.HasPrefix(c.TokensFile, "/") {
		return c, fmt.Errorf("GOALTRACKER_DB_PATH and GOALTRACKER_TOKENS_FILE must be absolute paths")
	}
	if c.Version == "" {
		c.Version = "dev"
	}
	if !versionRe.MatchString(c.Version) {
		return c, fmt.Errorf("GOALTRACKER_VERSION may only contain letters, digits and . _ + -")
	}
	return c, nil
}

func orDefault(v, d string) string {
	if v == "" {
		return d
	}
	return v
}

// Origin is the only origin allowed to change data. Without a host (laptop) it is empty,
// and the API compares against the request's own host instead.
func (c Config) Origin() string {
	if c.Host == "" {
		return ""
	}
	return "https://" + c.Host
}

// Addr is the listen address.
func (c Config) Addr() string { return net.JoinHostPort("", strconv.Itoa(c.Port)) }
