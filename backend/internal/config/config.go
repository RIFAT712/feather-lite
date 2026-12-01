package config

import (
	"crypto/rand"
	"encoding/hex"
	"log"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	"github.com/joho/godotenv"
)

type Config struct {
	Port                  string
	DatabaseURL           string
	DBType                string // "sqlite" or "mysql"
	SessionSecret         string
	WikimediaClientID     string
	WikimediaClientSecret string
	OAuthCallbackURL      string
	FrontendURL           string
	OwnerUsername         string
	// DevLoginEnabled allows /auth/dev-login, which signs anyone in as
	// any user and role without Wikimedia. Local development only.
	DevLoginEnabled bool
}

func Load() *Config {
	_ = godotenv.Load()
	_ = godotenv.Load("backend/.env")
	_ = godotenv.Load("../backend/.env")

	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}

	dbURL := os.Getenv("DATABASE_URL")
	dbType := "sqlite"
	if dbURL == "" {
		dbURL = "feather.db"
	} else if os.Getenv("DB_TYPE") == "mysql" || (len(dbURL) > 5 && dbURL[:5] == "mysql") {
		dbType = "mysql"
	}

	oauthCallback := os.Getenv("OAUTH_CALLBACK_URL")
	if oauthCallback == "" {
		oauthCallback = "http://localhost:8080/auth/callback"
	}
	devLogin := devLoginEnabled(os.Getenv("FEATHER_DEV_LOGIN"), os.Getenv("WIKIMEDIA_CLIENT_ID"), oauthCallback)

	sessionSecret := os.Getenv("SESSION_SECRET")
	if sessionSecret == "" {
		if devLogin {
			sessionSecret = "feather-development-secret-key-change-in-prod"
		} else {
			// Sessions are JWTs signed with this key; the old fallback
			// was the public string above, which let anyone sign an
			// owner session. Use a random key kept next to the database.
			sessionSecret = loadOrCreateSecret(secretFilePath(dbType, dbURL))
		}
	}

	frontendURL := os.Getenv("FRONTEND_URL")
	if frontendURL == "" {
		frontendURL = "http://localhost:3000"
	}

	owner := os.Getenv("OWNER_USERNAME")
	if owner == "" {
		owner = "R1F4T"
	}

	return &Config{
		Port:                  port,
		DatabaseURL:           dbURL,
		DBType:                dbType,
		SessionSecret:         sessionSecret,
		WikimediaClientID:     os.Getenv("WIKIMEDIA_CLIENT_ID"),
		WikimediaClientSecret: os.Getenv("WIKIMEDIA_CLIENT_SECRET"),
		OAuthCallbackURL:      oauthCallback,
		FrontendURL:           frontendURL,
		OwnerUsername:         owner,
		DevLoginEnabled:       devLogin,
	}
}

// devLoginEnabled reports whether the passwordless /auth/dev-login
// endpoint may run: when FEATHER_DEV_LOGIN=1 is set explicitly, or on a
// local setup with no Wikimedia OAuth consumer whose callback is on
// localhost. On Toolforge (OAuth configured, public callback URL) it is
// always off, because it hands out owner sessions to anyone.
func devLoginEnabled(flag, clientID, callbackURL string) bool {
	if flag == "1" || strings.EqualFold(flag, "true") {
		return true
	}
	if strings.TrimSpace(clientID) != "" {
		return false
	}
	u, err := url.Parse(callbackURL)
	if err != nil {
		return false
	}
	host := u.Hostname()
	return host == "localhost" || host == "127.0.0.1" || host == "::1"
}

// secretFilePath is where the generated session key is kept: beside the
// SQLite database (the tool's persistent data directory on Toolforge),
// or in TOOL_DATA_DIR/HOME for MySQL.
func secretFilePath(dbType, dbURL string) string {
	if p := os.Getenv("SESSION_SECRET_FILE"); p != "" {
		return p
	}
	if dbType != "mysql" && dbURL != ":memory:" && !strings.HasPrefix(dbURL, "file:") {
		return filepath.Join(filepath.Dir(dbURL), ".feather_session_secret")
	}
	dir := os.Getenv("TOOL_DATA_DIR")
	if dir == "" {
		dir, _ = os.UserHomeDir()
	}
	return filepath.Join(dir, ".feather_session_secret")
}

// loadOrCreateSecret returns the key stored at path, creating a random
// 256-bit one (mode 0600) on first use so sessions survive restarts.
func loadOrCreateSecret(path string) string {
	if b, err := os.ReadFile(path); err == nil && len(strings.TrimSpace(string(b))) >= 32 {
		return strings.TrimSpace(string(b))
	}
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		log.Fatalf("[Config] cannot generate session secret: %v", err)
	}
	secret := hex.EncodeToString(buf)
	if err := os.WriteFile(path, []byte(secret+"\n"), 0o600); err != nil {
		// Still never fall back to a public key: sessions just won't
		// survive a restart until SESSION_SECRET or the file is set up.
		log.Printf("[Config] WARNING: could not save session secret to %s (%v); set SESSION_SECRET", path, err)
	} else {
		log.Printf("[Config] SESSION_SECRET not set; generated one and saved it to %s", path)
	}
	return secret
}
