package mailer

import (
	"bufio"
	"net"
	"strings"
	"testing"
	"time"
)

// fakeSMTPServer speaks just enough SMTP for the standard library client:
// greeting, EHLO, MAIL, RCPT, DATA capture, and QUIT.
type fakeSMTPServer struct {
	listener net.Listener
	messages chan string
}

func startFakeSMTP(t *testing.T) *fakeSMTPServer {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	server := &fakeSMTPServer{listener: listener, messages: make(chan string, 4)}
	go server.serve()
	t.Cleanup(func() { listener.Close() })
	return server
}

func (f *fakeSMTPServer) serve() {
	for {
		conn, err := f.listener.Accept()
		if err != nil {
			return
		}
		go f.handle(conn)
	}
}

func (f *fakeSMTPServer) handle(conn net.Conn) {
	defer conn.Close()
	reader := bufio.NewReader(conn)
	write := func(line string) { conn.Write([]byte(line + "\r\n")) }

	write("220 fake ESMTP ready")
	inData := false
	var data strings.Builder
	for {
		line, err := reader.ReadString('\n')
		if err != nil {
			return
		}
		trimmed := strings.TrimRight(line, "\r\n")
		if inData {
			if trimmed == "." {
				inData = false
				f.messages <- data.String()
				write("250 message accepted")
				continue
			}
			data.WriteString(line)
			continue
		}
		switch {
		case strings.HasPrefix(trimmed, "EHLO"), strings.HasPrefix(trimmed, "HELO"):
			write("250-fake greets you")
			write("250 OK")
		case strings.HasPrefix(trimmed, "MAIL"):
			write("250 sender ok")
		case strings.HasPrefix(trimmed, "RCPT"):
			write("250 recipient ok")
		case trimmed == "DATA":
			inData = true
			data.Reset()
			write("354 send it")
		case trimmed == "QUIT":
			write("221 bye")
			return
		default:
			write("250 ok")
		}
	}
}

func (f *fakeSMTPServer) port() string {
	_, port, _ := net.SplitHostPort(f.listener.Addr().String())
	return port
}

func TestSendDeliversMessage(t *testing.T) {
	server := startFakeSMTP(t)
	sender := NewSender(Config{
		Host:    "127.0.0.1",
		Port:    server.port(),
		From:    "no-reply@example.com",
		TLSMode: "none",
		Timeout: 5 * time.Second,
	})

	err := sender.Send("member@example.com", "Reminder: Potluck", "Your dinner is soon.")
	if err != nil {
		t.Fatalf("send: %v", err)
	}

	select {
	case message := <-server.messages:
		if !strings.Contains(message, "Subject: Reminder: Potluck") {
			t.Errorf("message missing subject, got:\n%s", message)
		}
		if !strings.Contains(message, "Your dinner is soon.") {
			t.Errorf("message missing body, got:\n%s", message)
		}
		if !strings.Contains(message, "To: member@example.com") {
			t.Errorf("message missing recipient header, got:\n%s", message)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("no message captured by fake server")
	}
}

func TestSendFailsWhenServerUnreachable(t *testing.T) {
	sender := NewSender(Config{
		Host:    "127.0.0.1",
		Port:    "1", // nothing listens on port 1
		From:    "no-reply@example.com",
		TLSMode: "none",
		Timeout: time.Second,
	})
	if err := sender.Send("member@example.com", "Hi", "body"); err == nil {
		t.Fatal("expected connection error")
	}
}

func TestValidateRejectsBadConfig(t *testing.T) {
	if err := (Config{}).Validate(); err == nil {
		t.Fatal("empty config should be invalid")
	}
	if err := (Config{Host: "h", Port: "25", From: "f", TLSMode: "bogus"}).Validate(); err == nil {
		t.Fatal("unknown TLS mode should be invalid")
	}
	if err := (Config{Host: "h", Port: "25", From: "f", TLSMode: "starttls"}).Validate(); err != nil {
		t.Fatalf("valid config rejected: %v", err)
	}
}

func TestBuildMessageStripsHeaderInjection(t *testing.T) {
	message := buildMessage("from@x.com", "to@y.com", "Hi\r\nBcc: evil@z.com", "body")
	for _, line := range strings.Split(message, "\r\n") {
		if strings.HasPrefix(line, "Bcc:") {
			t.Fatalf("injected line became a header: %q", line)
		}
	}
}

func TestSendStartTLSFailsAgainstPlainServer(t *testing.T) {
	server := startFakeSMTP(t)
	sender := NewSender(Config{
		Host:    "127.0.0.1",
		Port:    server.port(),
		From:    "no-reply@example.com",
		TLSMode: "starttls",
		Timeout: 2 * time.Second,
	})
	// The fake server does not advertise STARTTLS, so the upgrade must fail
	// cleanly rather than hang or panic.
	if err := sender.Send("member@example.com", "Hi", "body"); err == nil {
		t.Fatal("expected STARTTLS failure against plain server")
	}
}

func TestSendRejectsEmptyRecipient(t *testing.T) {
	sender := NewSender(Config{Host: "h", Port: "25", From: "f", TLSMode: "none"})
	if err := sender.Send("", "Hi", "body"); err == nil {
		t.Fatal("expected recipient validation error")
	}
}

func TestSendRejectsInvalidConfigBeforeDialing(t *testing.T) {
	sender := NewSender(Config{Host: "", Port: "25", From: "f", TLSMode: "none"})
	if err := sender.Send("member@example.com", "Hi", "body"); err == nil {
		t.Fatal("expected config validation error")
	}
}
