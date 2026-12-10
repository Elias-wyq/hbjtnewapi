package controller

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/relaykit/dto"
	"github.com/QuantumNous/new-api/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestParseUpstreamModelCapabilities(t *testing.T) {
	models, err := parseUpstreamCapabilities([]byte(`{
	  "data": [
	    {"id":"deployment","max_model_len":71680,
	     "max_output_tokens":8192,"input_modalities":["text","image"],
	     "output_modalities":["text"],
	     "reasoning_effort":{"supported":true,"levels":["low","high"]}},
	    {"id":"unknown"},
	    {"id":"bad","context_length":-1,"max_output_tokens":12.5},
	    {"id":"nested","architecture":{"input_modalities":["text"]},
	     "top_provider":{"context_length":32768,"max_completion_tokens":4096},
	     "supported_parameters":["reasoning_effort"]}
	  ]
	}`))
	require.NoError(t, err)
	require.EqualValues(t, 71680, *models["deployment"].ContextLength)
	require.EqualValues(t, 8192, *models["deployment"].MaxOutputTokens)
	require.Equal(t, []string{"text", "image"}, models["deployment"].InputModalities)
	require.True(t, *models["deployment"].ReasoningEffort.Supported)
	require.Equal(t, []string{"low", "high"}, models["deployment"].ReasoningEffort.Levels)
	require.Nil(t, models["unknown"].ContextLength)
	require.Nil(t, models["unknown"].InputModalities)
	require.Nil(t, models["unknown"].ReasoningEffort.Supported)
	require.Nil(t, models["bad"].ContextLength)
	require.Nil(t, models["bad"].MaxOutputTokens)
	require.EqualValues(t, 32768, *models["nested"].ContextLength)
	require.EqualValues(t, 4096, *models["nested"].MaxOutputTokens)
	require.True(t, *models["nested"].ReasoningEffort.Supported)
}

func TestAggregateModelCapabilities(t *testing.T) {
	long, short := int64(262144), int64(71680)
	yes := true
	values := []modelCapabilityValues{
		{ContextLength: &long, InputModalities: []string{"text", "image"},
			ReasoningEffort: modelReasoningEffort{Supported: &yes, Levels: []string{"low", "high"}}},
		{ContextLength: &short, InputModalities: []string{"text"},
			ReasoningEffort: modelReasoningEffort{Supported: &yes, Levels: []string{"low"}}},
	}
	merged := aggregateModelCapabilities(values)
	require.EqualValues(t, short, *merged.ContextLength)
	require.Equal(t, []string{"text"}, merged.InputModalities)
	require.Equal(t, []string{"low"}, merged.ReasoningEffort.Levels)
	values = append(values, modelCapabilityValues{})
	merged = aggregateModelCapabilities(values)
	require.Nil(t, merged.ContextLength)
	require.Nil(t, merged.InputModalities)
	require.Nil(t, merged.ReasoningEffort.Supported)
}

