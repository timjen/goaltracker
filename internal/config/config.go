// Package config reads and validates the GOALTRACKER_* environment variables.
package config

import (
	"fmt"
	"net"
	"regexp"
	"strconv"
)

// Config is the validated runtime configuration.
type Config struct {
	// Host is the public host name, e.g. gt.tim.j6n.eu. Empty means local use on a laptop.
	Host string
	// Port is the TCP port the HTTP listener binds to inside the container.
	Port int
	// Version is set at build time from the Git tag, "dev" for local builds.
	Version string
}

var (
	hostRe    = regexp.MustCompile(`^([a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?\.)+[a-z]{2,63}$`)
	versionRe = regexp.MustCompile(`^[A-Za-z0-9._+-]{1,64}$`)
)

// Load reads the configuration through getenv. Errors name the variable, never its value.
func Load(getenv func(string) string) (Config, error) {
	c := Config{Host: getenv("GOALTRACKER_HOST"), Port: 8080, Version: getenv("GOALTRACKER_VERSION")}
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
	if c.Version == "" {
		c.Version = "dev"
	}
	if !versionRe.MatchString(c.Version) {
		return c, fmt.Errorf("GOALTRACKER_VERSION may only contain letters, digits and . _ + -")
	}
	return c, nil
}

// Addr is the listen address.
func (c Config) Addr() string { return net.JoinHostPort("", strconv.Itoa(c.Port)) }
