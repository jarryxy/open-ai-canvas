package app

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"yingce/backend/internal/model"
	"yingce/backend/internal/narration"
	"yingce/backend/internal/repository"
)

type NarrationExportRequest struct {
	Kind              string   `json:"kind"`
	Revision          int64    `json:"revision"`
	ExpectedStateHash string   `json:"expectedStateHash,omitempty"`
	TargetIDs         []string `json:"targetIds,omitempty"`
	IncludeProtected  bool     `json:"includeProtected,omitempty"`
	Instruction       string   `json:"instruction,omitempty"`
}

type NarrationExportView struct {
	model.NarrationPromptExport
	TargetIDs        []string `json:"targetIds,omitempty"`
	IncludeProtected bool     `json:"includeProtected,omitempty"`
	Instruction      string   `json:"instruction,omitempty"`
	Stale            bool     `json:"stale"`
}

type NarrationImportRequest struct {
	Text        string `json:"text"`
	PreviewHash string `json:"previewHash,omitempty"`
}

type NarrationImportPreview struct {
	PreviewHash string            `json:"previewHash"`
	Assets      []narration.Asset `json:"assets,omitempty"`
	ReusedIDs   []string          `json:"reusedIds,omitempty"`
	Shots       []narration.Shot  `json:"shots,omitempty"`
	Previous    map[string]string `json:"previous,omitempty"`
	Replaced    int               `json:"replaced,omitempty"`
}

func narrationExportKind(kind string) bool {
	return kind == "assets" || kind == "plan" || kind == "prompts"
}

func (s *Service) exportNarrationInput(user string, p *model.NarrationProject, e *model.NarrationEpisode, req NarrationExportRequest) (string, narrationTextSnapshot, string, error) {
	var snapshot narrationTextSnapshot
	state := narrationState(e)
	if !narrationExportKind(req.Kind) || (req.Kind != "prompts" && (req.TargetIDs != nil || req.Instruction != "" || req.IncludeProtected)) {
		return "", snapshot, "", BadAuthRequest("导出步骤或目标范围无效")
	}
	if req.Kind == "plan" && !state.AssetsPrepared {
		return "", snapshot, "", BadAuthRequest("请先提取并采用资产")
	}
	if req.Kind == "prompts" && (len(req.TargetIDs) == 0 || state.NeedsReview || req.ExpectedStateHash == "") {
		return "", snapshot, "", BadAuthRequest("请先确认分镜并选择目标段")
	}
	gen := NarrationGenerationRequest{Kind: req.Kind, Revision: e.Revision, ExpectedStateHash: req.ExpectedStateHash, TargetIDs: req.TargetIDs, IncludeProtected: req.IncludeProtected, Instruction: req.Instruction}
	prepared, err := s.prepareNarrationGeneration(user, p, e, state, gen)
	if err != nil {
		return "", snapshot, "", err
	}
	// Canvas text dispatch expands tool mentions after assembling the final prompt.
	prompt, err := s.ResolveToolMentionTokens(user, prepared.Mode, prepared.Prompt)
	if err != nil {
		return "", snapshot, "", err
	}
	snapshot = buildNarrationTextSnapshot(p, e, state, gen, prepared.promptTargets)
	// Different batches can be adopted in either order. Check the actual output
	// targets and adjacent context instead of invalidating every episode revision.
	var scope any = e.Revision
	if req.Kind == "prompts" {
		resources := map[string]string{}
		for _, shot := range state.Shots {
			if snapshot.Targets[shot.ID] {
				resources[shot.ID] = shot.ResourceID
			}
		}
		scope = resources
	}
	return prompt, snapshot, narrationDigest(prompt, snapshot, scope), nil
}

func (s *Service) ExportNarrationPrompt(user, id string, req NarrationExportRequest) (*NarrationExportView, error) {
	e, err := s.narrationOwnedEpisode(user, id)
	if err != nil {
		return nil, err
	}
	if e.Revision != req.Revision || req.ExpectedStateHash != "" && req.ExpectedStateHash != fmt.Sprintf("%x", sha256.Sum256([]byte(e.StateJSON))) {
		return nil, narrationError(repository.ErrNarrationRevision)
	}
	p, err := s.narrationOwnedProject(user, e.ProjectID)
	if err != nil {
		return nil, err
	}
	prompt, _, hash, err := s.exportNarrationInput(user, p, e, req)
	if err != nil {
		return nil, err
	}
	row := model.NarrationPromptExport{ID: newID(), UserID: user, ProjectID: p.ID, EpisodeID: id, Kind: req.Kind, Revision: e.Revision, Prompt: prompt, SnapshotJSON: narrationJSON(req), InputHash: hash, CreatedAt: time.Now()}
	if err = s.repo.CreateNarrationPromptExport(&row); err != nil {
		return nil, narrationError(err)
	}
	return narrationExportView(row, e)
}

func narrationExportView(row model.NarrationPromptExport, e *model.NarrationEpisode) (*NarrationExportView, error) {
	var req NarrationExportRequest
	if err := json.Unmarshal([]byte(row.SnapshotJSON), &req); err != nil {
		return nil, err
	}
	return &NarrationExportView{NarrationPromptExport: row, TargetIDs: req.TargetIDs, Instruction: req.Instruction, IncludeProtected: req.IncludeProtected, Stale: row.Kind != "prompts" && row.Revision != e.Revision}, nil
}

