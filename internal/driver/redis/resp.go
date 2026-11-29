package redis

import (
	"bufio"
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"io"
	"net"
	"strconv"
	"strings"
	"time"
)

// A reply is one of: status for a line that says how a command went, []byte for a value, int64, float64, bool,
// nil for no value, []any for a list, pairs for fields and their values, and *serverError.
type status string

type pair struct{ key, value any }

type pairs []pair

type serverError struct{ message string }

func (e *serverError) Error() string { return e.message }

// client is one connection to a server, speaking its protocol. It is not safe for more than one goroutine.
type client struct {
	conn net.Conn
	r    *bufio.Reader
	// resp3 is set when the server speaks the version of the protocol that tells fields and values from a plain list.
	resp3 bool
}

type endpoint struct {
	address  string
	tls      *tls.Config
	user     string
	password string
}

func dial(ctx context.Context, e endpoint) (*client, error) {
	var d net.Dialer
	conn, err := d.DialContext(ctx, "tcp", e.address)
	if err != nil {
		return nil, err
	}
	if e.tls != nil {
		secure := tls.Client(conn, e.tls)
		if err := secure.HandshakeContext(ctx); err != nil {
			conn.Close()
			return nil, err
		}
		conn = secure
	}
	c := &client{conn: conn, r: bufio.NewReader(conn)}

	hello := []string{"HELLO", "3"}
	if e.password != "" {
		user := e.user
		if user == "" {
			user = "default"
		}
		hello = append(hello, "AUTH", user, e.password)
	}
	reply, err := c.do(ctx, hello...)
	if err != nil {
		c.close()
		return nil, err
	}
	failed, isErr := reply.(*serverError)
	switch {
	case !isErr:
		c.resp3 = true
	// A server from before version 6 does not know HELLO, and is signed in to the older way.
	case strings.Contains(strings.ToLower(failed.message), "unknown command"):
		if e.password != "" {
			auth := []string{"AUTH", e.password}
			if e.user != "" {
				auth = []string{"AUTH", e.user, e.password}
			}
			reply, err := c.do(ctx, auth...)
			if err == nil {
				err = asError(reply)
			}
			if err != nil {
				c.close()
				return nil, err
			}
		}
	default:
		c.close()
		return nil, failed
	}
	return c, nil
}

func (c *client) close() error { return c.conn.Close() }

// do sends one command and reads its reply. An error means the connection is no longer of use: a reply that is
// an error of the server comes back as a *serverError reply instead.
func (c *client) do(ctx context.Context, args ...string) (any, error) {
	replies, err := c.pipeline(ctx, [][]string{args})
	if err != nil {
		return nil, err
	}
	return replies[0], nil
}

// pipeline sends the commands together and reads their replies in order, which saves a round trip for each.
func (c *client) pipeline(ctx context.Context, commands [][]string) ([]any, error) {
	// A canceled ctx ends the wait at once. The connection is then somewhere inside a reply, and of no more use.
	stop := context.AfterFunc(ctx, func() { c.conn.SetDeadline(time.Now()) })
	defer stop()

	var b []byte
	for _, args := range commands {
		b = append(b, '*')
		b = strconv.AppendInt(b, int64(len(args)), 10)
		b = append(b, '\r', '\n')
		for _, arg := range args {
			b = append(b, '$')
			b = strconv.AppendInt(b, int64(len(arg)), 10)
			b = append(b, '\r', '\n')
			b = append(b, arg...)
			b = append(b, '\r', '\n')
		}
	}
	if _, err := c.conn.Write(b); err != nil {
		return nil, ctxErr(ctx, err)
	}
	replies := make([]any, len(commands))
	for i := range replies {
		reply, err := c.read()
		if err != nil {
			return nil, ctxErr(ctx, err)
		}
		replies[i] = reply
	}
	return replies, nil
}

func ctxErr(ctx context.Context, err error) error {
	if ctx.Err() != nil {
		return fmt.Errorf("%w: %v", ctx.Err(), err)
	}
	return err
}

func asError(reply any) error {
	if e, ok := reply.(*serverError); ok {
		return e
	}
	return nil
}

func (c *client) line() (string, error) {
	line, err := c.r.ReadString('\n')
	if err != nil {
		return "", err
	}
	return strings.TrimRight(line, "\r\n"), nil
}

func (c *client) read() (any, error) {
	for {
		line, err := c.line()
		if err != nil {
			return nil, err
		}
		if line == "" {
			return nil, errors.New("the server sent an empty reply")
		}
		kind, rest := line[0], line[1:]
		switch kind {
		case '+':
			return status(rest), nil
		case '-':
			return &serverError{rest}, nil
		case ':':
			n, err := strconv.ParseInt(rest, 10, 64)
			return n, err
		case ',':
			f, err := strconv.ParseFloat(rest, 64)
			return f, err
		case '#':
			return rest == "t", nil
		case '_':
			return nil, nil
		case '(':
			// A number too large for an integer is kept as the digits it came in.
			return []byte(rest), nil
		case '$', '=', '!':
			n, err := strconv.Atoi(rest)
			if err != nil {
				return nil, err
			}
			if n < 0 {
				return nil, nil
			}
			data := make([]byte, n+2)
			if _, err := io.ReadFull(c.r, data); err != nil {
				return nil, err
			}
			data = data[:n]
			switch kind {
			case '!':
				return &serverError{string(data)}, nil
			case '=':
				// The first four bytes say what the text is, as in "txt:".
				if len(data) >= 4 {
					data = data[4:]
				}
			}
			return data, nil
		case '*', '~', '>':
			n, err := strconv.Atoi(rest)
			if err != nil {
				return nil, err
			}
			if n < 0 {
				return nil, nil
			}
			list := make([]any, n)
			for i := range list {
				if list[i], err = c.read(); err != nil {
					return nil, err
				}
			}
			// What the server sends unasked, such as that a key changed, answers no command.
			if kind == '>' {
				continue
			}
			return list, nil
		case '%', '|':
			n, err := strconv.Atoi(rest)
			if err != nil {
				return nil, err
			}
			fields := make(pairs, n)
			for i := range fields {
				if fields[i].key, err = c.read(); err != nil {
					return nil, err
				}
				if fields[i].value, err = c.read(); err != nil {
					return nil, err
				}
			}
			// Attributes come before the reply they are about, and are not it.
			if kind == '|' {
				continue
			}
			return fields, nil
		}
		return nil, fmt.Errorf("the server sent a reply of an unknown kind %q", kind)
	}
}
