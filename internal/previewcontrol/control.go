// Package previewcontrol controls managed previews over a private local socket.
package previewcontrol

import (
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

const (
	stopRequest = "D"
	logRequest  = "L"
	stopped     = "ok"
	failed      = "error: "
	// The preview gets five seconds to drain before it reports its result.
	stopTimeout = 7 * time.Second
)

// Control owns the endpoint and its lifetime lock until Finish is called.
type Control struct {
	listener *net.UnixListener
	path     string
	lock     *os.File
	accepted chan struct{}
	done     chan struct{}
	workers  sync.WaitGroup
	result   error
}

// Listen claims a preview's endpoint and accepts stop and log requests.
func Listen(key, logPath string, stop func()) (*Control, error) {
	path, err := controlPath(key, true)
	if err != nil {
		return nil, err
	}
	lock, err := os.OpenFile(path+".lock", os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, err
	}
	if err := lockFile(lock); err != nil {
		lock.Close()
		return nil, fmt.Errorf("claim preview control socket: %w", err)
	}
	// The lock prevents a concurrent launch from removing a live socket. It
	// also lets us recover the socket left behind by a crashed preview.
	if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
		lock.Close()
		return nil, err
	}
	listener, err := net.ListenUnix("unix", &net.UnixAddr{Name: path, Net: "unix"})
	if err != nil {
		lock.Close()
		return nil, err
	}
	listener.SetUnlinkOnClose(false)
	c := &Control{listener: listener, path: path, lock: lock, accepted: make(chan struct{}), done: make(chan struct{})}
	go c.accept(logPath, stop)
	return c, nil
}

func (c *Control) accept(logPath string, stop func()) {
	defer close(c.accepted)
	for {
		conn, err := c.listener.AcceptUnix()
		if err != nil {
			return
		}
		c.workers.Go(func() {
			defer conn.Close()
			var command [1]byte
			if err := conn.SetReadDeadline(time.Now().Add(time.Second)); err != nil {
				return
			}
			if _, err := io.ReadFull(conn, command[:]); err != nil {
				return
			}
			switch command[0] {
			case logRequest[0]:
				_ = conn.SetWriteDeadline(time.Now().Add(time.Second))
				_, _ = io.WriteString(conn, logPath)
				return
			case stopRequest[0]:
			default:
				return
			}
			stop()
			<-c.done
			_ = conn.SetWriteDeadline(time.Now().Add(time.Second))
			if c.result != nil {
				_, _ = fmt.Fprintf(conn, "%s%v", failed, c.result)
				return
			}
			_, _ = io.WriteString(conn, stopped)
		})
	}
}

// Finish retires the endpoint and acknowledges accepted stop requests after shutdown.
func (c *Control) Finish(err error) {
	_ = c.listener.Close()
	<-c.accepted
	_ = os.Remove(c.path)
	_ = c.lock.Close()
	c.result = err
	close(c.done)
	c.workers.Wait()
}

// Stop requests shutdown and waits for acknowledgment. No listener is not an error.
func Stop(key string) (bool, error) {
	reply, found, err := request(key, stopRequest, stopTimeout)
	if err != nil || !found {
		return false, err
	}
	if reply == stopped {
		return true, nil
	}
	if detail, ok := strings.CutPrefix(reply, failed); ok {
		return false, errors.New(detail)
	}
	return false, errors.New("preview closed its control socket without confirming shutdown")
}

// LogPath returns the current preview's log file, or an empty path if no preview is running.
func LogPath(key string) (string, error) {
	reply, found, err := request(key, logRequest, time.Second)
	if err == nil && found && reply == "" {
		return "", errors.New("preview did not return a log path")
	}
	return reply, err
}

func request(key, command string, timeout time.Duration) (string, bool, error) {
	path, err := controlPath(key, false)
	if errors.Is(err, os.ErrNotExist) {
		return "", false, nil
	}
	if err != nil {
		return "", false, err
	}
	if _, err := os.Lstat(path); errors.Is(err, os.ErrNotExist) {
		return "", false, nil
	} else if err != nil {
		return "", false, err
	}
	deadline := time.Now().Add(timeout)
	dialer := net.Dialer{Deadline: deadline}
	conn, err := dialer.Dial("unix", path)
	if errors.Is(err, os.ErrNotExist) || errors.Is(err, connectionRefused) {
		return "", false, nil
	}
	if err != nil {
		return "", false, err
	}
	defer conn.Close()
	if err := conn.SetDeadline(deadline); err != nil {
		return "", false, err
	}
	if _, err := io.WriteString(conn, command); err != nil {
		return "", false, err
	}
	const maxReply = 4096
	reply, err := io.ReadAll(io.LimitReader(conn, maxReply+1))
	if err != nil {
		return "", false, err
	}
	if len(reply) > maxReply {
		return "", false, errors.New("preview control reply is too large")
	}
	return string(reply), true, nil
}

func controlPath(key string, create bool) (string, error) {
	dir, err := controlDirectory()
	if err != nil {
		return "", err
	}
	if create {
		if err := createControlDirectory(dir); err != nil && !errors.Is(err, os.ErrExist) {
			return "", err
		}
	}
	info, err := os.Lstat(dir)
	if err != nil {
		return "", err
	}
	if !info.IsDir() || !privateDirectory(dir, info) {
		return "", fmt.Errorf("preview control directory is not private: %s", dir)
	}
	return filepath.Join(dir, key+".sock"), nil
}
