// Package tlwpa4220 provides a client for interacting with the TP-Link TL-WPA4220 device.
package tlwpa4220

import (
	"context"
	"crypto/md5" //nolint:gosec
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
)

// ErrDeviceTimeout is returned when the device answers success=false with
// errorcode="timeout", which it does while the embedded web server is busy
// (typically while negotiating with a paired powerline adapter).
var ErrDeviceTimeout = errors.New("device request timed out")

// operationParam is the request parameter used to select the device operation.
const operationParam = "operation"

// Client holds the connection details for the TL-WPA4220 device.
type Client struct {
	Username string
	Password string
	IP       string
}

func md5hash(text string) string {
	hash := md5.Sum([]byte(text)) //nolint:gosec
	return hex.EncodeToString(hash[:])
}

func (c Client) authCookie() string {
	auth := "Basic " + c.Username + ":" + md5hash(c.Password)
	return "Authorization=" + auth
}

// responseError converts an API envelope with success=false into an error.
// The device answers HTTP 200 for failed operations, so the body has to be
// inspected: an empty success response is not a valid statistics sample.
func responseError(endpoint string, success bool, errorcode string) error {
	if success {
		return nil
	}

	if errorcode == "timeout" {
		return fmt.Errorf("%s: %w", endpoint, ErrDeviceTimeout)
	}

	if errorcode == "" {
		return fmt.Errorf("%s: device reported success=false", endpoint)
	}

	return fmt.Errorf("%s: device reported errorcode %q", endpoint, errorcode)
}

func (c Client) request(path string, values url.Values, data any) error {
	body := strings.NewReader(values.Encode())

	rawURL := fmt.Sprintf("http://%s/%s", c.IP, path)
	req, err := http.NewRequestWithContext(context.Background(), http.MethodPost, rawURL, body)
	if err != nil {
		return err
	}

	req.Header.Set("Cookie", c.authCookie())
	req.Header.Set("Referer", fmt.Sprintf("http://%s/", c.IP))
	req.Header.Set("User-Agent", "Mozilla/5.0")
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("request failed with status code %d", resp.StatusCode)
	}

	if data != nil {
		respBody, err := io.ReadAll(resp.Body)
		if err != nil {
			return err
		}
		err = json.Unmarshal(respBody, data)
		if err != nil {
			return err
		}
	}

	return nil
}
