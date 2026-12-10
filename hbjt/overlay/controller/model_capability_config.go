package controller

import (
	"errors"
	"net/http"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"github.com/gin-gonic/gin"
)

const modelCapabilityOptionPrefix = "ModelCapabilities."

type configuredModelCapabilities struct {
	ModelName string                `json:"model_name"`
	Values    modelCapabilityValues `json:"values"`
	UpdatedAt int64                 `json:"updated_at"`
}

func validCapabilityModelName(name string) bool {
	return name != "" && strings.TrimSpace(name) == name &&
		utf8.RuneCountInString(name) <= 128 && strings.IndexFunc(name, unicode.IsControl) == -1
}

func validateManualModelCapabilities(values modelCapabilityValues) error {
	if utf8.RuneCountInString(values.DisplayName) > 128 || strings.IndexFunc(values.DisplayName, unicode.IsControl) >= 0 {
		return errors.New("Invalid model capability configuration")
	}
	for level, parameter := range values.ReasoningEffort.Mappings {
		if !validReasoningEffortMapping(level, parameter) {
			return errors.New("Invalid reasoning effort mapping")
		}
	}
	for _, limit := range []*int64{values.ContextLength, values.MaxOutputTokens} {
		if limit != nil && (*limit <= 0 || *limit > 9007199254740991) {
			return errors.New("Invalid model capability configuration")
		}
	}
	if values.ContextLength != nil && values.MaxOutputTokens != nil && *values.MaxOutputTokens > *values.ContextLength {
		return errors.New("Maximum output tokens must not exceed the configured context length")
	}
	modalities := []string{"text", "image", "audio", "video", "file"}
	for _, list := range [][]string{values.InputModalities, values.OutputModalities} {
		for _, value := range list {
			if !slices.Contains(modalities, value) {
				return errors.New("Invalid model capability configuration")
			}
		}
	}
	for _, list := range [][]string{values.Capabilities, values.ReasoningEffort.Levels} {
		if len(list) > 32 {
			return errors.New("Invalid model capability configuration")
		}
		for _, value := range list {
			if value == "" || len(value) > 64 || strings.TrimSpace(value) != value || strings.IndexFunc(value, unicode.IsControl) >= 0 {
				return errors.New("Invalid model capability configuration")
			}
		}
	}
	if (len(values.ReasoningEffort.Levels) > 0 || len(values.ReasoningEffort.Mappings) > 0) &&
		(values.ReasoningEffort.Supported == nil || !*values.ReasoningEffort.Supported) {
		return errors.New("Select reasoning effort support before configuring levels")
	}
	return nil
}

func readConfiguredModelCapabilities(name string) (configuredModelCapabilities, error) {
	result := configuredModelCapabilities{ModelName: name}
	common.OptionMapRWMutex.RLock()
	raw := common.OptionMap[modelCapabilityOptionPrefix+name]
	common.OptionMapRWMutex.RUnlock()
	if raw == "" {
		return result, nil
	}
	if err := common.Unmarshal([]byte(raw), &result); err != nil {
		return configuredModelCapabilities{}, err
	}
	result.ModelName = name
	return result, validateManualModelCapabilities(result.Values)
}

func GetConfiguredModelCapabilities(c *gin.Context) {
	name := c.Query("model_name")
	if !validCapabilityModelName(name) {
		c.JSON(http.StatusBadRequest, gin.H{"success": false, "message": "Invalid model name"})
		return
	}
	result, err := readConfiguredModelCapabilities(name)
	if err != nil {
		common.ApiErrorMsg(c, "Invalid saved model capability configuration")
		return
	}
	common.ApiSuccess(c, result)
}

func UpdateConfiguredModelCapabilities(c *gin.Context) {
	var input configuredModelCapabilities
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 32<<10)
	if err := common.DecodeJson(c.Request.Body, &input); err != nil || !validCapabilityModelName(input.ModelName) {
		c.JSON(http.StatusBadRequest, gin.H{"success": false, "message": "Invalid model capability configuration"})
		return
	}
	if err := validateManualModelCapabilities(input.Values); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"success": false, "message": err.Error()})
		return
	}
	input.UpdatedAt = time.Now().Unix()
	raw, err := common.Marshal(input)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	if err := model.UpdateOptionsBulk(map[string]string{modelCapabilityOptionPrefix + input.ModelName: string(raw)}); err != nil {
		common.ApiError(c, err)
		return
	}
	recordManageAudit(c, "model.capabilities.update", map[string]any{"model_name": input.ModelName})
	common.ApiSuccess(c, input)
}