func TestCapabilitiesCacheAndConfigurationInvalidation(t *testing.T) {
	service.InitHttpClient()
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		require.Equal(t, "/v1/models", r.URL.Path)
		require.Equal(t, "Bearer private-channel-key", r.Header.Get("Authorization"))
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"data":[{"id":"upstream-model","max_model_len":71680}]}`))
	}))
	defer server.Close()
	channel := &model.Channel{
		Id: 999991, Type: constant.ChannelTypeOpenAI, Key: "private-channel-key",
		BaseURL: common.GetPointer(server.URL), Models: "public-alias",
	}
	ctx := context.Background()
	first := cachedChannelCapabilities(ctx, channel)
	require.Empty(t, first.Reason)
	require.EqualValues(t, 71680, *first.Models["upstream-model"].ContextLength)
	second := cachedChannelCapabilities(ctx, channel)
	require.Equal(t, first.CheckedAt, second.CheckedAt)
	require.EqualValues(t, 1, calls.Load())
	channel.Models = "changed-alias"
	require.Empty(t, cachedChannelCapabilities(ctx, channel).Reason)
	require.EqualValues(t, 2, calls.Load())
}

func TestCapabilitiesFailuresDoNotExposeUpstreamDetails(t *testing.T) {
	service.InitHttpClient()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusForbidden)
		_, _ = w.Write([]byte("private endpoint and credentials"))
	}))
	defer server.Close()
	channel := &model.Channel{
		Id: 999992, Type: constant.ChannelTypeOpenAI, Key: "private-key",
		BaseURL: common.GetPointer(server.URL),
	}
	result := fetchChannelCapabilities(context.Background(), channel)
	require.Equal(t, "upstream_http_403", result.Reason)
	payload, err := common.Marshal(result)
	require.NoError(t, err)
	require.NotContains(t, string(payload), server.URL)
	require.NotContains(t, string(payload), "private")
	ctx, cancel := context.WithTimeout(context.Background(), time.Nanosecond)
	defer cancel()
	require.NotEmpty(t, fetchChannelCapabilities(ctx, channel).Reason)
}

func TestOpenAIModelCapabilityFieldsPreserveExistingResponse(t *testing.T) {
	value := openAIModelWithCapabilities{
		OpenAIModels: dto.OpenAIModels{Id: "public-alias", Object: "model", Created: 123, OwnedBy: "custom"},
	}
	payload, err := common.Marshal(value)
	require.NoError(t, err)
	require.Contains(t, string(payload), `"id":"public-alias"`)
	require.Contains(t, string(payload), `"context_length":null`)
	require.Contains(t, string(payload), `"max_output_tokens":null`)
	require.Contains(t, string(payload), `"input_modalities":null`)
	require.NotContains(t, string(payload), "private")
}

func TestModelCapabilitiesRespectGroupsAndAliases(t *testing.T) {
	service.InitHttpClient()
	db := setupModelListControllerTestDB(t)
	allowed := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"data":[
			{"id":"deployment-a","max_model_len":262144},
			{"id":"deployment-b","max_model_len":71680}
		]}`))
	}))
	defer allowed.Close()
	var privateCalls atomic.Int32
	private := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		privateCalls.Add(1)
		_, _ = w.Write([]byte(`{"data":[{"id":"private-model","max_model_len":10}]}`))
	}))
	defer private.Close()
	for index, deployment := range []string{"deployment-a", "deployment-b", "private-model"} {
		id := 800001 + index
		group := "allowed"
		baseURL := allowed.URL
		if index == 2 {
			group = "private"
			baseURL = private.URL
		}
		mapping, err := common.Marshal(map[string]string{"public-alias": deployment})
		require.NoError(t, err)
		channel := model.Channel{
			Id: id, Type: constant.ChannelTypeOpenAI, Key: "test-key",
			Status: common.ChannelStatusEnabled, BaseURL: &baseURL,
			Models: "public-alias", Group: group, ModelMapping: common.GetPointer(string(mapping)),
		}
		require.NoError(t, db.Create(&channel).Error)
		ability := model.Ability{Group: group, Model: "public-alias", ChannelId: id, Enabled: true}
		require.NoError(t, db.Create(&ability).Error)
	}
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest(http.MethodGet, "/v1/models", nil)
	result := enrichOpenAIModels(c, []dto.OpenAIModels{{Id: "public-alias", Object: "model"}}, []string{"allowed"})
	require.Len(t, result, 1)
	require.EqualValues(t, 71680, *result[0].ContextLength)
	require.Equal(t, "public-alias", result[0].Id)
	require.Equal(t, "public-alias", result[0].Name)
	require.EqualValues(t, 71680, *result[0].ContextWindow)
	require.Nil(t, result[0].MaxTokens)
	require.Nil(t, result[0].Input)
	require.Nil(t, result[0].ReasoningEfforts)
	require.EqualValues(t, 0, privateCalls.Load())
	payload, err := common.Marshal(result)
	require.NoError(t, err)
	require.NotContains(t, string(payload), "deployment-a")
	require.NotContains(t, string(payload), "private-model")
}
