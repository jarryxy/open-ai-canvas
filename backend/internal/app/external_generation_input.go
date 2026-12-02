package app

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	"yingce/backend/internal/canvas/contract"
	"yingce/backend/internal/kernel"
	"yingce/backend/internal/model"
	"yingce/backend/internal/repository"
)

func externalGenerationError(status int, reason, message string) error {
	return &kernel.AppError{Status: status, Code: status, Reason: kernel.ErrorReason(reason), Message: message}
}

type ExternalGenerationTarget struct {
	OperationID string `json:"operationId,omitempty"`
	CanvasID    string `json:"canvasId"`
	NodeID      string `json:"nodeId"`
	Key         string `json:"key"`
}

func (s *Service) externalGenerationRequest(ctx context.Context, p *ExternalPrincipal, q ExternalGenerationTarget) (CreateTaskRequest, string, string, error) {
	if err := s.ExternalAuthorize(ctx, p, "generation.submit", q.CanvasID); err != nil {
		return CreateTaskRequest{}, "", "", err
	}
	if err := s.ExternalAuthorize(ctx, p, "canvas.write", q.CanvasID); err != nil {
		return CreateTaskRequest{}, "", "", err
	}
	node, err := s.ExternalCanvasNode(ctx, p, q.CanvasID, q.NodeID, q.Key)
	if err != nil {
		return CreateTaskRequest{}, "", "", err
	}
	if node.GenerationSpec == nil {
		return CreateTaskRequest{}, "", "", externalGenerationError(400, "invalid_argument", "节点没有生成草稿")
	}
	project, err := s.repo.CanvasProjectForUser(p.UserID, q.CanvasID)
	if err != nil {
		return CreateTaskRequest{}, "", "", err
	}
	request, hash, id, err := s.externalRequestFromDocument(s.repo, p.UserID, project, node.ID, *node.GenerationSpec)
	if err != nil {
		return CreateTaskRequest{}, "", "", err
	}
	if err = s.externalCheckRequestResources(ctx, p, q.CanvasID, request); err != nil {
		return CreateTaskRequest{}, "", "", err
	}
	return request, hash, id, nil
}

func externalRequestHasResources(request CreateTaskRequest) bool {
	for _, field := range []string{"referenceImages", "referenceVideos", "referenceAudios"} {
		if lenAnySlice(request.Input[field]) > 0 {
			return true
		}
	}
	return request.Input["mask"] != nil
}

func (s *Service) externalCheckRequestResources(ctx context.Context, p *ExternalPrincipal, canvasID string, request CreateTaskRequest) error {
	for _, field := range []string{"referenceImages", "referenceVideos", "referenceAudios"} {
		items, _ := request.Input[field].([]any)
		for _, item := range items {
			media, _ := item.(map[string]any)
			if err := s.externalAuthorizeResource(ctx, p, stringValue(media["sourceResourceId"]), canvasID); err != nil {
				return err
			}
		}
	}
	if media, ok := request.Input["mask"].(map[string]any); ok {
		if err := s.externalAuthorizeResource(ctx, p, stringValue(media["sourceResourceId"]), canvasID); err != nil {
			return err
		}
	}
	return nil
}

