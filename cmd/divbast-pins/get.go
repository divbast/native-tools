// SPDX-License-Identifier: BSD-2-Clause
// SPDX-FileCopyrightText: 2026 Aryan Ameri <github@aryan.ameri.coffee>

package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"time"
)

// defaultDelays are the waits between the tries of a request that may
// pass on a second try: three retries, 10 s, 30 s and 90 s apart, as the
// Containerfiles retry their fetches, so one dropped connection does not
// fail a run.
var defaultDelays = []time.Duration{10 * time.Second, 30 * time.Second, 90 * time.Second}

// maxBody bounds what any request reads.
const maxBody = 64 << 20

// tryTimeout bounds one try of a request.
const tryTimeout = 2 * time.Minute

// get fetches u with client, retrying after each of delays, defaultDelays
// when nil, a try that failed to connect or that the server answered with
// a 5xx or a 429. Any other answer but 200 fails at once, naming it.
func get(ctx context.Context, client *http.Client, u string, delays []time.Duration) ([]byte, error) {
	if delays == nil {
		delays = defaultDelays
	}
	for try := 0; ; try++ {
		body, retry, err := getOnce(ctx, client, u)
		if err == nil || !retry || try == len(delays) {
			return body, err
		}
		select {
		case <-ctx.Done():
			return nil, errors.Join(err, ctx.Err())
		case <-time.After(delays[try]):
		}
	}
}

func getOnce(ctx context.Context, client *http.Client, u string) (body []byte, retry bool, err error) {
	ctx, cancel := context.WithTimeout(ctx, tryTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, http.NoBody)
	if err != nil {
		return nil, false, err
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, true, fmt.Errorf("fetch %s: %w", u, err)
	}
	defer func() { _ = resp.Body.Close() }() // read-only, so nothing to lose
	if resp.StatusCode != http.StatusOK {
		retry = resp.StatusCode >= 500 || resp.StatusCode == http.StatusTooManyRequests
		return nil, retry, fmt.Errorf("fetch %s: %s", u, resp.Status)
	}
	body, err = io.ReadAll(io.LimitReader(resp.Body, maxBody+1))
	if err == nil && len(body) > maxBody {
		err = fmt.Errorf("fetch %s: more than %d bytes", u, maxBody)
	}
	if err != nil {
		return nil, true, err
	}
	return body, false, nil
}
