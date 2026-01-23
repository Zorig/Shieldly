package main

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"net/http"
	"os"
	"time"
)

func main() {
	var (
		baseURL  = flag.String("url", "http://localhost:8080", "API base URL")
		apiKey   = flag.String("api-key", "", "Admin API key")
		cmd      = flag.String("cmd", "list", "Command: list|create|revoke|rotate|tenant-get|tenant-set")
		name     = flag.String("name", "", "API key name (create)")
		role     = flag.String("role", "reader", "API key role (create)")
		expires  = flag.String("expires", "", "Expiry time RFC3339 (create)")
		id       = flag.String("id", "", "API key id (revoke/rotate)")
		maxFiles = flag.Int("max-files", 0, "Tenant max files per day (tenant-set)")
		maxBytes = flag.Int64("max-bytes", 0, "Tenant max bytes per day (tenant-set)")
	)
	flag.Parse()

	if *apiKey == "" {
		fmt.Fprintln(os.Stderr, "api-key is required")
		os.Exit(1)
	}

	switch *cmd {
	case "list":
		must(listKeys(*baseURL, *apiKey))
	case "create":
		must(createKey(*baseURL, *apiKey, *name, *role, *expires))
	case "revoke":
		must(revokeKey(*baseURL, *apiKey, *id))
	case "rotate":
		must(rotateKey(*baseURL, *apiKey, *id))
	case "tenant-get":
		must(tenantGet(*baseURL, *apiKey))
	case "tenant-set":
		must(tenantSet(*baseURL, *apiKey, *maxFiles, *maxBytes))
	default:
		fmt.Fprintln(os.Stderr, "unknown cmd")
		os.Exit(1)
	}
}

func listKeys(baseURL, apiKey string) error {
	url := baseURL + "/v1/api-keys"
	resp, err := doRequest(http.MethodGet, url, apiKey, nil)
	if err != nil {
		return err
	}
	return printResponse(resp)
}

func createKey(baseURL, apiKey, name, role, expires string) error {
	body := map[string]any{"role": role}
	if name != "" {
		body["name"] = name
	}
	if expires != "" {
		body["expires_at"] = expires
	}
	url := baseURL + "/v1/api-keys"
	resp, err := doRequest(http.MethodPost, url, apiKey, body)
	if err != nil {
		return err
	}
	return printResponse(resp)
}

func revokeKey(baseURL, apiKey, id string) error {
	if id == "" {
		return fmt.Errorf("id is required")
	}
	url := baseURL + "/v1/api-keys/" + id
	resp, err := doRequest(http.MethodDelete, url, apiKey, nil)
	if err != nil {
		return err
	}
	return printResponse(resp)
}

func rotateKey(baseURL, apiKey, id string) error {
	if id == "" {
		return fmt.Errorf("id is required")
	}
	url := baseURL + "/v1/api-keys/" + id + "/rotate"
	resp, err := doRequest(http.MethodPost, url, apiKey, nil)
	if err != nil {
		return err
	}
	return printResponse(resp)
}

func tenantGet(baseURL, apiKey string) error {
	url := baseURL + "/v1/tenant"
	resp, err := doRequest(http.MethodGet, url, apiKey, nil)
	if err != nil {
		return err
	}
	return printResponse(resp)
}

func tenantSet(baseURL, apiKey string, maxFiles int, maxBytes int64) error {
	if maxFiles <= 0 && maxBytes <= 0 {
		return fmt.Errorf("max-files or max-bytes is required")
	}
	body := map[string]any{}
	if maxFiles > 0 {
		body["max_files_per_day"] = maxFiles
	}
	if maxBytes > 0 {
		body["max_bytes_per_day"] = maxBytes
	}
	url := baseURL + "/v1/tenant"
	resp, err := doRequest(http.MethodPatch, url, apiKey, body)
	if err != nil {
		return err
	}
	return printResponse(resp)
}

func doRequest(method, url, apiKey string, body any) (*http.Response, error) {
	var buf bytes.Buffer
	if body != nil {
		if err := json.NewEncoder(&buf).Encode(body); err != nil {
			return nil, err
		}
	}
	req, err := http.NewRequest(method, url, &buf)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-API-Key", apiKey)

	client := &http.Client{Timeout: 10 * time.Second}
	return client.Do(req)
}

func printResponse(resp *http.Response) error {
	defer resp.Body.Close()
	_, err := os.Stdout.ReadFrom(resp.Body)
	if err != nil {
		return err
	}
	if resp.StatusCode >= 400 {
		return fmt.Errorf("request failed: %s", resp.Status)
	}
	return nil
}

func must(err error) {
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
