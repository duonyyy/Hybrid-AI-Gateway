package cache

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"net"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// A real TCP RESP peer returns a retryable failure after accepting a mutation.
// The wrapper must not silently repeat that mutation or accept unbounded URL options.
func TestClientBoundsAndSingleAttempt(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	var sets atomic.Int32
	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			go func() {
				defer conn.Close()
				r := bufio.NewReader(conn)
				for {
					line, err := r.ReadString('\n')
					if err != nil {
						return
					}
					n, err := strconv.Atoi(strings.TrimSpace(strings.TrimPrefix(line, "*")))
					if err != nil || n < 1 {
						return
					}
					args := make([]string, n)
					for i := range args {
						line, err = r.ReadString('\n')
						if err != nil {
							return
						}
						size, err := strconv.Atoi(strings.TrimSpace(strings.TrimPrefix(line, "$")))
						if err != nil || size < 0 {
							return
						}
						b := make([]byte, size+2)
						if _, err = io.ReadFull(r, b); err != nil {
							return
						}
						args[i] = string(b[:size])
					}
					reply := "+OK\r\n"
					switch strings.ToLower(args[0]) {
					case "hello":
						reply = "-ERR unknown command\r\n"
					case "ping":
						reply = "+PONG\r\n"
					case "set":
						sets.Add(1)
						reply = "-TRYAGAIN temporary failure\r\n"
					}
					if _, err = fmt.Fprint(conn, reply); err != nil {
						return
					}
				}
			}()
		}
	}()
	c, err := Open(context.Background(), "redis://"+ln.Addr().String()+"?pool_size=1&max_active_conns=999&context_timeout_enabled=false", Options{PoolSize: 2})
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	if err = c.Set(context.Background(), "k", []byte("v"), time.Second); err == nil {
		t.Fatal("retryable upstream error accepted")
	}
	if got := sets.Load(); got != 1 {
		t.Errorf("mutation attempted %d times, want 1", got)
	}
	opts := c.rdb.Options()
	if opts.MaxActiveConns != 2 || !opts.ContextTimeoutEnabled {
		t.Errorf("unbounded/uncancellable client: MaxActiveConns=%d ContextTimeoutEnabled=%v", opts.MaxActiveConns, opts.ContextTimeoutEnabled)
	}
}
