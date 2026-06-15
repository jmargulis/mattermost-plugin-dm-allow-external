package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/plugin/plugintest"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

const (
	testSenderID    = "sender-user-id"
	testRecipientID = "recipient-user-id"
	testChannelID   = "direct-channel-id"
	testCacheKey    = cacheKeyPrefix + testSenderID + "_" + testRecipientID
)

func newTestPlugin(cfg *configuration) (*Plugin, *plugintest.API) {
	api := &plugintest.API{}
	p := &Plugin{}
	p.SetAPI(api)
	p.setConfiguration(cfg)
	return p, api
}

func makeDMPost() *model.Post {
	return &model.Post{UserId: testSenderID, ChannelId: testChannelID}
}

func makeDMChannel() *model.Channel {
	return &model.Channel{Id: testChannelID, Type: model.ChannelTypeDirect}
}

func makeDMMembers() model.ChannelMembers {
	return model.ChannelMembers{
		{UserId: testSenderID},
		{UserId: testRecipientID},
	}
}

func encodedCache(allowed bool) []byte {
	b, _ := json.Marshal(cachedResult{Allowed: allowed})
	return b
}

// setupDMChannel sets up the common GetChannel + GetChannelMembers mock calls for DM tests.
func setupDMChannel(api *plugintest.API) {
	api.On("GetChannel", testChannelID).Return(makeDMChannel(), nil)
	api.On("GetChannelMembers", testChannelID, 0, 2).Return(makeDMMembers(), nil)
}

func TestMessageWillBePosted_NonDMChannel(t *testing.T) {
	p, api := newTestPlugin(&configuration{URL: "http://example.com"})
	api.On("GetChannel", testChannelID).Return(&model.Channel{Type: model.ChannelTypeOpen}, nil)

	post := makeDMPost()
	result, msg := p.MessageWillBePosted(nil, post)

	assert.Equal(t, post, result)
	assert.Empty(t, msg)
	api.AssertExpectations(t)
}

func TestMessageWillBePosted_EmptyURL(t *testing.T) {
	p, api := newTestPlugin(&configuration{URL: ""})
	setupDMChannel(api)

	post := makeDMPost()
	result, msg := p.MessageWillBePosted(nil, post)

	assert.Equal(t, post, result)
	assert.Empty(t, msg)
	api.AssertExpectations(t)
}

func TestMessageWillBePosted_GetChannelError(t *testing.T) {
	p, api := newTestPlugin(&configuration{URL: "http://example.com"})
	api.On("GetChannel", testChannelID).Return(nil, model.NewAppError("test", "test.error", nil, "", http.StatusInternalServerError))
	api.On("LogError", mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything)

	post := makeDMPost()
	result, msg := p.MessageWillBePosted(nil, post)

	assert.Equal(t, post, result)
	assert.Empty(t, msg)
	api.AssertExpectations(t)
}

func TestMessageWillBePosted_GetChannelMembersError(t *testing.T) {
	p, api := newTestPlugin(&configuration{URL: "http://example.com"})
	api.On("GetChannel", testChannelID).Return(makeDMChannel(), nil)
	api.On("GetChannelMembers", testChannelID, 0, 2).Return(nil, model.NewAppError("test", "test.error", nil, "", http.StatusInternalServerError))
	api.On("LogError", mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything)

	post := makeDMPost()
	result, msg := p.MessageWillBePosted(nil, post)

	assert.Equal(t, post, result)
	assert.Empty(t, msg)
	api.AssertExpectations(t)
}

func TestMessageWillBePosted_NoRecipient(t *testing.T) {
	p, api := newTestPlugin(&configuration{URL: "http://example.com"})
	api.On("GetChannel", testChannelID).Return(makeDMChannel(), nil)
	api.On("GetChannelMembers", testChannelID, 0, 2).Return(model.ChannelMembers{{UserId: testSenderID}}, nil)

	post := makeDMPost()
	result, msg := p.MessageWillBePosted(nil, post)

	assert.Equal(t, post, result)
	assert.Empty(t, msg)
	api.AssertExpectations(t)
}

func TestMessageWillBePosted_CacheAllowed(t *testing.T) {
	p, api := newTestPlugin(&configuration{URL: "http://example.com", RejectionMessage: "no"})
	setupDMChannel(api)
	api.On("KVGet", testCacheKey).Return(encodedCache(true), nil)

	post := makeDMPost()
	result, msg := p.MessageWillBePosted(nil, post)

	assert.Equal(t, post, result)
	assert.Empty(t, msg)
	api.AssertExpectations(t)
}

func TestMessageWillBePosted_CacheDenied(t *testing.T) {
	p, api := newTestPlugin(&configuration{URL: "http://example.com", RejectionMessage: "no DMs"})
	setupDMChannel(api)
	api.On("KVGet", testCacheKey).Return(encodedCache(false), nil)

	result, msg := p.MessageWillBePosted(nil, makeDMPost())

	assert.Nil(t, result)
	assert.Equal(t, "no DMs", msg)
	api.AssertExpectations(t)
}

func TestMessageWillBePosted_APIAllows(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(dmCheckResponse{Allowed: true, CacheSeconds: 60})
	}))
	defer srv.Close()

	p, api := newTestPlugin(&configuration{URL: srv.URL, RejectionMessage: "no"})
	setupDMChannel(api)
	api.On("KVGet", testCacheKey).Return([]byte(nil), (*model.AppError)(nil))
	api.On("KVSetWithExpiry", testCacheKey, mock.Anything, int64(60)).Return(nil)

	post := makeDMPost()
	result, msg := p.MessageWillBePosted(nil, post)

	assert.Equal(t, post, result)
	assert.Empty(t, msg)
	api.AssertExpectations(t)
}

