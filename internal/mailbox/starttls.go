// SPDX-License-Identifier: Elastic-2.0

package mailbox

import (
	"context"
	"crypto/tls"
	"io"
	"net"
	"strings"
)

// The most of the clear answers before TLS that is read.
const (
	maxClearLine  = 8 << 10
	maxClearLines = 10
)

// startTLS upgrades a clear connection. The library could do it too, but then the stream after TLS
// could not be bounded. The answers are read one byte at a time, so nothing that was sent in the
// clear is taken for an answer of the encrypted connection.
func startTLS(ctx context.Context, conn net.Conn, config *tls.Config) (*tls.Conn, error) {
	greeting, err := clearLine(conn)
	if err != nil {
		return nil, ErrConnect
	}
	if !strings.HasPrefix(strings.ToUpper(greeting), "* OK") {
		return nil, ErrTLS
	}
	if _, err := io.WriteString(conn, "s1 STARTTLS\r\n"); err != nil {
		return nil, ErrConnect
	}
	for range maxClearLines {
		line, err := clearLine(conn)
		if err != nil {
			return nil, ErrConnect
		}
		if answer, ok := strings.CutPrefix(line, "s1 "); ok {
			if !strings.HasPrefix(strings.ToUpper(answer), "OK") {
				return nil, ErrTLS
			}
			secure := tls.Client(conn, config)
			if err := secure.HandshakeContext(ctx); err != nil {
				return nil, tlsError(err)
			}
			return secure, nil
		}
	}
	return nil, ErrTLS
}

func clearLine(conn net.Conn) (string, error) {
	var line []byte
	b := make([]byte, 1)
	for len(line) < maxClearLine {
		if _, err := io.ReadFull(conn, b); err != nil {
			return "", err
		}
		if b[0] == '\n' {
			return strings.TrimSuffix(string(line), "\r"), nil
		}
		line = append(line, b[0])
	}
	return "", ErrTooMuch
}

// greeted starts an upgraded connection with a greeting, which a server does not send a second
// time and the library waits for.
type greeted struct {
	net.Conn
	greeting *strings.Reader
}

func (g *greeted) Read(p []byte) (int, error) {
	if g.greeting.Len() > 0 {
		return g.greeting.Read(p)
	}
	return g.Conn.Read(p)
}
