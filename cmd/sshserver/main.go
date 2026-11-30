package main

import (
	"context"
	"log"
	"os"
	"os/signal"
	"syscall"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/ssh"
	"charm.land/wish/v2"
	"charm.land/wish/v2/bubbletea"

	"github.com/yoyo77400/E-Commerce-Golang/internal/apiclient"
	"github.com/yoyo77400/E-Commerce-Golang/internal/tui/admin"
	"github.com/yoyo77400/E-Commerce-Golang/internal/tui/client"
)

const (
	defaultSSHAddr  = ":2222"
	defaultAPIURL   = "http://localhost:8080"
	hostKeyPath     = ".ssh/id_ed25519"
	shutdownTimeout = 10 * time.Second
)

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}

func run() error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	addr := os.Getenv("SSH_ADDR")
	if addr == "" {
		addr = defaultSSHAddr
	}
	apiURL := os.Getenv("API_URL")
	if apiURL == "" {
		apiURL = defaultAPIURL
	}

	server, err := wish.NewServer(
		wish.WithAddress(addr),
		wish.WithHostKeyPath(hostKeyPath),
		wish.WithMiddleware(bubbletea.Middleware(teaHandler(apiURL))),
	)
	if err != nil {
		return err
	}

	serverErr := make(chan error, 1)
	go func() {
		log.Printf("ssh server listening on %s", addr)
		serverErr <- server.ListenAndServe()
	}()

	select {
	case err := <-serverErr:
		return err
	case <-ctx.Done():
		log.Println("shutting down")
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
	defer cancel()
	return server.Shutdown(shutdownCtx)
}

// Le nom d'utilisateur SSH choisit l'application, chaque session a son propre client API (et donc son token)
func teaHandler(apiURL string) bubbletea.Handler {
	return func(s ssh.Session) (tea.Model, []tea.ProgramOption) {
		switch s.User() {
		case "client":
			return client.New(apiclient.New(apiURL)), nil
		case "admin":
			return admin.New(apiclient.New(apiURL)), nil
		}
		wish.Fatalln(s, "utilisateur inconnu : connectez-vous avec client@ ou admin@")
		return nil, nil
	}
}
