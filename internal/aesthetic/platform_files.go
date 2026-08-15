package aesthetic

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

type accessTokenKey struct{}

func WithAccessToken(ctx context.Context, token string) context.Context {
	return context.WithValue(ctx, accessTokenKey{}, strings.TrimSpace(token))
}

type RemotePlatformFileClient struct {
	baseURL      string
	serviceToken string
	client       *http.Client
}

func NewRemotePlatformFileClient(platformURL, serviceToken string) (*RemotePlatformFileClient, error) {
	parsed, err := url.Parse(strings.TrimSpace(platformURL))
	if err != nil || parsed.Scheme == "" || parsed.Host == "" || (parsed.Scheme != "http" && parsed.Scheme != "https") {
		return nil, errors.New("platform URL must be an absolute HTTP URL")
	}
	return &RemotePlatformFileClient{
		baseURL: parsed.Scheme + "://" + parsed.Host, serviceToken: strings.TrimSpace(serviceToken),
		client: &http.Client{Timeout: 5 * time.Second},
	}, nil
}

func (c *RemotePlatformFileClient) GetFileMetadata(ctx context.Context, projectID, fileID int64) (PlatformFileMetadata, error) {
	if c == nil || projectID <= 0 || fileID <= 0 {
		return PlatformFileMetadata{}, ErrFileEvidence
	}
	endpoint := c.baseURL + "/api/v1/projects/" + strconv.FormatInt(projectID, 10) + "/files/" + strconv.FormatInt(fileID, 10)
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return PlatformFileMetadata{}, err
	}
	accessToken, _ := ctx.Value(accessTokenKey{}).(string)
	if accessToken == "" {
		return PlatformFileMetadata{}, ErrFileEvidence
	}
	request.Header.Set("Authorization", "Bearer "+accessToken)
	if c.serviceToken != "" {
		request.Header.Set("X-EMIS-Service-Token", c.serviceToken)
	}
	response, err := c.client.Do(request)
	if err != nil {
		return PlatformFileMetadata{}, fmt.Errorf("get platform file metadata: %w", err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		_, _ = io.Copy(io.Discard, io.LimitReader(response.Body, 64<<10))
		return PlatformFileMetadata{}, fmt.Errorf("get platform file metadata: platform returned %s", response.Status)
	}
	var payload struct {
		Data struct {
			FileID       int64  `json:"fileId"`
			ProjectID    int64  `json:"projectId"`
			SHA256       string `json:"sha256"`
			Purpose      string `json:"purpose"`
			BusinessType string `json:"businessType"`
			BusinessID   string `json:"businessId"`
			Status       string `json:"status"`
		} `json:"data"`
	}
	if err := json.NewDecoder(io.LimitReader(response.Body, 1<<20)).Decode(&payload); err != nil {
		return PlatformFileMetadata{}, fmt.Errorf("decode platform file metadata: %w", err)
	}
	return PlatformFileMetadata{FileID: payload.Data.FileID, ProjectID: payload.Data.ProjectID, SHA256: payload.Data.SHA256, Purpose: payload.Data.Purpose, BusinessType: payload.Data.BusinessType, BusinessID: payload.Data.BusinessID, Status: payload.Data.Status}, nil
}