// Resolve latest references from the same persisted canvas, then freeze resource identities.
func (s *Service) externalRequestFromDocument(repo *repository.Repository, userID string, project *model.CanvasProject, nodeID string, spec contract.GenerationSpec) (CreateTaskRequest, string, string, error) {
	if err := spec.Validate(); err != nil {
		return CreateTaskRequest{}, "", "", err
	}
	if spec.ModelSelection == nil || spec.ModelSelection.Kind != "channel" {
		return CreateTaskRequest{}, "", "", externalGenerationError(400, "invalid_argument", "外部生成只能使用系统渠道模型")
	}
	doc, err := creationDocument(project.PayloadJSON)
	if err != nil {
		return CreateTaskRequest{}, "", "", err
	}
	nodes, err := creationObjects(doc["nodes"])
	if err != nil {
		return CreateTaskRequest{}, "", "", err
	}
	if nodes[nodeID] == nil {
		return CreateTaskRequest{}, "", "", externalGenerationError(404, "not_found", "节点不存在")
	}
	if stringValue(nodes[nodeID]["type"]) != spec.Mode {
		return CreateTaskRequest{}, "", "", externalGenerationError(400, "invalid_argument", "草稿类型与节点不一致")
	}
	refs := map[string]any{"referenceImages": []any{}, "referenceVideos": []any{}, "referenceAudios": []any{}}
	metadata := map[string]any{"nodeId": nodeID, "canvasId": project.ID, "source": "external-cli"}
	bindings := append([]contract.ReferenceBinding{}, spec.ReferenceBindings...)
	sort.SliceStable(bindings, func(i, j int) bool { return bindings[i].Order < bindings[j].Order })
	nodeMeta, _ := nodes[nodeID]["metadata"].(map[string]any)
	videoMode := stringValue(nodeMeta["videoReferenceMode"])
	prompt := spec.Prompt
	frozen := []any{}
	mediaCounts := map[string]int{}
	for _, ref := range bindings {
		if spec.Mode == "video" && ref.MediaType != "text" && (videoMode == "text" || (videoMode == "frames" && ref.Role != "first-frame" && ref.Role != "last-frame")) {
			continue
		}
		if ref.TransientID != "" {
			return CreateTaskRequest{}, "", "", externalGenerationError(400, "invalid_argument", "请先上传临时参考素材")
		}
		resourceID := ref.ResourceID
		var source map[string]any
		if ref.NodeID != "" {
			source = nodes[ref.NodeID]
			if source == nil {
				return CreateTaskRequest{}, "", "", externalGenerationError(409, "reference_changed", "参考节点已删除")
			}
		}
		meta, _ := source["metadata"].(map[string]any)
		if ref.MediaType == "text" {
			if ref.NodeID == "" || ref.Role != "source-text" || stringValue(source["type"]) != "text" {
				return CreateTaskRequest{}, "", "", externalGenerationError(400, "invalid_argument", "文本参考必须绑定画布文本节点")
			}
			content := stringValue(meta["content"])
			if content == "" {
				content = stringValue(meta["text"])
			}
			frozen = append(frozen, []any{ref, content})
			if spec.TextInputMode == "append-sources" {
				prompt += "\n\n" + content
			}
			continue
		}
		if source != nil && ref.Resolution == "latest" {
			resourceID = strings.TrimPrefix(stringValue(meta["storageKey"]), "resource:")
			if resourceID == "" {
				resourceID = stringValue(meta["resourceId"])
			}
		}
		if resourceID == "" {
			return CreateTaskRequest{}, "", "", externalGenerationError(409, "reference_changed", "参考素材尚未生成或未冻结快照")
		}
		resource, e := repo.ResourceForUser(userID, resourceID)
		if e != nil {
			return CreateTaskRequest{}, "", "", externalGenerationError(404, "not_found", "参考资源不存在或无权访问")
		}
		if resource.Status != model.ResourceStatusReady || !strings.HasPrefix(resource.MimeType, ref.MediaType+"/") {
			return CreateTaskRequest{}, "", "", externalGenerationError(400, "invalid_argument", "参考资源类型不匹配或尚未就绪")
		}
		media := map[string]any{"id": ref.ID, "name": resource.ID, "type": ref.MediaType, "storageKey": "resource:" + resource.ID, "sourceResourceId": resource.ID, "mimeType": resource.MimeType, "bytes": resource.Size, "width": resource.Width, "height": resource.Height, "durationMs": resource.DurationMs}
		frozen = append(frozen, []any{ref, resource.ID, resource.ETag, resource.Size, resource.DurationMs})
		switch ref.Role {
		case "first-frame":
			metadata["videoStartFrameNodeId"] = ref.ID
		case "last-frame":
			metadata["videoEndFrameNodeId"] = ref.ID
		case "mask":
			refs["mask"] = media
			continue
		}
		field := map[string]string{"image": "referenceImages", "video": "referenceVideos", "audio": "referenceAudios"}[ref.MediaType]
		mediaCounts[ref.MediaType]++
		label := map[string]string{"image": "图片", "video": "视频", "audio": "音频"}[ref.MediaType]
		prompt = strings.ReplaceAll(prompt, "@[binding:"+ref.ID+"]", fmt.Sprintf("@%s%d", label, mediaCounts[ref.MediaType]))
		refs[field] = append(refs[field].([]any), media)
	}
	if strings.Contains(prompt, "@[binding:") {
		return CreateTaskRequest{}, "", "", externalGenerationError(409, "reference_changed", "提示词引用了未参与生成的参考素材")
	}
	operation := ""
	switch spec.Mode {
	case "image":
		operation = "text_to_image"
		if len(refs["referenceImages"].([]any)) > 0 {
			operation = "image_to_image"
		}
	case "audio":
		operation = "text_to_audio"
	case "video":
		operation, err = s.resolveCloudAgentMediaOperation(cloudAgentMediaArgs{Mode: "video", ChannelID: spec.ModelSelection.ChannelID, ChannelModelKey: spec.ModelSelection.ModelKey, VideoStartFrameNodeID: stringValue(metadata["videoStartFrameNodeId"]), VideoEndFrameNodeID: stringValue(metadata["videoEndFrameNodeId"])}, refs)
		if err != nil {
			return CreateTaskRequest{}, "", "", err
		}
	}
	refs["mode"], refs["prompt"], refs["config"], refs["metadata"] = spec.Mode, prompt, spec.Options.TaskConfig(), metadata
	config := refs["config"].(map[string]any)
	config["channelId"], config["model"] = spec.ModelSelection.ChannelID, spec.ModelSelection.ModelKey
	request := CreateTaskRequest{ProjectID: project.ID, Type: "canvas_" + spec.Mode, Operation: operation, Prompt: prompt, Input: refs}
	return request, creationHash([]any{spec, frozen}), nodeID, nil
}

func externalNodeSpec(project *model.CanvasProject, nodeID string) (contract.GenerationSpec, error) {
	doc, err := creationDocument(project.PayloadJSON)
	if err != nil {
		return contract.GenerationSpec{}, err
	}
	nodes, err := creationObjects(doc["nodes"])
	if err != nil {
		return contract.GenerationSpec{}, err
	}
	if nodes[nodeID] == nil {
		return contract.GenerationSpec{}, externalGenerationError(409, "reference_changed", "生成节点已删除")
	}
	metadata, _ := nodes[nodeID]["metadata"].(map[string]any)
	encoded, err := json.Marshal(metadata["generationSpec"])
	if err != nil {
		return contract.GenerationSpec{}, err
	}
	return contract.DecodeCanvasGenerationSpec(encoded)
}
