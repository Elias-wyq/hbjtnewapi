package controller

import (
	"context"
	"crypto/sha256"
	"fmt"
	"io"
	"net/http"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/relay/channel/advancedcustom"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	relayconstant "github.com/QuantumNous/new-api/relay/constant"
	"github.com/QuantumNous/new-api/relaykit/dto"
	"github.com/QuantumNous/new-api/relaykit/types"
	"github.com/QuantumNous/new-api/service"
	"github.com/gin-gonic/gin"
	"golang.org/x/sync/singleflight"
)

type modelReasoningEffort struct {
	Supported *bool              `json:"supported"`
	Levels    []string           `json:"levels"`
	Mappings  map[string]*string `json:"mappings,omitempty"`
}

type modelCapabilityValues struct {
	DisplayName      string               `json:"display_name,omitempty"`
	ContextLength    *int64               `json:"context_length"`
	MaxOutputTokens  *int64               `json:"max_output_tokens"`
	InputModalities  []string             `json:"input_modalities"`
	OutputModalities []string             `json:"output_modalities"`
	Capabilities     []string             `json:"capabilities"`
	ReasoningEffort  modelReasoningEffort `json:"reasoning_effort"`
}

type modelCapabilityMetadata struct {
	ManualFields   []string `json:"manual_fields,omitempty"`
	UpstreamReason string   `json:"upstream_reason,omitempty"`
	ConfiguredAt   int64    `json:"configured_at,omitempty"`

	Source      string `json:"source"`
	Status      string `json:"status"`
	Reason      string `json:"reason,omitempty"`
	CheckedAt   int64  `json:"checked_at,omitempty"`
	CacheTTL    int    `json:"cache_ttl_seconds"`
	Aggregation string `json:"aggregation"`
}

type openAIModelWithCapabilities struct {
	reportedContextLimit      *int64
	reportedOutputLimit       *int64
	reportedInputModalities   []string
	reportedOutputModalities  []string
	reportedCapabilities      []string
	reportedReasoningLevels   []string
	reportedReasoningMappings map[string]*string

	dto.OpenAIModels
	modelCapabilityValues
	Metadata         modelCapabilityMetadata `json:"capabilities_metadata"`
	Name             string                  `json:"name"`
	ContextWindow    *int64                  `json:"contextWindow"`
	MaxTokens        *int64                  `json:"maxTokens"`
	Input            []string                `json:"input"`
	ReasoningEfforts any                     `json:"reasoningEfforts"`
}

type channelCapabilitySnapshot struct {
	Models    map[string]modelCapabilityValues
	Reason    string
	CheckedAt time.Time
	ExpiresAt time.Time
}

var capabilityCache = struct {
	sync.Mutex
	entries map[string]channelCapabilitySnapshot
}{entries: make(map[string]channelCapabilitySnapshot)}

var capabilityFetches singleflight.Group
var capabilityFetchSlots = make(chan struct{}, 4)

