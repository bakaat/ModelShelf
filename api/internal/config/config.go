// Package config loads process bootstrap settings from the environment.
package config

import (
	"errors"
	"fmt"
	"net"
	"net/url"
	"os"
	"strconv"
	"strings"
)

// Bootstrap holds settings needed before the database is reachable.
type Bootstrap struct {
	DatabaseURL    string // DATABASE_URL, else built from DB_* vars
	DBHost, DBName string // for read-only Settings listing (no password)
	MountBase      string
	DataPath       string
	ListenAddr     string
	LogLevel       string
	PUID, PGID     int
	Umask          os.FileMode
}

// LoadBootstrap reads bootstrap settings using getenv (e.g. os.Getenv).
func LoadBootstrap(getenv func(string) string) (Bootstrap, error) {
	get := func(key, def string) string {
		if v := getenv(key); v != "" {
			return v
		}
		return def
	}
	var b Bootstrap
	b.MountBase = get("MOUNT_BASE", "/libraries")
	b.DataPath = get("DATA_PATH", "/data")
	b.ListenAddr = get("LISTEN_ADDR", ":8080")
	b.LogLevel = get("LOG_LEVEL", "info")

	var err error
	if b.PUID, err = strconv.Atoi(get("PUID", "99")); err != nil {
		return Bootstrap{}, fmt.Errorf("invalid PUID: %w", err)
	}
	if b.PGID, err = strconv.Atoi(get("PGID", "100")); err != nil {
		return Bootstrap{}, fmt.Errorf("invalid PGID: %w", err)
	}
	um, err := strconv.ParseUint(get("UMASK", "022"), 8, 32)
	if err != nil || um > 0o777 {
		return Bootstrap{}, fmt.Errorf("invalid UMASK %q: want octal 000-777", get("UMASK", "022"))
	}
	b.Umask = os.FileMode(um)

	if raw := getenv("DATABASE_URL"); raw != "" {
		u, err := url.Parse(raw)
		if err != nil {
			// Strip the raw URL from *url.Error so credentials never appear in errors.
			var ue *url.Error
			if errors.As(err, &ue) && ue.Err != nil {
				return Bootstrap{}, fmt.Errorf("invalid DATABASE_URL: %w", ue.Err)
			}
			return Bootstrap{}, errors.New("invalid DATABASE_URL")
		}
		b.DatabaseURL = raw
		b.DBHost = u.Hostname()
		b.DBName = strings.TrimPrefix(u.Path, "/")
		return b, nil
	}

	b.DBHost = get("DB_HOST", "postgres")
	portStr := get("DB_PORT", "5432")
	if p, err := strconv.Atoi(portStr); err != nil || p < 1 || p > 65535 {
		return Bootstrap{}, fmt.Errorf("invalid DB_PORT: want 1-65535")
	}
	b.DBName = get("DB_NAME", "modelshelf")
	u := url.URL{
		Scheme:   "postgres",
		User:     url.UserPassword(get("DB_USER", "modelshelf"), getenv("DB_PASSWORD")),
		Host:     net.JoinHostPort(b.DBHost, portStr),
		Path:     "/" + b.DBName,
		RawQuery: url.Values{"sslmode": {get("DB_SSLMODE", "disable")}}.Encode(),
	}
	b.DatabaseURL = u.String()
	return b, nil
}
