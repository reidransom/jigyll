package server

import (
	"context"
	"io"
	"net"
	"net/http"
	"testing"
	"time"

	"github.com/gorilla/websocket"
	"github.com/stretchr/testify/require"
)

func TestServePreviewDrainsHTTPAndClosesPendingLiveReload(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	defer listener.Close()
	server := &Server{}
	server.startLiveReloader()

	entered := make(chan struct{})
	release := make(chan struct{})
	defer func() {
		select {
		case <-release:
		default:
			close(release)
		}
	}()
	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		close(entered)
		select {
		case <-release:
			_, _ = io.WriteString(w, "finished")
		case <-r.Context().Done():
		}
	})
	mux.HandleFunc(liveReloadWebSocketPath, server.currentLiveReloader().ServeWebSocket)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	finished := make(chan error, 1)
	go func() { finished <- server.servePreview(ctx, listener, mux, cancel, nil) }()

	dialer := websocket.Dialer{HandshakeTimeout: time.Second}
	pending, _, err := dialer.Dial("ws://"+listener.Addr().String()+liveReloadWebSocketPath, nil)
	require.NoError(t, err)
	defer pending.Close()
	require.NoError(t, pending.SetReadDeadline(time.Now().Add(time.Second)))
	var hello liveReloadHello
	require.NoError(t, pending.ReadJSON(&hello))
	// Leave the LiveReload handshake pending by not sending the client hello.

	client := http.Client{Timeout: 2 * time.Second}
	response := make(chan *http.Response, 1)
	requestError := make(chan error, 1)
	go func() {
		resp, err := client.Get("http://" + listener.Addr().String())
		if err != nil {
			requestError <- err
			return
		}
		response <- resp
	}()
	select {
	case <-entered:
	case err := <-requestError:
		t.Fatal(err)
	case <-time.After(time.Second):
		t.Fatal("request did not reach the preview")
	}
	cancel()
	require.NoError(t, pending.SetReadDeadline(time.Now().Add(time.Second)))
	_, _, err = pending.ReadMessage()
	var closed *websocket.CloseError
	require.ErrorAs(t, err, &closed)
	close(release)

	select {
	case resp := <-response:
		defer resp.Body.Close()
		body, err := io.ReadAll(resp.Body)
		require.NoError(t, err)
		require.Equal(t, "finished", string(body))
	case err := <-requestError:
		t.Fatal(err)
	case <-time.After(time.Second):
		t.Fatal("preview did not drain the in-flight response")
	}
	select {
	case err := <-finished:
		require.NoError(t, err)
	case <-time.After(time.Second):
		t.Fatal("preview did not shut down")
	}
}
