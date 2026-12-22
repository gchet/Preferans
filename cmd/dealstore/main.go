package main

// Encrypted deal-sharing service: stores opaque blobs by deal ID for the
// Preferans clients. All requests require a bearer token.
import (
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"preferans/internal/dealstore"
	"strings"
	"time"
)

func readToken(path string) (string, error) {
	if path != "" {
		data, err := os.ReadFile(path)
		if err != nil {
			return "", err
		}
		if len(data) > 8192 {
			return "", os.ErrInvalid
		}
		return strings.TrimSpace(string(data)), nil
	}
	return strings.TrimSpace(os.Getenv("PREFERANS_DEALSTORE_TOKEN")), nil
}

func formatTime(ms int64) string {
	if ms == 0 {
		return "—"
	}
	return time.UnixMilli(ms).UTC().Format(time.RFC3339)
}

// runTokenCommand manages personal tokens directly in the data directory.
// It is meant to be run locally on the server (for example via sudo -u preferans).
func runTokenCommand(dataDir string, args []string) error {
	if len(args) == 0 {
		return fmt.Errorf("usage: preferans-dealstore -data DIR token <create NAME|list|revoke ID|NAME>")
	}
	store := dealstore.NewTokenStore(dataDir)
	switch args[0] {
	case "create":
		if len(args) != 2 {
			return fmt.Errorf("usage: preferans-dealstore -data DIR token create NAME")
		}
		created, err := store.Create(args[1])
		if err != nil {
			return err
		}
		fmt.Printf("Token created. Copy it now; it will not be shown again.\nid: %s\nname: %s\ntoken: %s\n", created.ID, created.Name, created.Token)
		return nil
	case "list":
		if len(args) != 1 {
			return fmt.Errorf("usage: preferans-dealstore -data DIR token list")
		}
		list, err := store.List()
		if err != nil {
			return err
		}
		if len(list) == 0 {
			fmt.Println("No personal tokens.")
			return nil
		}
		fmt.Printf("%-16s  %-24s  %-20s  %s\n", "ID", "NAME", "CREATED", "STATUS")
		for _, t := range list {
			status := "active"
			if t.RevokedAt != 0 {
				status = "revoked " + formatTime(t.RevokedAt)
			}
			fmt.Printf("%-16s  %-24s  %-20s  %s\n", t.ID, t.Name, formatTime(t.CreatedAt), status)
		}
		return nil
	case "revoke":
		if len(args) != 2 {
			return fmt.Errorf("usage: preferans-dealstore -data DIR token revoke ID|NAME")
		}
		revoked, err := store.Revoke(args[1])
		if err != nil {
			return err
		}
		fmt.Printf("Revoked token %s (%s)\n", revoked.ID, revoked.Name)
		return nil
	default:
		return fmt.Errorf("unknown token command %q", args[0])
	}
}

func main() {
	listen := flag.String("listen", ":8080", "HTTP listen address")
	data := flag.String("data", "./dealstore-data", "Persistent deal storage directory")
	tokenFile := flag.String("token-file", "", "File containing the admin API bearer token (or set PREFERANS_DEALSTORE_TOKEN)")
	cert := flag.String("tls-cert", "", "Optional TLS certificate")
	key := flag.String("tls-key", "", "Optional TLS key")
	flag.Parse()
	if args := flag.Args(); len(args) > 0 && args[0] == "token" {
		if err := runTokenCommand(*data, args[1:]); err != nil {
			log.Fatal(err)
		}
		return
	}
	token, err := readToken(*tokenFile)
	if err != nil {
		log.Fatal(err)
	}
	server, err := dealstore.New(*data, token)
	if err != nil {
		log.Fatal(err)
	}
	mux := http.NewServeMux()
	mux.Handle("/v1/", server)
	log.Printf("preferans dealstore listening on %s", *listen)
	httpServer := http.Server{Addr: *listen, Handler: mux, ReadHeaderTimeout: 10 * time.Second, IdleTimeout: 60 * time.Second}
	if *cert != "" || *key != "" {
		log.Fatal(httpServer.ListenAndServeTLS(*cert, *key))
	}
	log.Fatal(httpServer.ListenAndServe())
}
