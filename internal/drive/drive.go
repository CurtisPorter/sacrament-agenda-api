// Package drive uploads generated program files to Google Drive.
package drive

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/textproto"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

const (
	defaultAPIBaseURL = "https://www.googleapis.com"
	defaultTokenURL   = "https://oauth2.googleapis.com/token"
)

// UploadedFile describes a file stored in Google Drive.
type UploadedFile struct {
	Name string `json:"name" doc:"Name of the file in Google Drive"`
	ID   string `json:"id" doc:"Google Drive file ID"`
	Link string `json:"link,omitempty" doc:"Link to view the file in Google Drive"`
}

// File is a file to upload.
type File struct {
	Name        string
	ContentType string
	Data        []byte
}

// Client uploads files to a Google Drive folder using a user OAuth refresh token.
type Client struct {
	ClientID     string
	ClientSecret string
	RefreshToken string
	FolderID     string

	// APIBaseURL and TokenURL are configurable for tests.
	APIBaseURL string
	TokenURL   string

	HTTP *http.Client

	mu               sync.Mutex
	accessTokenValue string
	accessTokenExp   time.Time
}

// New builds a Client with default Google endpoints and a request timeout.
func New(clientID, clientSecret, refreshToken, folderID string) *Client {
	return &Client{
		ClientID:     clientID,
		ClientSecret: clientSecret,
		RefreshToken: refreshToken,
		FolderID:     folderID,
		APIBaseURL:   defaultAPIBaseURL,
		TokenURL:     defaultTokenURL,
		HTTP:         &http.Client{Timeout: 30 * time.Second},
	}
}

// SyncProgram reads the saved .docx file for date (and its companion .pdf, if
// present) and uploads them to the configured Google Drive folder. JSON
// program files are not uploaded. Existing files with the same name in that
// folder are updated instead of duplicated.
func (c *Client) SyncProgram(ctx context.Context, date, docxPath string) ([]UploadedFile, error) {
	docx, err := os.ReadFile(docxPath)
	if err != nil {
		return nil, fmt.Errorf("read docx for upload: %w", err)
	}
	files := []File{
		{Name: date + ".docx", ContentType: "application/vnd.openxmlformats-officedocument.wordprocessingml.document", Data: docx},
	}
	pdfPath := strings.TrimSuffix(docxPath, filepath.Ext(docxPath)) + ".pdf"
	if pdf, err := os.ReadFile(pdfPath); err == nil {
		files = append(files, File{Name: date + ".pdf", ContentType: "application/pdf", Data: pdf})
	} else if !os.IsNotExist(err) {
		return nil, fmt.Errorf("read pdf for upload: %w", err)
	}
	return c.UploadFiles(ctx, files)
}

// UploadFiles uploads each file into the configured folder, updating any
// existing file in that folder with the same name.
func (c *Client) UploadFiles(ctx context.Context, files []File) ([]UploadedFile, error) {
	token, err := c.accessToken(ctx)
	if err != nil {
		return nil, err
	}

	uploaded := make([]UploadedFile, 0, len(files))
	for _, f := range files {
		result, err := c.upsert(ctx, token, f)
		if err != nil {
			return uploaded, fmt.Errorf("upload %s: %w", f.Name, err)
		}
		uploaded = append(uploaded, result)
	}
	return uploaded, nil
}