// Only channel routes belonging to this request's already-filtered model list
// and authorized groups participate in capability discovery.
func enrichOpenAIModels(c *gin.Context, models []dto.OpenAIModels, groups []string) []openAIModelWithCapabilities {
	result := make([]openAIModelWithCapabilities, len(models))
	visible := make(map[string]bool, len(models))
	for i, item := range models {
		result[i] = openAIModelWithCapabilities{
			OpenAIModels: item,
			Metadata: modelCapabilityMetadata{
				Source: "upstream_model_list", Status: "unavailable",
				Reason: "no_available_metadata", CacheTTL: 60,
				Aggregation: "conservative_across_authorized_routes",
			},
		}
		visible[item.Id] = true
	}
	defer applyConfiguredModelCapabilities(result)
	if len(models) == 0 || c.Request == nil {
		return result
	}
	connections, err := model.GetModelConnections()
	if err != nil {
		return result
	}
	channelIDs := make(map[int]bool)
	routes := make(map[string][]int)
	for _, connection := range connections {
		if !visible[connection.Model] || !slices.Contains(groups, connection.Group) {
			continue
		}
		channelIDs[connection.ChannelId] = true
		if !slices.Contains(routes[connection.Model], connection.ChannelId) {
			routes[connection.Model] = append(routes[connection.Model], connection.ChannelId)
		}
	}
	ids := make([]int, 0, len(channelIDs))
	for id := range channelIDs {
		ids = append(ids, id)
	}
	if len(ids) == 0 {
		return result
	}
	channels, err := model.GetChannelsByIds(ids)
	if err != nil {
		return result
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), 4*time.Second)
	defer cancel()
	snapshots := make(map[int]channelCapabilitySnapshot, len(channels))
	channelByID := make(map[int]*model.Channel, len(channels))
	var mu sync.Mutex
	var pending sync.WaitGroup
	for _, channel := range channels {
		channelByID[channel.Id] = channel
		pending.Go(func() {
			snapshot := cachedChannelCapabilities(ctx, channel)
			mu.Lock()
			snapshots[channel.Id] = snapshot
			mu.Unlock()
		})
	}
	pending.Wait()
	for i := range result {
		var values []modelCapabilityValues
		reason := ""
		checkedAt := int64(0)
		sort.Ints(routes[result[i].Id])
		for _, id := range routes[result[i].Id] {
			snapshot := snapshots[id]
			if timestamp := snapshot.CheckedAt.Unix(); !snapshot.CheckedAt.IsZero() && (checkedAt == 0 || timestamp < checkedAt) {
				checkedAt = timestamp
			}
			channel := channelByID[id]
			upstreamName := result[i].Id
			if channel != nil && channel.ModelMapping != nil {
				var mapping map[string]string
				if common.Unmarshal([]byte(*channel.ModelMapping), &mapping) == nil && mapping[upstreamName] != "" {
					upstreamName = mapping[upstreamName]
				}
			}
			value, found := snapshot.Models[upstreamName]
			result[i].reportedContextLimit = minimumKnownCapabilityLimit(result[i].reportedContextLimit, value.ContextLength)
			result[i].reportedOutputLimit = minimumKnownCapabilityLimit(result[i].reportedOutputLimit, value.MaxOutputTokens)
			result[i].reportedInputModalities = intersectKnownCapabilities(result[i].reportedInputModalities, value.InputModalities)
			result[i].reportedOutputModalities = intersectKnownCapabilities(result[i].reportedOutputModalities, value.OutputModalities)
			result[i].reportedCapabilities = intersectKnownCapabilities(result[i].reportedCapabilities, value.Capabilities)
			result[i].reportedReasoningLevels = intersectKnownCapabilities(result[i].reportedReasoningLevels, value.ReasoningEffort.Levels)
			if value.ReasoningEffort.Mappings != nil {
				if result[i].reportedReasoningMappings == nil {
					result[i].reportedReasoningMappings = value.ReasoningEffort.Mappings
				} else {
					result[i].reportedReasoningMappings = intersectReasoningEffortMappings(result[i].reportedReasoningMappings, value.ReasoningEffort.Mappings)
				}
			}

			values = append(values, value)
			switch {
			case snapshot.Reason != "":
				reason = snapshot.Reason
			case !found:
				reason = "upstream_model_not_found"
			}
		}
		if len(values) == 0 {
			continue
		}
		result[i].modelCapabilityValues = aggregateModelCapabilities(values)
		result[i].Metadata.CheckedAt = checkedAt
		result[i].Metadata.Reason = reason
		value := result[i].modelCapabilityValues
		if value.ContextLength != nil || value.MaxOutputTokens != nil || value.InputModalities != nil ||
			value.OutputModalities != nil || value.Capabilities != nil || value.ReasoningEffort.Supported != nil {
			result[i].Metadata.Status = "partial"
			if reason == "" {
				result[i].Metadata.Reason = "some_fields_not_reported"
			}
			if value.ContextLength != nil && value.MaxOutputTokens != nil && value.InputModalities != nil &&
				value.OutputModalities != nil && value.ReasoningEffort.Supported != nil {
				result[i].Metadata.Status = "available"
				result[i].Metadata.Reason = ""
			}
		} else if reason == "" {
			result[i].Metadata.Reason = "upstream_fields_not_reported"
		}
	}
	return result
}

func cachedChannelCapabilities(ctx context.Context, channel *model.Channel) channelCapabilitySnapshot {
	// Include effective connection settings, credentials and model configuration
	// in the digest so an administrator's change invalidates cached metadata.
	config, err := common.Marshal([]any{
		channel.Id, channel.Type, channel.Key, channel.BaseURL, channel.Setting,
		channel.OtherSettings, channel.HeaderOverride, channel.Models, channel.ModelMapping,
	})
	if err != nil {
		return channelCapabilitySnapshot{Reason: "invalid_channel_configuration"}
	}
	key := fmt.Sprintf("%x", sha256.Sum256(config))
	capabilityCache.Lock()
	cached, exists := capabilityCache.entries[key]
	capabilityCache.Unlock()
	if exists && time.Now().Before(cached.ExpiresAt) {
		return cached
	}
	outcome := capabilityFetches.DoChan(key, func() (any, error) {
		capabilityCache.Lock()
		cached, exists := capabilityCache.entries[key]
		capabilityCache.Unlock()
		if exists && time.Now().Before(cached.ExpiresAt) {
			return cached, nil
		}
		select {
		case capabilityFetchSlots <- struct{}{}:
			defer func() { <-capabilityFetchSlots }()
		case <-ctx.Done():
			return channelCapabilitySnapshot{Reason: "upstream_metadata_timeout"}, nil
		}
		snapshot := fetchChannelCapabilities(ctx, channel)
		snapshot.CheckedAt = time.Now()
		snapshot.ExpiresAt = snapshot.CheckedAt.Add(time.Minute)
		capabilityCache.Lock()
		if len(capabilityCache.entries) >= 256 {
			for entry, value := range capabilityCache.entries {
				if time.Now().After(value.ExpiresAt) {
					delete(capabilityCache.entries, entry)
				}
			}
			if len(capabilityCache.entries) >= 256 {
				clear(capabilityCache.entries)
			}
		}
		capabilityCache.entries[key] = snapshot
		capabilityCache.Unlock()
		return snapshot, nil
	})
	select {
	case value := <-outcome:
		if snapshot, ok := value.Val.(channelCapabilitySnapshot); ok {
			return snapshot
		}
	case <-ctx.Done():
	}
	return channelCapabilitySnapshot{Reason: "upstream_metadata_timeout"}
}

