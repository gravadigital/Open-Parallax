package email

import (
	"net"
	"testing"
	"time"

	"github.com/gravadigital/openparallax/api/internal/config"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// silentSMTPServer accepts connections and never writes a byte, as a stuck mail server does. It
// returns the host and port to point the service at.
func silentSMTPServer(t *testing.T) (string, string) {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	var conns []net.Conn
	done := make(chan struct{})
	go func() {
		defer close(done)
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			conns = append(conns, c) // held open, never answered
		}
	}()
	t.Cleanup(func() {
		ln.Close()
		<-done
		for _, c := range conns {
			c.Close()
		}
	})
	host, port, err := net.SplitHostPort(ln.Addr().String())
	require.NoError(t, err)
	return host, port
}

func TestSMTPServerThatNeverAnswers(t *testing.T) {
	host, port := silentSMTPServer(t)
	cfg := &config.Config{}
	cfg.Email.Enabled = true
	cfg.Email.SMTPHost = host
	cfg.Email.SMTPPort = port
	cfg.Email.FromAddress = "no-reply@example.com"
	cfg.Email.TimeoutSeconds = 1
	svc := NewEmailService(cfg)

	t.Run("[GAR-21] the email verification fails within the time limit instead of hanging", func(t *testing.T) {
		start := time.Now()
		errc := make(chan error, 1)
		go func() { errc <- svc.SendEmailVerification("p@example.com", "http://x/verify", 24) }()
		select {
		case err := <-errc:
			assert.Error(t, err)
			assert.Less(t, time.Since(start), 5*time.Second)
		case <-time.After(10 * time.Second):
			t.Fatal("the send is still waiting for a server that never answers")
		}
	})

	t.Run("a notice to the participants gives up within the time limit too", func(t *testing.T) {
		errc := make(chan error, 1)
		go func() { errc <- svc.SendPauseNotification("Feria", []string{"p@example.com"}) }()
		select {
		case <-errc:
		case <-time.After(10 * time.Second):
			t.Fatal("the notice is still waiting for a server that never answers")
		}
	})
}
