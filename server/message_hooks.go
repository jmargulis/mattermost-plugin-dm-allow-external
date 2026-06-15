package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/plugin"
)

const (
	defaultCacheSeconds = 3600
	cacheKeyPrefix      = "dmallowexternal_"
)

type dmCheckRequest struct {
	SenderID    string `json:"sender_id"`
	RecipientID string `json:"recipient_id"`
}

type dmCheckResponse struct {
	Allowed      bool `json:"allowed"`
	CacheSeconds int  `json:"cache_seconds"`
}

type cachedResult struct {
	Allowed bool `json:"allowed"`
}

// MessageWillBePosted intercepts DM posts and checks whether the sender is allowed
// to message the recipient via the configured external API.
func (p *Plugin) MessageWillBePosted(_ *plugin.Context, post *model.Post) (*model.Post, string) {
	channel, appErr := p.API.GetChannel(post.ChannelId)
	if appErr != nil {
		p.API.LogError("Failed to get channel", "channel_id", post.ChannelId, "error", appErr.Error())
		return post, ""
	}

	if channel.Type != model.ChannelTypeDirect {
		return post, ""
	}

	members, appErr := p.API.GetChannelMembers(post.ChannelId, 0, 2)
	if appErr != nil {
		p.API.LogError("Failed to get channel members", "channel_id", post.ChannelId, "error", appErr.Error())
		return post, ""
	}

	var recipientID string
	for _, member := range members {
		if member.UserId != post.UserId {
			recipientID = member.UserId
			break
		}
	}

	if recipientID == "" {
		return post, ""
	}

	cfg := p.getConfiguration()

	if cfg.URL == "" {
		return post, ""
	}

	cacheKey := fmt.Sprintf("%s%s_%s", cacheKeyPrefix, post.UserId, recipientID)

	cachedBytes, appErr := p.API.KVGet(cacheKey)
	if appErr != nil {
		p.API.LogError("Failed to read DM allow cache", "key", cacheKey, "error", appErr.Error())
	} else if cachedBytes != nil {
		var cached cachedResult
		if err := json.Unmarshal(cachedBytes, &cached); err == nil {
			if !cached.Allowed {
				return nil, cfg.RejectionMessage
			}
			return post, ""
		}
	}

	allowed, cacheSeconds, err := p.checkExternalAPI(cfg, post.UserId, recipientID)
	if err != nil {
		p.API.LogError("External DM allow API request failed", "url", cfg.URL, "error", err.Error())
		if cfg.AllowOnFailure {
			return post, ""
		}
		return nil, cfg.RejectionMessage
	}

	result := cachedResult{Allowed: allowed}
	resultBytes, _ := json.Marshal(result)
	if appErr := p.API.KVSetWithExpiry(cacheKey, resultBytes, int64(cacheSeconds)); appErr != nil {
		p.API.LogError("Failed to cache DM allow result", "key", cacheKey, "error", appErr.Error())
	}

	if !allowed {
		return nil, cfg.RejectionMessage
	}
	return post, ""
}

func (p *Plugin) checkExternalAPI(cfg *configuration, senderID, recipientID string) (bool, int, error) {
	body, err := json.Marshal(dmCheckRequest{SenderID: senderID, RecipientID: recipientID})
	if err != nil {
		return false, defaultCacheSeconds, fmt.Errorf("failed to marshal request: %w", err)
	}

	req, err := http.NewRequest(http.MethodPost, cfg.URL, bytes.NewReader(body))
	if err != nil {
		return false, defaultCacheSeconds, fmt.Errorf("failed to build request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	if cfg.UseAuth {
		req.Header.Set("Authorization", "Bearer "+cfg.AuthToken)
	}

	httpClient := &http.Client{Timeout: 10 * time.Second}
	resp, err := httpClient.Do(req)
	if err != nil {
		return false, defaultCacheSeconds, fmt.Errorf("request failed: %w", err)
	}
	defer func() {
		if err := resp.Body.Close(); err != nil {
			p.API.LogError("Failed to close response body", "error", err.Error())
		}
	}()

	respBody, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusOK {
		return false, defaultCacheSeconds, fmt.Errorf("status %d: %s", resp.StatusCode, string(respBody))
	}

	var apiResp dmCheckResponse
	if err := json.Unmarshal(respBody, &apiResp); err != nil {
		return false, defaultCacheSeconds, fmt.Errorf("failed to decode response: %w", err)
	}

	cacheSeconds := apiResp.CacheSeconds
	if cacheSeconds <= 0 {
		cacheSeconds = defaultCacheSeconds
	}

	return apiResp.Allowed, cacheSeconds, nil
}