func fetchChannelCapabilities(ctx context.Context, channel *model.Channel) channelCapabilitySnapshot {
	if !constant.IsAdvancedCustomChannel(channel.Type) && channel.Type != constant.ChannelTypeOpenAI {
		return channelCapabilitySnapshot{Reason: "upstream_protocol_not_supported"}
	}
	key, _, apiErr := channel.GetNextEnabledKey()
	if apiErr != nil {
		return channelCapabilitySnapshot{Reason: "upstream_credentials_unavailable"}
	}
	key = strings.TrimSpace(key)
	base := channel.GetBaseURL()
	if base == "" {
		base = constant.GetChannelBaseURL(channel.Type)
	}
	requestURL := strings.TrimRight(base, "/") + "/v1/models"
	headers, err := buildFetchModelsHeaders(channel, key)
	if err != nil {
		return channelCapabilitySnapshot{Reason: "invalid_upstream_headers"}
	}
	if constant.IsAdvancedCustomChannel(channel.Type) {
		info := &relaycommon.RelayInfo{
			RelayFormat: types.RelayFormatOpenAI, RelayMode: relayconstant.RelayModeUnknown,
			RequestURLPath: dto.AdvancedCustomModelListPath,
			ChannelMeta: &relaycommon.ChannelMeta{
				ChannelType: channel.Type, ChannelBaseUrl: base, ApiKey: key,
				ChannelOtherSettings: channel.GetOtherSettings(),
			},
		}
		adaptor := &advancedcustom.Adaptor{}
		requestURL, headers, err = adaptor.BuildModelListRequest(info)
		if err != nil {
			return channelCapabilitySnapshot{Reason: "upstream_model_list_not_configured"}
		}
		if err = applyFetchModelsHeaderOverrides(channel, key, headers); err != nil {
			return channelCapabilitySnapshot{Reason: "invalid_upstream_headers"}
		}
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, requestURL, nil)
	if err != nil {
		return channelCapabilitySnapshot{Reason: "invalid_upstream_model_list_url"}
	}
	request.Header = headers
	if host := headers.Get("Host"); host != "" {
		request.Host = host
	}
	settings := channel.GetSetting()
	client, err := service.GetHttpClientWithProxySettings(settings.Proxy, settings)
	if err != nil {
		return channelCapabilitySnapshot{Reason: "invalid_upstream_transport"}
	}
	response, err := client.Do(request)
	if err != nil {
		return channelCapabilitySnapshot{Reason: "upstream_metadata_unreachable"}
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return channelCapabilitySnapshot{Reason: fmt.Sprintf("upstream_http_%d", response.StatusCode)}
	}
	const maxMetadataBytes = 2 << 20
	body, err := io.ReadAll(io.LimitReader(response.Body, maxMetadataBytes+1))
	if err != nil || len(body) > maxMetadataBytes {
		return channelCapabilitySnapshot{Reason: "upstream_metadata_invalid"}
	}
	models, err := parseUpstreamCapabilities(body)
	if err != nil {
		return channelCapabilitySnapshot{Reason: "upstream_metadata_invalid"}
	}
	return channelCapabilitySnapshot{Models: models}
}

