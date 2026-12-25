package harness

import (
	"bufio"
	"context"
	"net/http"
	"strings"
	"time"
)

// StreamResult is a streaming request: the data of every Server-Sent Event and
// when it arrived.
type StreamResult struct {
	Status int
	Header http.Header
	Data   []string
	At     []time.Duration // since the request was sent
	Err    error
}

// Stream posts body to url and reads events as they arrive, like `curl -N`.
// If stopAfter is positive the client disconnects after that many events.
func Stream(url, body string, stopAfter int) *StreamResult {
	res := &StreamResult{}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, strings.NewReader(body))
	if err != nil {
		res.Err = err
		return res
	}
	req.Header.Set("Content-Type", "application/json")
	start := time.Now()
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		res.Err = err
		return res
	}
	defer resp.Body.Close()
	res.Status, res.Header = resp.StatusCode, resp.Header
	sc := bufio.NewScanner(resp.Body)
	sc.Buffer(nil, 4<<20)
	for sc.Scan() {
		data, ok := strings.CutPrefix(sc.Text(), "data:")
		if !ok {
			continue
		}
		res.Data = append(res.Data, strings.TrimSpace(data))
		res.At = append(res.At, time.Since(start))
		if len(res.Data) == stopAfter {
			return res // the deferred cancel disconnects
		}
	}
	res.Err = sc.Err()
	return res
}