func (c *Client) accessToken(ctx context.Context) (string, error) {
	c.mu.Lock()
	defer c.mu.Unlock()

	if c.accessTokenValue != "" && time.Now().Before(c.accessTokenExp) {
		return c.accessTokenValue, nil
	}

	form := url.Values{}
	form.Set("grant_type", "refresh_token")
	form.Set("client_id", c.ClientID)
	form.Set("client_secret", c.ClientSecret)
	form.Set("refresh_token", c.RefreshToken)

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.TokenURL, strings.NewReader(form.Encode()))
	if err != nil {
		return "", fmt.Errorf("create google token request: %w", err)
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	resp, err := c.HTTP.Do(req)
	if err != nil {
		return "", fmt.Errorf("request google access token: %w", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return "", fmt.Errorf("read google token response: %w", err)
	}

	var payload struct {
		AccessToken      string `json:"access_token"`
		ExpiresIn        int    `json:"expires_in"`
		Error            string `json:"error"`
		ErrorDescription string `json:"error_description"`
	}
	if err := json.Unmarshal(body, &payload); err != nil {
		return "", fmt.Errorf("decode google token response (HTTP %d): %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		msg := payload.Error
		if payload.ErrorDescription != "" {
			if msg != "" {
				msg += ": " + payload.ErrorDescription
			} else {
				msg = payload.ErrorDescription
			}
		}
		if msg == "" {
			msg = strings.TrimSpace(string(body))
		}
		return "", fmt.Errorf("google token endpoint returned HTTP %d: %s", resp.StatusCode, msg)
	}
	if payload.AccessToken == "" {
		return "", fmt.Errorf("google token response did not include an access_token")
	}

	ttl := time.Duration(payload.ExpiresIn) * time.Second
	if ttl <= 0 {
		ttl = 5 * time.Minute
	}
	margin := time.Minute
	if ttl <= 2*margin {
		margin = ttl / 2
	}
	c.accessTokenValue = payload.AccessToken
	c.accessTokenExp = time.Now().Add(ttl - margin)
	return payload.AccessToken, nil
}

func (c *Client) upsert(ctx context.Context, token string, f File) (UploadedFile, error) {
	existingID, err := c.findFile(ctx, token, f.Name)
	if err != nil {
		return UploadedFile{}, err
	}
	if existingID != "" {
		return c.updateFile(ctx, token, existingID, f)
	}
	return c.createFile(ctx, token, f)
}

func (c *Client) findFile(ctx context.Context, token, name string) (string, error) {
	q := fmt.Sprintf("name = '%s' and '%s' in parents and trashed = false", escapeQuery(name), escapeQuery(c.FolderID))
	params := url.Values{}
	params.Set("q", q)
	params.Set("fields", "files(id,name)")
	params.Set("pageSize", "10")
	params.Set("supportsAllDrives", "true")
	params.Set("includeItemsFromAllDrives", "true")

	endpoint := strings.TrimRight(c.APIBaseURL, "/") + "/drive/v3/files?" + params.Encode()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return "", fmt.Errorf("create drive search request: %w", err)
	}
	req.Header.Set("Authorization", "Bearer "+token)

	resp, err := c.HTTP.Do(req)
	if err != nil {
		return "", fmt.Errorf("search google drive: %w", err)
	}
	defer resp.Body.Close()
	body, err := readLimited(resp.Body)
	if err != nil {
		return "", fmt.Errorf("read drive search response: %w", err)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", fmt.Errorf("google drive search returned HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}

	var result struct {
		Files []struct {
			ID string `json:"id"`
		} `json:"files"`
	}
	if err := json.Unmarshal(body, &result); err != nil {
		return "", fmt.Errorf("decode drive search response: %w", err)
	}
	if len(result.Files) == 0 {
		return "", nil
	}
	return result.Files[0].ID, nil
}

func (c *Client) updateFile(ctx context.Context, token, id string, f File) (UploadedFile, error) {
	params := url.Values{}
	params.Set("uploadType", "media")
	params.Set("supportsAllDrives", "true")
	params.Set("fields", "id,name,webViewLink")

	endpoint := strings.TrimRight(c.APIBaseURL, "/") + "/upload/drive/v3/files/" + url.PathEscape(id) + "?" + params.Encode()
	req, err := http.NewRequestWithContext(ctx, http.MethodPatch, endpoint, bytes.NewReader(f.Data))
	if err != nil {
		return UploadedFile{}, fmt.Errorf("create drive update request: %w", err)
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", f.ContentType)

	resp, err := c.HTTP.Do(req)
	if err != nil {
		return UploadedFile{}, fmt.Errorf("update google drive file: %w", err)
	}
	defer resp.Body.Close()
	return parseUploadResponse(resp, "update")
}

func (c *Client) createFile(ctx context.Context, token string, f File) (UploadedFile, error) {
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)

	meta, err := json.Marshal(map[string]any{
		"name":    f.Name,
		"parents": []string{c.FolderID},
	})
	if err != nil {
		return UploadedFile{}, fmt.Errorf("encode drive metadata: %w", err)
	}
	metaHeader := make(textproto.MIMEHeader)
	metaHeader.Set("Content-Type", "application/json; charset=UTF-8")
	part, err := mw.CreatePart(metaHeader)
	if err != nil {
		return UploadedFile{}, fmt.Errorf("create drive metadata part: %w", err)
	}
	if _, err := part.Write(meta); err != nil {
		return UploadedFile{}, fmt.Errorf("write drive metadata: %w", err)
	}

	mediaHeader := make(textproto.MIMEHeader)
	mediaHeader.Set("Content-Type", f.ContentType)
	part, err = mw.CreatePart(mediaHeader)
	if err != nil {
		return UploadedFile{}, fmt.Errorf("create drive media part: %w", err)
	}
	if _, err := part.Write(f.Data); err != nil {
		return UploadedFile{}, fmt.Errorf("write drive media: %w", err)
	}
	if err := mw.Close(); err != nil {
		return UploadedFile{}, fmt.Errorf("close drive upload: %w", err)
	}

	params := url.Values{}
	params.Set("uploadType", "multipart")
	params.Set("supportsAllDrives", "true")
	params.Set("fields", "id,name,webViewLink")

	endpoint := strings.TrimRight(c.APIBaseURL, "/") + "/upload/drive/v3/files?" + params.Encode()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, &buf)
	if err != nil {
		return UploadedFile{}, fmt.Errorf("create drive upload request: %w", err)
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "multipart/related; boundary="+mw.Boundary())

	resp, err := c.HTTP.Do(req)
	if err != nil {
		return UploadedFile{}, fmt.Errorf("create google drive file: %w", err)
	}
	defer resp.Body.Close()
	return parseUploadResponse(resp, "create")
}

func parseUploadResponse(resp *http.Response, action string) (UploadedFile, error) {
	body, err := readLimited(resp.Body)
	if err != nil {
		return UploadedFile{}, fmt.Errorf("read drive %s response: %w", action, err)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return UploadedFile{}, fmt.Errorf("google drive %s returned HTTP %d: %s", action, resp.StatusCode, strings.TrimSpace(string(body)))
	}
	var result struct {
		ID          string `json:"id"`
		Name        string `json:"name"`
		WebViewLink string `json:"webViewLink"`
	}
	if err := json.Unmarshal(body, &result); err != nil {
		return UploadedFile{}, fmt.Errorf("decode drive %s response: %w", action, err)
	}
	if result.ID == "" {
		return UploadedFile{}, fmt.Errorf("google drive %s response did not include a file id", action)
	}
	return UploadedFile{Name: result.Name, ID: result.ID, Link: result.WebViewLink}, nil
}

func readLimited(r io.Reader) ([]byte, error) {
	return io.ReadAll(io.LimitReader(r, 1<<20))
}

func escapeQuery(s string) string {
	s = strings.ReplaceAll(s, `\`, `\\`)
	return strings.ReplaceAll(s, `'`, `\'`)
}
