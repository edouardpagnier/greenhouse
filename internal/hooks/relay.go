package hooks

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strconv"
	"time"

	"github.com/edouardpagnier/greenhouse/internal/claude"
	"github.com/edouardpagnier/greenhouse/internal/domain"
)

// RelayTimeout bounds the whole relay, so that a stuck app never slows
// Claude Code down.
const RelayTimeout = 2 * time.Second

// maxInput bounds the hook input, which includes the prompt or the answer.
const maxInput = 32 << 20

// Relay forwards one hook event, read from stdin, to the running app. It is
// best effort and silent: Claude Code adds the output of some hooks to the
// conversation and reports failing ones, so it prints nothing and has no
// error to return.
func Relay(stdin io.Reader, getenv func(string) string, timeout time.Duration) {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	done := make(chan struct{})
	go func() {
		defer close(done)
		relay(ctx, stdin, getenv)
	}()
	select {
	case <-done:
	case <-ctx.Done(): // also covers a stdin that never closes
	}
}

func relay(ctx context.Context, stdin io.Reader, getenv func(string) string) {
	port, err := strconv.ParseUint(getenv(claude.EnvPort), 10, 16)
	token, topicID := getenv(claude.EnvToken), getenv(claude.EnvTopicID)
	if err != nil || port == 0 || token == "" || !domain.IsID(topicID) {
		return // not started by Greenhouse
	}
	// Decoding into Payload keeps only the fields we need.
	var p Payload
	if err := json.NewDecoder(io.LimitReader(stdin, maxInput)).Decode(&p); err != nil {
		return
	}
	p.TopicID = topicID
	body, err := json.Marshal(p)
	if err != nil {
		return
	}
	url := "http://127.0.0.1:" + strconv.FormatUint(port, 10) + "/hook"
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(body))
	if err != nil {
		return
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set(TokenHeader, token)
	// No proxy and no redirect: the token only ever goes to 127.0.0.1.
	client := &http.Client{
		Transport:     &http.Transport{Proxy: nil, DisableKeepAlives: true},
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	if resp, err := client.Do(req); err == nil {
		resp.Body.Close()
	}
}