// Configured values fill fields missing from all-route upstream guarantees.
// Upstream limits reported by any reachable route still cap manual fallback.
func applyConfiguredModelCapabilities(models []openAIModelWithCapabilities) {
	for i := range models {
		configured, err := readConfiguredModelCapabilities(models[i].Id)
		if err == nil {
			applyManualModelCapabilities(&models[i], configured)
		}
		applyClientModelDiscoveryFields(&models[i])
	}
}

func applyManualModelCapabilities(item *openAIModelWithCapabilities, configured configuredModelCapabilities) {
	manual := configured.Values
	if manual.DisplayName != "" {
		modelsName := strings.TrimSpace(manual.DisplayName)
		item.DisplayName = modelsName
	}
	fields := make([]string, 0)
	upstreamKnown := item.ContextLength != nil || item.MaxOutputTokens != nil ||
		item.InputModalities != nil || item.OutputModalities != nil ||
		item.Capabilities != nil || item.ReasoningEffort.Supported != nil
	if item.ContextLength == nil && manual.ContextLength != nil {
		item.ContextLength = minimumKnownCapabilityLimit(manual.ContextLength, item.reportedContextLimit)
		fields = append(fields, "context_length")
	}
	if item.MaxOutputTokens == nil && manual.MaxOutputTokens != nil {
		item.MaxOutputTokens = minimumKnownCapabilityLimit(manual.MaxOutputTokens, item.reportedOutputLimit)
		fields = append(fields, "max_output_tokens")
	}
	if item.InputModalities == nil && manual.InputModalities != nil {
		item.InputModalities = intersectKnownCapabilities(manual.InputModalities, item.reportedInputModalities)
		fields = append(fields, "input_modalities")
	}
	if item.OutputModalities == nil && manual.OutputModalities != nil {
		item.OutputModalities = intersectKnownCapabilities(manual.OutputModalities, item.reportedOutputModalities)
		fields = append(fields, "output_modalities")
	}
	if item.Capabilities == nil && manual.Capabilities != nil {
		item.Capabilities = intersectKnownCapabilities(manual.Capabilities, item.reportedCapabilities)
		fields = append(fields, "capabilities")
	}
	if item.ReasoningEffort.Supported == nil && manual.ReasoningEffort.Supported != nil {
		item.ReasoningEffort.Supported = manual.ReasoningEffort.Supported
		fields = append(fields, "reasoning_effort.supported")
	}
	if item.ReasoningEffort.Levels == nil && manual.ReasoningEffort.Levels != nil &&
		item.ReasoningEffort.Supported != nil && *item.ReasoningEffort.Supported {
		item.ReasoningEffort.Levels = intersectKnownCapabilities(manual.ReasoningEffort.Levels, item.reportedReasoningLevels)
		fields = append(fields, "reasoning_effort.levels")
	}
	if item.ReasoningEffort.Mappings == nil && len(manual.ReasoningEffort.Mappings) > 0 &&
		item.ReasoningEffort.Supported != nil && *item.ReasoningEffort.Supported {
		// Explicit administrator mappings describe the public gateway parameter
		// contract. They may only use levels permitted by a reported level list.
		mappings := make(map[string]*string)
		for level, parameter := range manual.ReasoningEffort.Mappings {
			if item.reportedReasoningLevels == nil || slices.Contains(item.reportedReasoningLevels, level) {
				mappings[level] = parameter
			}
		}
		if item.reportedReasoningMappings != nil {
			mappings = intersectReasoningEffortMappings(mappings, item.reportedReasoningMappings)
		}
		item.ReasoningEffort.Mappings = mappings
		fields = append(fields, "reasoning_effort.mappings")
	}
	if len(fields) == 0 {
		return
	}
	if item.MaxOutputTokens != nil && item.ContextLength != nil && *item.MaxOutputTokens > *item.ContextLength {
		item.MaxOutputTokens = item.ContextLength
	}
	item.Metadata.UpstreamReason = item.Metadata.Reason
	item.Metadata.ManualFields = fields
	item.Metadata.ConfiguredAt = configured.UpdatedAt
	item.Metadata.Source = "administrator"
	if upstreamKnown {
		item.Metadata.Source = "mixed"
	}
	item.Metadata.Status = "partial"
	item.Metadata.Reason = "some_fields_not_reported"
	if item.ContextLength != nil && item.MaxOutputTokens != nil && item.InputModalities != nil &&
		item.OutputModalities != nil && item.ReasoningEffort.Supported != nil {
		item.Metadata.Status = "available"
		item.Metadata.Reason = ""
	}
}

func minimumKnownCapabilityLimit(left, right *int64) *int64 {
	if left == nil {
		return right
	}
	if right == nil || *left < *right {
		return left
	}
	return right
}

func intersectKnownCapabilities(left, right []string) []string {
	if left == nil {
		return right
	}
	if right == nil {
		return left
	}
	return intersectCapabilityValues(left, right)
}
