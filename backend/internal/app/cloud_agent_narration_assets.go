package app

import (
	"yingce/backend/internal/narration"
	"yingce/backend/internal/repository"
)

func prepareNarrationAgentAsset(repo *repository.Repository, user string, page *CloudAgentPageContext, call cloudAgentCall) (NarrationAssetRequest, cloudAgentApprovalPreview, error) {
	var req NarrationAssetRequest
	var preview cloudAgentApprovalPreview
	if err := decodeCloudAgentJSONObject(call.Function.Arguments, &req); err != nil {
		return req, preview, cloudAgentJSONArgumentError(err)
	}
	if req.Action != "" || req.Regenerate || req.SourceProjectID != "" || req.SourceAssetID != "" || req.VersionID != "" {
		return req, preview, BadAuthRequest("Agent 资产编辑仅支持保存设定")
	}
	p, _, _, err := narrationAgentTarget(repo, user, page, req.EpisodeID, "")
	if err != nil {
		return req, preview, err
	}
	assets, err := repo.NarrationAssetCatalogue(user, p.ID)
	if err != nil {
		return req, preview, err
	}
	found := false
	for _, a := range assets {
		if a.ID == req.Asset.ID {
			if a.Version != req.Asset.Version {
				return req, preview, narrationError(repository.ErrNarrationRevision)
			}
			found = true
		}
	}
	if !found {
		return req, preview, BadAuthRequest("资产不存在")
	}
	if err := (&Service{repo: repo}).validateNarrationAssetEdits(user, p.ID, []narration.Asset{req.Asset}); err != nil {
		return req, preview, err
	}
	req.Action = "save"
	preview = cloudAgentApprovalPreview{Kind: "narration_asset", Title: "修改文案解说资产", Description: "保存作品资产并同步引用；保留历史参考图，不提交生成任务。", Items: []cloudAgentApprovalPreviewItem{{Operation: "update_narration_asset", NodeTitle: req.Asset.Name, NodeTypeLabel: "文案解说资产", Fields: []string{"资产设定"}, Details: []string{narrationJSON(req.Asset)}, Summary: "保存资产"}}}
	return req, preview, nil
}
func previewNarrationAgentAsset(repo *repository.Repository, user string, page *CloudAgentPageContext, call cloudAgentCall, _ *Service) (cloudAgentApprovalPreview, error) {
	_, preview, err := prepareNarrationAgentAsset(repo, user, page, call)
	return preview, err
}
func applyNarrationAgentAsset(repo *repository.Repository, user string, page *CloudAgentPageContext, call cloudAgentCall, source *Service) (any, error) {
	req, _, err := prepareNarrationAgentAsset(repo, user, page, call)
	if err != nil {
		return nil, err
	}
	return narrationAgentService(repo, source).MutateNarrationAsset(user, page.ProjectID, req)
}
