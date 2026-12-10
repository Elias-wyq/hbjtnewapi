package controller

import (
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/relaykit/dto"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestClientModelDiscoveryResponseContract(t *testing.T) {
	contextLength, maxOutput := int64(32768), int64(4096)
	yes, no := true, false
	low, actualHigh := "low", "high_budget"
	tests := []struct {
		name           string
		values         modelCapabilityValues
		expectedName   string
		expectedEffort any
	}{
		{"unknown", modelCapabilityValues{}, "public-alias", nil},
		{"text", modelCapabilityValues{DisplayName: "集团文本模型", ContextLength: &contextLength,
			MaxOutputTokens: &maxOutput, InputModalities: []string{"text"},
			ReasoningEffort: modelReasoningEffort{Supported: &no}}, "集团文本模型", false},
		{"mapped", modelCapabilityValues{ReasoningEffort: modelReasoningEffort{Supported: &yes,
			Mappings: map[string]*string{"off": nil, "low": &low, "high": &actualHigh}}},
			"public-alias", map[string]any{"off": nil, "low": "low", "high": "high_budget"}},
		{"legacy levels", modelCapabilityValues{ReasoningEffort: modelReasoningEffort{Supported: &yes,
			Levels: []string{"off", "low", "high", "invented"}}}, "public-alias", map[string]any{"low": "low", "high": "high"}},
		{"support without levels", modelCapabilityValues{ReasoningEffort: modelReasoningEffort{Supported: &yes}}, "public-alias", nil},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			item := openAIModelWithCapabilities{OpenAIModels: dto.OpenAIModels{Id: "public-alias", Object: "model", Created: 123, OwnedBy: "custom",
				SupportedEndpointTypes: []constant.EndpointType{constant.EndpointTypeOpenAI}}, modelCapabilityValues: test.values}
			applyClientModelDiscoveryFields(&item)
			payload, err := common.Marshal(buildClientModelCatalog([]openAIModelWithCapabilities{item}))
			require.NoError(t, err)
			var envelope map[string]any
			require.NoError(t, common.Unmarshal(payload, &envelope))
			assert.Len(t, envelope, 3)
			assert.Equal(t, true, envelope["success"])
			assert.Contains(t, envelope, "object")
			assert.Contains(t, envelope, "data")
			var response struct {
				Object string           `json:"object"`
				Data   []map[string]any `json:"data"`
			}
			require.NoError(t, common.Unmarshal(payload, &response))
			require.Len(t, response.Data, 1)
			result := response.Data[0]
			assert.Len(t, result, 10)
			assert.Equal(t, "list", response.Object)
			assert.Equal(t, "public-alias", result["id"])
			assert.Equal(t, "model", result["object"])
			assert.Equal(t, float64(123), result["created"])
			assert.Equal(t, "custom", result["owned_by"])
			assert.Equal(t, []any{"openai"}, result["supported_endpoint_types"])
			assert.Equal(t, test.expectedName, result["name"])
			assert.Equal(t, test.expectedEffort, result["reasoningEfforts"])
			for key, expected := range map[string]any{
				"contextWindow": test.values.ContextLength,
				"maxTokens":     test.values.MaxOutputTokens,
				"input":         test.values.InputModalities,
			} {
				assert.Contains(t, result, key)
				expectedJSON, err := common.Marshal(expected)
				require.NoError(t, err)
				actualJSON, err := common.Marshal(result[key])
				require.NoError(t, err)
				assert.JSONEq(t, string(expectedJSON), string(actualJSON))
			}
		})
	}
	payload, err := common.Marshal(buildClientModelCatalog(nil))
	require.NoError(t, err)
	assert.JSONEq(t, `{"object":"list","success":true,"data":[]}`, string(payload))
}

func TestClientModelDiscoveryMappingsAcrossRoutes(t *testing.T) {
	yes := true
	low, high, different := "low", "high", "other"
	values := []modelCapabilityValues{
		{ReasoningEffort: modelReasoningEffort{Supported: &yes, Mappings: map[string]*string{"off": nil, "low": &low, "high": &high}}},
		{ReasoningEffort: modelReasoningEffort{Supported: &yes, Mappings: map[string]*string{"off": nil, "low": &low, "high": &different}}},
	}
	merged := aggregateModelCapabilities(values)
	assert.Equal(t, map[string]*string{"off": nil, "low": &low}, merged.ReasoningEffort.Mappings)
	assert.Len(t, values[0].ReasoningEffort.Mappings, 3, "cached route snapshot must remain intact")
	values = append(values, modelCapabilityValues{})
	assert.Nil(t, aggregateModelCapabilities(values).ReasoningEffort.Mappings)
	for _, mapping := range []map[string]*string{{"invented": &low}, {"low": nil}, {"low": common.GetPointer("")}} {
		assert.Error(t, validateManualModelCapabilities(modelCapabilityValues{ReasoningEffort: modelReasoningEffort{Supported: &yes, Mappings: mapping}}))
	}
	parsed, err := parseUpstreamCapabilities([]byte(`{"data":[{"id":"mapped","name":"部署模型","contextWindow":32768,"maxTokens":4096,"input":["text"],"reasoningEfforts":{"off":null,"low":"low","high":"high_budget","bad":"bad"}},{"id":"plain","reasoningEfforts":false}]}`))
	require.NoError(t, err)
	assert.EqualValues(t, 32768, *parsed["mapped"].ContextLength)
	assert.EqualValues(t, 4096, *parsed["mapped"].MaxOutputTokens)
	assert.Equal(t, []string{"text"}, parsed["mapped"].InputModalities)
	assert.Len(t, parsed["mapped"].ReasoningEffort.Mappings, 3)
	assert.False(t, *parsed["plain"].ReasoningEffort.Supported)
}