func (s *Service) NarrationPromptExports(user, id, kind string) ([]NarrationExportView, error) {
	if !narrationExportKind(kind) {
		return nil, BadAuthRequest("请选择导出步骤")
	}
	e, err := s.narrationOwnedEpisode(user, id)
	if err != nil {
		return nil, err
	}
	rows, err := s.repo.NarrationPromptExports(user, id, kind)
	if err != nil {
		return nil, err
	}
	views := make([]NarrationExportView, 0, len(rows))
	for _, row := range rows {
		view, err := narrationExportView(row, e)
		if err != nil {
			return nil, err
		}
		views = append(views, *view)
	}
	return views, nil
}

func (s *Service) NarrationPromptExport(user, id, exportID string) (*NarrationExportView, error) {
	e, err := s.narrationOwnedEpisode(user, id)
	if err != nil {
		return nil, err
	}
	row, err := s.repo.NarrationPromptExport(user, id, exportID)
	if err != nil {
		return nil, narrationError(err)
	}
	return narrationExportView(*row, e)
}

func narrationExternalJSON(reply string) (string, error) {
	if len(reply) > 2<<20 {
		return "", BadAuthRequest("导入结果不能超过 2 MB")
	}
	start := strings.IndexAny(reply, "{[")
	if start < 0 || reply[start] != '{' {
		return "", BadAuthRequest("请粘贴包含一个完整 JSON 对象的模型回复")
	}
	decoder := json.NewDecoder(strings.NewReader(reply[start:]))
	var raw json.RawMessage
	if err := decoder.Decode(&raw); err != nil {
		var syntax *json.SyntaxError
		if errors.As(err, &syntax) {
			return "", BadAuthRequest(fmt.Sprintf("第 %d 行的 JSON 格式错误，请检查引号、逗号和括号", 1+strings.Count(reply[:start+int(syntax.Offset)], "\n")))
		}
		return "", BadAuthRequest("JSON 不完整，请检查模型回复是否被截断")
	}
	if strings.ContainsAny(reply[start+int(decoder.InputOffset()):], "{}[]") {
		return "", BadAuthRequest("请只保留一份完整的 JSON 结果")
	}
	return string(raw), nil
}

func narrationExportConflict(message string) error {
	return &AppError{Status: 409, Code: 409, Reason: "narration_export_conflict", Message: message}
}

func (s *Service) ImportNarrationResult(user, id, exportID string, req NarrationImportRequest, apply bool) (*NarrationImportPreview, error) {
	e, err := s.narrationOwnedEpisode(user, id)
	if err != nil {
		return nil, err
	}
	row, err := s.repo.NarrationPromptExport(user, id, exportID)
	if err != nil {
		return nil, narrationError(err)
	}
	if row.AppliedAt != nil {
		return nil, narrationExportConflict("该记录已导入，请勿重复提交")
	}
	p, err := s.narrationOwnedProject(user, e.ProjectID)
	if err != nil {
		return nil, err
	}
	var selection NarrationExportRequest
	if err = json.Unmarshal([]byte(row.SnapshotJSON), &selection); err != nil {
		return nil, err
	}
	if row.ProjectID != p.ID || row.Kind != selection.Kind {
		return nil, BadAuthRequest("导出记录与本集不符")
	}
	_, snapshot, hash, err := s.exportNarrationInput(user, p, e, selection)
	if err != nil {
		return nil, err
	}
	if hash != row.InputHash {
		return nil, narrationExportConflict("字幕、资产、目标段或生成规则已变化，请重新导出提示词")
	}
	text, err := narrationExternalJSON(req.Text)
	if err != nil {
		return nil, err
	}
	preview := &NarrationImportPreview{PreviewHash: narrationDigest(row.ID, hash, text, e.StateJSON, p.AssetsJSON)}
	if apply && req.PreviewHash != preview.PreviewHash {
		return nil, narrationExportConflict("内容已变化，请重新解析并预览")
	}
	state := narrationState(e)
	narrationUpgradeFinal(p, e, &state)
	change := repository.NarrationResult{Import: &repository.NarrationImport{ExportID: row.ID, Project: p, ResultHash: narrationDigest(text)}}
	if err = s.prepareNarrationTextResult(user, p, e, state, row.Kind, "", text, snapshot, &change); err != nil {
		return nil, err
	}
	if len(e.StateJSON) > 2<<20 {
		return nil, BadAuthRequest("本集编辑数据过大，请精简模型返回内容")
	}
	if apply {
		if err = s.repo.ApplyNarrationResult(e, change); err != nil {
			if errors.Is(err, repository.ErrNarrationPromptBusy) {
				return nil, narrationExportConflict("本次导入与正在执行的任务冲突，请等待任务完成")
			}
			return nil, narrationError(err)
		}
		return preview, nil
	}
	before := *e
	before.StateJSON = change.Previous
	original, candidate := narrationState(&before), narrationState(e)
	if row.Kind == "prompts" {
		preview.Previous = map[string]string{}
		for i, shot := range candidate.Shots {
			if change.PromptTargets[shot.ID] {
				preview.Shots = append(preview.Shots, shot)
				preview.Previous[shot.ID] = original.Shots[i].VideoPrompt
			}
		}
	} else {
		if row.Kind == "plan" {
			preview.Shots = candidate.Shots
			preview.Replaced = len(original.Shots)
		}
		catalogue, err := s.repo.NarrationAssetCatalogue(user, p.ID)
		if err != nil {
			return nil, err
		}
		existing := map[string]bool{}
		for _, asset := range catalogue {
			existing[asset.ID] = true
		}
		for _, asset := range candidate.Assets {
			if existing[asset.ID] {
				preview.ReusedIDs = append(preview.ReusedIDs, asset.ID)
			}
			if row.Kind == "assets" || !existing[asset.ID] {
				preview.Assets = append(preview.Assets, asset)
			}
		}
	}
	return preview, nil
}
