package controller

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestValidateManualModelCapabilities(t *testing.T) {
	contextLength, output, invalid := int64(71680), int64(8192), int64(-1)
	yes, no := true, false
	tests := []struct {
		name  string
		value modelCapabilityValues
		valid bool
	}{
		{"empty", modelCapabilityValues{}, true},
		{"valid", modelCapabilityValues{ContextLength: &contextLength, MaxOutputTokens: &output,
			InputModalities: []string{"text", "image"}, OutputModalities: []string{"text"},
			ReasoningEffort: modelReasoningEffort{Supported: &yes, Levels: []string{"low", "high"}}}, true},
		{"negative", modelCapabilityValues{ContextLength: &invalid}, false},
		{"output exceeds context", modelCapabilityValues{ContextLength: &output, MaxOutputTokens: &contextLength}, false},
		{"unknown modality", modelCapabilityValues{InputModalities: []string{"unknown"}}, false},
		{"levels without support", modelCapabilityValues{ReasoningEffort: modelReasoningEffort{Levels: []string{"low"}}}, false},
		{"disabled reasoning", modelCapabilityValues{ReasoningEffort: modelReasoningEffort{Supported: &no}}, true},
		{"disabled with levels", modelCapabilityValues{ReasoningEffort: modelReasoningEffort{Supported: &no, Levels: []string{"low"}}}, false},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if test.valid {
				require.NoError(t, validateManualModelCapabilities(test.value))
			} else {
				require.Error(t, validateManualModelCapabilities(test.value))
			}
		})
	}
}

func TestManualCapabilitiesRespectUpstreamLimitsAndSources(t *testing.T) {
	manualContext, realContext, manualOutput := int64(128000), int64(71680), int64(32000)
	yes := true
	configured := configuredModelCapabilities{
		ModelName: "public-alias", UpdatedAt: 123,
		Values: modelCapabilityValues{
			ContextLength: &manualContext, MaxOutputTokens: &manualOutput,
			InputModalities: []string{"text", "image"}, OutputModalities: []string{"text"},
			ReasoningEffort: modelReasoningEffort{Supported: &yes, Levels: []string{"low", "high"}},
		},
	}
	item := openAIModelWithCapabilities{
		Metadata: modelCapabilityMetadata{Source: "upstream_model_list", Status: "unavailable", Reason: "upstream_http_403"},
	}
	applyManualModelCapabilities(&item, configured)
	require.EqualValues(t, 128000, *item.ContextLength)
	require.Equal(t, "administrator", item.Metadata.Source)
	require.Equal(t, "available", item.Metadata.Status)
	require.Equal(t, "upstream_http_403", item.Metadata.UpstreamReason)
	require.Contains(t, item.Metadata.ManualFields, "context_length")
	require.EqualValues(t, 123, item.Metadata.ConfiguredAt)

	item = openAIModelWithCapabilities{
		modelCapabilityValues: modelCapabilityValues{ContextLength: &realContext, InputModalities: []string{"text"}},
	}
	applyManualModelCapabilities(&item, configured)
	require.EqualValues(t, 71680, *item.ContextLength)
	require.Equal(t, []string{"text"}, item.InputModalities)
	require.Equal(t, "mixed", item.Metadata.Source)
	require.NotContains(t, item.Metadata.ManualFields, "context_length")

	item = openAIModelWithCapabilities{
		reportedContextLimit: &realContext, reportedInputModalities: []string{"text"},
	}
	applyManualModelCapabilities(&item, configured)
	require.EqualValues(t, 71680, *item.ContextLength)
	require.Equal(t, []string{"text"}, item.InputModalities)

	before := item.ContextLength
	applyManualModelCapabilities(&item, configuredModelCapabilities{})
	require.Equal(t, before, item.ContextLength)
}

func TestManualCapabilitiesConfigurationPersistsAndCanBeCleared(t *testing.T) {
	db := setupModelListControllerTestDB(t)
	require.NoError(t, db.AutoMigrate(&model.Option{}, &model.AuditLog{}))
	key := modelCapabilityOptionPrefix + "manual-test-model"
	common.OptionMapRWMutex.Lock()
	if common.OptionMap == nil {
		common.OptionMap = make(map[string]string)
	}
	original, existed := common.OptionMap[key]
	common.OptionMapRWMutex.Unlock()
	t.Cleanup(func() {
		common.OptionMapRWMutex.Lock()
		defer common.OptionMapRWMutex.Unlock()
		if existed {
			common.OptionMap[key] = original
		} else {
			delete(common.OptionMap, key)
		}
	})
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest(http.MethodPut, "/api/models/capabilities", strings.NewReader(
		`{"model_name":"manual-test-model","values":{"context_length":71680,"max_output_tokens":8192,"input_modalities":["text"],"output_modalities":["text"],"reasoning_effort":{"supported":false,"levels":null}}}`,
	))
	c.Set("id", 1)
	c.Set("role", common.RoleRootUser)
	UpdateConfiguredModelCapabilities(c)
	record, err := readConfiguredModelCapabilities("manual-test-model")
	require.NoError(t, err)
	require.EqualValues(t, 71680, *record.Values.ContextLength)
	require.Positive(t, record.UpdatedAt)
	var stored model.Option
	require.NoError(t, db.Where("key = ?", key).First(&stored).Error)
	require.Contains(t, stored.Value, `"context_length":71680`)

	c, _ = gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest(http.MethodPut, "/api/models/capabilities", strings.NewReader(
		`{"model_name":"manual-test-model","values":{}}`,
	))
	UpdateConfiguredModelCapabilities(c)
	record, err = readConfiguredModelCapabilities("manual-test-model")
	require.NoError(t, err)
	require.Nil(t, record.Values.ContextLength)
	require.Nil(t, record.Values.ReasoningEffort.Supported)
}
