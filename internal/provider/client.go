package provider

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"time"
)

// client talks to one organization in Veyra.
type client struct {
	http         *http.Client
	base         string
	token        string
	agent        string
	organization string
}

type apiError struct {
	Status  int
	Message string
}

func (e *apiError) Error() string { return fmt.Sprintf("Veyra answered %d: %s", e.Status, e.Message) }

func hasStatus(err error, status int) bool {
	var e *apiError
	return errors.As(err, &e) && e.Status == status
}

// call sends body, if any, and reads the answer into out, if any. It waits when Veyra asks for fewer requests.
func (c *client) call(ctx context.Context, method, path string, body, out any) error {
	var sent []byte
	if body != nil {
		var err error
		if sent, err = json.Marshal(body); err != nil {
			return err
		}
	}
	for attempt := 1; ; attempt++ {
		req, err := http.NewRequestWithContext(ctx, method, c.base+"/api/v1"+path, bytes.NewReader(sent))
		if err != nil {
			return err
		}
		req.Header.Set("Authorization", "Bearer "+c.token)
		req.Header.Set("User-Agent", c.agent)
		if body != nil {
			req.Header.Set("Content-Type", "application/json")
		}
		res, err := c.http.Do(req)
		if err != nil {
			return err
		}
		text, err := io.ReadAll(res.Body)
		res.Body.Close()
		if err != nil {
			return err
		}
		if res.StatusCode == http.StatusTooManyRequests && attempt < 5 {
			seconds, err := strconv.Atoi(res.Header.Get("Retry-After"))
			if err != nil || seconds < 1 || seconds > 60 {
				seconds = 10
			}
			if err := sleep(ctx, time.Duration(seconds)*time.Second); err != nil {
				return err
			}
			continue
		}
		if res.StatusCode >= 300 {
			var problem struct {
				Error struct{ Message string }
			}
			if json.Unmarshal(text, &problem) != nil || problem.Error.Message == "" {
				problem.Error.Message = http.StatusText(res.StatusCode)
			}
			return &apiError{res.StatusCode, problem.Error.Message}
		}
		if out == nil {
			return nil
		}
		if err := json.Unmarshal(text, out); err != nil {
			return fmt.Errorf("%s %s did not answer with what Veyra would; check the endpoint: %w", method, path, err)
		}
		return nil
	}
}

func sleep(ctx context.Context, d time.Duration) error {
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-time.After(d):
		return nil
	}
}
