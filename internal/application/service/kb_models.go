package service

import (
	"context"
	"errors"
	"strings"

	apperrors "github.com/somnifex/wekbgo/internal/errors"
	"github.com/somnifex/wekbgo/internal/types"
	"github.com/somnifex/wekbgo/internal/types/interfaces"
)

// KBModelBindings 表示一次配置变更涉及的模型绑定。nil 字段跳过校验。
// 初始化接口在校验前将局部配置与原值合并。
type KBModelBindings struct {
	Summary, Embedding *string
	Vision             *types.VLMConfig
	Speech             *types.ASRConfig
}

// Validate 校验模型是否可用并支持所需能力，原地规范化传入的配置。
// 关闭语音或视觉时清空对应的模型 ID。
func (b KBModelBindings) Validate(ctx context.Context, models interfaces.ModelService) error {
	check := func(id *string, want types.ModelType, field string) error {
		*id = strings.TrimSpace(*id)
		if *id == "" {
			return apperrors.NewBadRequestError(field + " cannot be empty")
		}
		if models == nil {
			return apperrors.NewInternalServerError("model service is not configured")
		}
		model, err := models.GetModelByID(ctx, *id)
		if errors.Is(err, ErrModelNotFound) || errors.Is(err, errModelInactive) || (err == nil && model == nil) {
			return apperrors.NewBadRequestError(field + " must reference an available model")
		}
		if err != nil {
			return apperrors.NewInternalServerError("failed to read model")
		}
		if !model.SupportsType(want) {
			return apperrors.NewBadRequestError(field + " must support " + string(want))
		}
		return nil
	}
	if b.Summary != nil {
		if err := check(b.Summary, types.ModelTypeKnowledgeQA, "summary_model_id"); err != nil {
			return err
		}
	}
	if b.Embedding != nil {
		if err := check(b.Embedding, types.ModelTypeEmbedding, "embedding_model_id"); err != nil {
			return err
		}
	}
	if v := b.Vision; v != nil {
		v.DescriptionLanguage = strings.TrimSpace(v.DescriptionLanguage)
		v.CustomInstructions = strings.TrimSpace(v.CustomInstructions)
		if err := types.ValidateKnowledgeBasePromptInstructions(&types.KnowledgeBase{VLMConfig: *v}); err != nil {
			return apperrors.NewBadRequestError("vlm_config: " + err.Error())
		}
		if !v.Enabled {
			v.ModelID = ""
		} else if err := check(&v.ModelID, types.ModelTypeVLLM, "vlm_config.model_id"); err != nil {
			return err
		}
	}
	if a := b.Speech; a != nil {
		if !a.Enabled {
			a.ModelID = ""
		} else if err := check(&a.ModelID, types.ModelTypeASR, "asr_config.model_id"); err != nil {
			return err
		}
	}
	return nil
}