func TestMessageWillBePosted_APIDenies(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(dmCheckResponse{Allowed: false, CacheSeconds: 60})
	}))
	defer srv.Close()

	p, api := newTestPlugin(&configuration{URL: srv.URL, RejectionMessage: "no DMs"})
	setupDMChannel(api)
	api.On("KVGet", testCacheKey).Return([]byte(nil), (*model.AppError)(nil))
	api.On("KVSetWithExpiry", testCacheKey, mock.Anything, int64(60)).Return(nil)

	result, msg := p.MessageWillBePosted(nil, makeDMPost())

	assert.Nil(t, result)
	assert.Equal(t, "no DMs", msg)
	api.AssertExpectations(t)
}

func TestMessageWillBePosted_APIFailureAllowOnFailure(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "server error", http.StatusInternalServerError)
	}))
	defer srv.Close()

	p, api := newTestPlugin(&configuration{URL: srv.URL, RejectionMessage: "no", AllowOnFailure: true})
	setupDMChannel(api)
	api.On("KVGet", testCacheKey).Return([]byte(nil), (*model.AppError)(nil))
	api.On("LogError", mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything)

	post := makeDMPost()
	result, msg := p.MessageWillBePosted(nil, post)

	assert.Equal(t, post, result)
	assert.Empty(t, msg)
	api.AssertExpectations(t)
}

func TestMessageWillBePosted_APIFailureDenyOnFailure(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "server error", http.StatusInternalServerError)
	}))
	defer srv.Close()

	p, api := newTestPlugin(&configuration{URL: srv.URL, RejectionMessage: "no DMs", AllowOnFailure: false})
	setupDMChannel(api)
	api.On("KVGet", testCacheKey).Return([]byte(nil), (*model.AppError)(nil))
	api.On("LogError", mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything)

	result, msg := p.MessageWillBePosted(nil, makeDMPost())

	assert.Nil(t, result)
	assert.Equal(t, "no DMs", msg)
	api.AssertExpectations(t)
}

func TestCheckExternalAPI_Allowed(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, http.MethodPost, r.Method)
		assert.Equal(t, "application/json", r.Header.Get("Content-Type"))

		var req dmCheckRequest
		require.NoError(t, json.NewDecoder(r.Body).Decode(&req))
		assert.Equal(t, testSenderID, req.SenderID)
		assert.Equal(t, testRecipientID, req.RecipientID)

		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(dmCheckResponse{Allowed: true, CacheSeconds: 120})
	}))
	defer srv.Close()

	p := &Plugin{}
	allowed, cacheSeconds, err := p.checkExternalAPI(&configuration{URL: srv.URL}, testSenderID, testRecipientID)

	require.NoError(t, err)
	assert.True(t, allowed)
	assert.Equal(t, 120, cacheSeconds)
}

func TestCheckExternalAPI_Denied(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(dmCheckResponse{Allowed: false, CacheSeconds: 60})
	}))
	defer srv.Close()

	p := &Plugin{}
	allowed, _, err := p.checkExternalAPI(&configuration{URL: srv.URL}, testSenderID, testRecipientID)

	require.NoError(t, err)
	assert.False(t, allowed)
}

func TestCheckExternalAPI_Non200Error(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "internal error", http.StatusInternalServerError)
	}))
	defer srv.Close()

	p := &Plugin{}
	_, _, err := p.checkExternalAPI(&configuration{URL: srv.URL}, testSenderID, testRecipientID)

	assert.Error(t, err)
	assert.Contains(t, err.Error(), "500")
}

func TestCheckExternalAPI_SendsAuthHeader(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "Bearer my-secret-token", r.Header.Get("Authorization"))
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(dmCheckResponse{Allowed: true, CacheSeconds: 60})
	}))
	defer srv.Close()

	p := &Plugin{}
	cfg := &configuration{URL: srv.URL, UseAuth: true, AuthToken: "my-secret-token"}
	_, _, err := p.checkExternalAPI(cfg, testSenderID, testRecipientID)

	require.NoError(t, err)
}

func TestCheckExternalAPI_OmitsAuthHeaderWhenDisabled(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Empty(t, r.Header.Get("Authorization"))
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(dmCheckResponse{Allowed: true, CacheSeconds: 60})
	}))
	defer srv.Close()

	p := &Plugin{}
	cfg := &configuration{URL: srv.URL, UseAuth: false, AuthToken: "should-not-appear"}
	_, _, err := p.checkExternalAPI(cfg, testSenderID, testRecipientID)

	require.NoError(t, err)
}

func TestCheckExternalAPI_DefaultCacheSecondsWhenZero(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(dmCheckResponse{Allowed: true, CacheSeconds: 0})
	}))
	defer srv.Close()

	p := &Plugin{}
	_, cacheSeconds, err := p.checkExternalAPI(&configuration{URL: srv.URL}, testSenderID, testRecipientID)

	require.NoError(t, err)
	assert.Equal(t, defaultCacheSeconds, cacheSeconds)
}

func TestCheckExternalAPI_InvalidJSONResponse(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("not valid json"))
	}))
	defer srv.Close()

	p := &Plugin{}
	_, _, err := p.checkExternalAPI(&configuration{URL: srv.URL}, testSenderID, testRecipientID)

	assert.Error(t, err)
}

func TestCheckExternalAPI_ConnectionError(t *testing.T) {
	p := &Plugin{}
	_, _, err := p.checkExternalAPI(&configuration{URL: "http://127.0.0.1:1"}, testSenderID, testRecipientID)

	assert.Error(t, err)
}
