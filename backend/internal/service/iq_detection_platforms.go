package service

import (
	"fmt"
	"strings"

	"github.com/Wei-Shaw/sub2api/internal/domain"
	"github.com/Wei-Shaw/sub2api/internal/pkg/claude"
	"github.com/Wei-Shaw/sub2api/internal/pkg/geminicli"
	"github.com/Wei-Shaw/sub2api/internal/pkg/openai"
)

const (
	DefaultKimiIQDetectionModel        = "kimi-k2.5"
	DefaultZhipuIQDetectionModel       = "glm-5"
	DefaultDeepseekIQDetectionModel    = "deepseek-v4-pro"
	DefaultMiniMaxIQDetectionModel     = "MiniMax-M2.5"
	DefaultOllamaCloudIQDetectionModel = "gpt-oss:120b"
)

func iqDetectionCuratedModelPresets(platform string) []string {
	switch strings.ToLower(strings.TrimSpace(platform)) {
	case PlatformKimi:
		return []string{"kimi-k2.5", "kimi-k2-thinking", "kimi-k2-turbo-preview"}
	case PlatformZhipu:
		return []string{"glm-5", "glm-4.7", "glm-4.5"}
	case PlatformDeepseek:
		return []string{"deepseek-v4-pro", "deepseek-flash", "deepseek-v4-flash"}
	case PlatformMiniMax:
		return []string{"MiniMax-M2.5", "MiniMax-M2.1"}
	case PlatformCommandCode, PlatformCline:
		return []string{"deepseek/deepseek-v4-flash", "anthropic/claude-sonnet-4-6", "openai/gpt-5.4"}
	default:
		return []string{DefaultIQDetectionModelForPlatform(platform)}
	}
}

func iqDetectionModelCatalog(platform string) []string {
	platform = strings.ToLower(strings.TrimSpace(platform))
	switch platform {
	case PlatformOpenAI, PlatformGemini, PlatformAntigravity, PlatformGrok,
		PlatformOpenCodeGo, PlatformOllamaCloud, PlatformAnthropic:
		return defaultModelsListCandidateIDs(platform)
	default:
		return iqDetectionCuratedModelPresets(platform)
	}
}

// IsIQDetectionSupportedPlatform 报告分组平台是否支持智商检测。
// 覆盖全部具体生成式 LLM 平台，显式排除 composite（组合分组）与 typesafe（System One 结构化评分接口）。
func IsIQDetectionSupportedPlatform(platform string) bool {
	p := strings.ToLower(strings.TrimSpace(platform))
	return domain.IsConcretePlatform(p) && p != domain.PlatformTypeSafe
}

// IQDetectionSupportedPlatforms 返回支持智商检测的全部具体平台标识（按展示顺序）。
func IQDetectionSupportedPlatforms() []string {
	return domain.PlatformIDsWhere(func(spec domain.PlatformSpec) bool {
		return spec.ID != domain.PlatformTypeSafe
	})
}

// DefaultIQDetectionModelForPlatform 返回各具体平台在未单独配置分组模型时的默认探测模型。
func DefaultIQDetectionModelForPlatform(platform string) string {
	switch strings.ToLower(strings.TrimSpace(platform)) {
	case PlatformOpenAI:
		return openai.DefaultTestModel
	case PlatformAnthropic:
		return claude.DefaultTestModel
	case PlatformGemini:
		return geminicli.DefaultTestModel
	case PlatformAntigravity:
		return defaultAntigravityTestModel
	case PlatformGrok:
		return grokDefaultResponsesModel
	case PlatformKimi:
		return DefaultKimiIQDetectionModel
	case PlatformZhipu:
		return DefaultZhipuIQDetectionModel
	case PlatformDeepseek:
		return DefaultDeepseekIQDetectionModel
	case PlatformMiniMax:
		return DefaultMiniMaxIQDetectionModel
	case PlatformOpenCodeGo:
		return DefaultOpenCodeGoTestModel
	case PlatformCommandCode:
		return DefaultCommandCodeTestModel
	case PlatformCline:
		return DefaultClineTestModel
	case PlatformOllamaCloud:
		return DefaultOllamaCloudIQDetectionModel
	default:
		return IQDetectionDefaultModel
	}
}

// ResolveIQDetectionGroupModel 解析单个分组本次探测实际使用的模型名。
// 优先级：显式单次覆写 > 配置的分组独立模型 > OpenAI 历史全局 model 兼容回退 > 平台默认探测模型。
func ResolveIQDetectionGroupModel(cfg *IQDetectionConfig, groupID int64, platform string, overrideModel string) string {
	if m := strings.TrimSpace(overrideModel); m != "" {
		return m
	}
	if cfg != nil && len(cfg.GroupModels) > 0 {
		if m := strings.TrimSpace(cfg.GroupModels[groupID]); m != "" {
			return m
		}
	}
	if strings.EqualFold(strings.TrimSpace(platform), PlatformOpenAI) && cfg != nil {
		if m := strings.TrimSpace(cfg.Model); m != "" {
			return m
		}
	}
	return DefaultIQDetectionModelForPlatform(platform)
}

// NormalizeIQGroupModels 归一化并校验分组级探测模型映射。
func NormalizeIQGroupModels(raw map[int64]string) (map[int64]string, error) {
	out := make(map[int64]string, len(raw))
	for gid, model := range raw {
		if gid <= 0 {
			continue
		}
		trimmed := strings.TrimSpace(model)
		if trimmed == "" {
			continue
		}
		if len(trimmed) > 128 {
			return nil, fmt.Errorf("%w: group %d model exceeds 128 characters", ErrIQDetectionInvalidConfig, gid)
		}
		out[gid] = trimmed
	}
	return out, nil
}

func cloneIQGroupModels(src map[int64]string) map[int64]string {
	out := make(map[int64]string, len(src))
	for k, v := range src {
		out[k] = v
	}
	return out
}