func parseUpstreamCapabilities(body []byte) (map[string]modelCapabilityValues, error) {
	var response struct {
		Data []map[string]any `json:"data"`
	}
	if err := common.Unmarshal(body, &response); err != nil {
		return nil, err
	}
	models := make(map[string]modelCapabilityValues)
	for _, item := range response.Data {
		id, _ := item["id"].(string)
		if id == "" {
			continue
		}
		value := modelCapabilityValues{
			ContextLength:    capabilityInteger(item, "context_length", "max_model_len", "context_window", "contextWindow"),
			MaxOutputTokens:  capabilityInteger(item, "max_output_tokens", "max_completion_tokens", "maxTokens"),
			InputModalities:  capabilityStrings(item["input_modalities"]),
			OutputModalities: capabilityStrings(item["output_modalities"]),
			Capabilities:     capabilityStrings(item["capabilities"]),
		}
		value.DisplayName, _ = item["name"].(string)
		if value.InputModalities == nil {
			value.InputModalities = capabilityStrings(item["input"])
		}
		if architecture, ok := item["architecture"].(map[string]any); ok {
			if value.InputModalities == nil {
				value.InputModalities = capabilityStrings(architecture["input_modalities"])
			}
			if value.OutputModalities == nil {
				value.OutputModalities = capabilityStrings(architecture["output_modalities"])
			}
		}
		if provider, ok := item["top_provider"].(map[string]any); ok {
			if value.ContextLength == nil {
				value.ContextLength = capabilityInteger(provider, "context_length")
			}
			if value.MaxOutputTokens == nil {
				value.MaxOutputTokens = capabilityInteger(provider, "max_completion_tokens")
			}
		}
		if effort, ok := item["reasoning_effort"].(map[string]any); ok {
			if supported, ok := effort["supported"].(bool); ok {
				value.ReasoningEffort.Supported = &supported
			}
			value.ReasoningEffort.Levels = capabilityStrings(effort["levels"])
			value.ReasoningEffort.Mappings = parseReasoningEffortMappings(effort["mappings"])
		}
		if value.ReasoningEffort.Supported == nil {
			switch effort := item["reasoningEfforts"].(type) {
			case bool:
				// true alone does not identify supported effort parameters.
				value.ReasoningEffort.Supported = &effort
			case map[string]any:
				value.ReasoningEffort.Mappings = parseReasoningEffortMappings(effort)
				if len(value.ReasoningEffort.Mappings) > 0 {
					supported := true
					value.ReasoningEffort.Supported = &supported
				}
			}
		}
		if parameters := capabilityStrings(item["supported_parameters"]); slices.Contains(parameters, "reasoning_effort") {
			supported := true
			value.ReasoningEffort.Supported = &supported
		}
		models[id] = value
	}
	return models, nil
}

func capabilityInteger(item map[string]any, names ...string) *int64 {
	for _, name := range names {
		value, ok := item[name].(float64)
		if ok && value > 0 && value <= 9007199254740991 && value == float64(int64(value)) {
			number := int64(value)
			return &number
		}
	}
	return nil
}

func capabilityStrings(raw any) []string {
	items, ok := raw.([]any)
	if !ok {
		return nil
	}
	result := make([]string, 0, len(items))
	for _, item := range items {
		value, ok := item.(string)
		if !ok || strings.TrimSpace(value) == "" {
			return nil
		}
		if !slices.Contains(result, value) {
			result = append(result, value)
		}
	}
	return result
}

// A model alias can route to several deployments. Only guarantees shared by
// every authorized route are advertised, using the smallest declared limits.
func aggregateModelCapabilities(values []modelCapabilityValues) modelCapabilityValues {
	result := values[0]
	for _, value := range values[1:] {
		if result.DisplayName != value.DisplayName {
			result.DisplayName = ""
		}
		result.ContextLength = minimumCapabilityLimit(result.ContextLength, value.ContextLength)
		result.MaxOutputTokens = minimumCapabilityLimit(result.MaxOutputTokens, value.MaxOutputTokens)
		result.InputModalities = intersectCapabilityValues(result.InputModalities, value.InputModalities)
		result.OutputModalities = intersectCapabilityValues(result.OutputModalities, value.OutputModalities)
		result.Capabilities = intersectCapabilityValues(result.Capabilities, value.Capabilities)
		result.ReasoningEffort.Levels = intersectCapabilityValues(result.ReasoningEffort.Levels, value.ReasoningEffort.Levels)
		result.ReasoningEffort.Mappings = intersectReasoningEffortMappings(result.ReasoningEffort.Mappings, value.ReasoningEffort.Mappings)
		left, right := result.ReasoningEffort.Supported, value.ReasoningEffort.Supported
		switch {
		case (left != nil && !*left) || (right != nil && !*right):
			supported := false
			result.ReasoningEffort.Supported = &supported
		case left == nil || right == nil:
			result.ReasoningEffort.Supported = nil
		}
	}
	return result
}

func minimumCapabilityLimit(left, right *int64) *int64 {
	if left == nil || right == nil {
		return nil
	}
	if *right < *left {
		return right
	}
	return left
}

func intersectCapabilityValues(left, right []string) []string {
	if left == nil || right == nil {
		return nil
	}
	result := make([]string, 0)
	for _, value := range left {
		if slices.Contains(right, value) {
			result = append(result, value)
		}
	}
	return result
}
