// garmin-go-mcp is an MCP server that exposes your own Garmin Connect data
// through Garmin's official Personal API.
//
//	garmin-go-mcp login    save a Personal API key
//	garmin-go-mcp status   check that the key works
//	garmin-go-mcp logout   delete the saved key
//	garmin-go-mcp          run the MCP server on stdio
package main

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"golang.org/x/term"

	"github.com/peiyee/garmin-go-mcp/internal/garmin"
)

const version = "0.2.0"

func main() {
	// stdout carries the MCP protocol in serve mode, so all logging goes to stderr.
	log.SetOutput(os.Stderr)
	log.SetFlags(0)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()

	keyPath, err := garmin.DefaultKeyPath()
	if err != nil {
		log.Fatal(err)
	}

	cmd := "serve"
	if len(os.Args) > 1 {
		cmd = os.Args[1]
	}
	switch cmd {
	case "serve":
		err = serve(ctx, keyPath)
	case "login":
		err = login(ctx, keyPath)
	case "status":
		err = status(ctx, keyPath)
	case "logout":
		err = logout(keyPath)
	default:
		fmt.Fprintln(os.Stderr, "usage: garmin-go-mcp [serve|login|status|logout]")
		os.Exit(2)
	}
	if err != nil {
		log.Fatal(err)
	}
}

func serve(ctx context.Context, keyPath string) error {
	server := mcp.NewServer(&mcp.Implementation{
		Name:    "garmin-go-mcp",
		Title:   "Garmin Connect",
		Version: version,
	}, nil)
	registerTools(server, garmin.NewClient(keyPath))
	return server.Run(ctx, &mcp.StdioTransport{})
}

// login reads a Personal API key, checks it with Garmin, and saves it.
func login(ctx context.Context, keyPath string) error {
	if os.Getenv(garmin.KeyEnvVar) != "" {
		log.Printf("note: %s is set and takes precedence over the saved key", garmin.KeyEnvVar)
	}
	var key string
	if term.IsTerminal(int(os.Stdin.Fd())) {
		fmt.Fprintf(os.Stderr, "Create a key at %s\nPaste your Personal API key (input is hidden): ", garmin.KeyPageURL)
		b, err := term.ReadPassword(int(os.Stdin.Fd()))
		fmt.Fprintln(os.Stderr)
		if err != nil {
			return err
		}
		key = string(b)
	} else {
		// Piped input, e.g. `pbpaste | garmin-go-mcp login`.
		b, err := io.ReadAll(bufio.NewReader(io.LimitReader(os.Stdin, 64<<10)))
		if err != nil {
			return err
		}
		key = string(b)
	}
	key = strings.TrimSpace(key)
	if key == "" {
		return errors.New("no key entered")
	}

	// Check the key before saving it, using a client that sees only this key.
	tmp, err := os.MkdirTemp("", "garmin-go-mcp-login-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)
	tmpKey := filepath.Join(tmp, "key")
	if err := garmin.SaveKey(tmpKey, key); err != nil {
		return err
	}
	if err := checkKey(ctx, tmpKey, true); err != nil {
		return err
	}
	if err := garmin.SaveKey(keyPath, key); err != nil {
		return err
	}
	log.Printf("key saved to %s", keyPath)
	return nil
}

func status(ctx context.Context, keyPath string) error {
	return checkKey(ctx, keyPath, false)
}

func checkKey(ctx context.Context, keyPath string, ignoreEnv bool) error {
	if ignoreEnv {
		os.Unsetenv(garmin.KeyEnvVar)
	}
	c := garmin.NewClient(keyPath)
	raw, err := c.Get(ctx, "/userprofile-service/userprofile/settings", nil)
	if err != nil {
		return err
	}
	expires, err := c.TokenExpiry(ctx)
	if err != nil {
		return err
	}
	var profile map[string]any
	json.Unmarshal(raw, &profile)
	who := ""
	for _, k := range []string{"displayName", "userName", "fullName"} {
		if s, ok := profile[k].(string); ok && s != "" {
			who = " as " + s
			break
		}
	}
	log.Printf("Garmin Personal API key works%s (access token valid until %s)", who, expires.Local().Format(time.DateTime))
	return nil
}

// logout deletes the saved key. Garmin keeps the key valid until it is
// deleted in Garmin Connect, which also revokes its tokens.
func logout(keyPath string) error {
	err := os.Remove(keyPath)
	switch {
	case errors.Is(err, os.ErrNotExist):
		log.Printf("no saved key at %s", keyPath)
	case err != nil:
		return err
	default:
		log.Printf("deleted %s", keyPath)
	}

	// Tokens from the earlier password-based version of this server.
	if home, err := os.UserHomeDir(); err == nil {
		legacy := filepath.Join(home, ".garmin-sifu", "garmin_tokens.json")
		if os.Remove(legacy) == nil {
			log.Printf("deleted old password-login tokens at %s", legacy)
			os.Remove(filepath.Dir(legacy)) // only succeeds if now empty
		}
	}

	if os.Getenv(garmin.KeyEnvVar) != "" {
		log.Printf("warning: %s is still set in your environment; unset it too", garmin.KeyEnvVar)
	}
	log.Printf("to revoke the key itself, delete it at %s", garmin.KeyPageURL)
	return nil
}
