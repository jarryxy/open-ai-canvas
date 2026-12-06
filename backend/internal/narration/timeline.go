package narration

import "fmt"

// AlignPlan keeps valid many-to-many timing. Invalid model timing is rebuilt
// from ordered subtitle anchors, never scaled against the model's total length.
func AlignPlan(cues []Cue, assets []Asset, shots []Shot) ([]Shot, error) {
	// A model may append a silent ending beyond the SRT after the last cue.
	// It has no place on the source timeline; do not stretch narration for it.
	if len(cues) > 0 {
		end := len(shots)
		for end > 0 && len(shots[end-1].CueIDs) == 0 && shots[end-1].StartMs >= Duration(cues) {
			end--
		}
		if end > 0 && end < len(shots) {
			for _, id := range shots[end-1].CueIDs {
				if id == cues[len(cues)-1].ID {
					shots = shots[:end]
					break
				}
			}
		}
	}
	if err := ValidatePlan(cues, assets, shots); err == nil {
		return shots, nil
	}
	if len(cues) == 0 || len(shots) == 0 {
		return nil, fmt.Errorf("字幕或分镜为空")
	}
	indices := map[string]int{}
	for i, c := range cues {
		indices[c.ID] = i
	}
	anchors := make([]int64, len(shots))
	for i, s := range shots {
		if len(s.CueIDs) == 0 {
			return nil, fmt.Errorf("镜头 %s 缺少字幕引用，无法按 SRT 对齐", s.ID)
		}
		first := len(cues)
		for _, id := range s.CueIDs {
			index, ok := indices[id]
			if !ok {
				return nil, fmt.Errorf("镜头 %s 引用了不存在的字幕 %s", s.ID, id)
			}
			if index < first {
				first = index
			}
		}
		anchors[i] = cues[first].StartMs
		if i > 0 && anchors[i] < anchors[i-1] {
			return nil, fmt.Errorf("镜头 %s 的字幕顺序倒退，无法按 SRT 对齐", s.ID)
		}
	}
	out := append([]Shot(nil), shots...)
	for i := 0; i < len(shots); {
		j := i + 1
		for j < len(shots) && anchors[j] == anchors[i] {
			j++
		}
		start, end := anchors[i], Duration(cues)
		if i == 0 {
			start = 0
		}
		if j < len(shots) {
			end = anchors[j]
		}
		if end-start < int64(j-i) {
			return nil, fmt.Errorf("镜头 %s 的字幕区间不足以拆分", shots[i].ID)
		}
		for k := i; k < j; k++ {
			out[k].StartMs = start + (end-start)*int64(k-i)/int64(j-i)
			out[k].EndMs = start + (end-start)*int64(k-i+1)/int64(j-i)
			for _, id := range shots[k].CueIDs {
				c := cues[indices[id]]
				if c.EndMs <= out[k].StartMs || c.StartMs >= out[k].EndMs {
					return nil, fmt.Errorf("镜头 %s 引用字幕 %s（%d–%d ms）与 SRT 对齐区间 %d–%d ms 不相交，请重新拆分", shots[k].ID, id, c.StartMs, c.EndMs, out[k].StartMs, out[k].EndMs)
				}
			}
			out[k].CueIDs = nil
			for _, c := range cues {
				if c.EndMs > out[k].StartMs && c.StartMs < out[k].EndMs {
					out[k].CueIDs = append(out[k].CueIDs, c.ID)
				}
			}
		}
		i = j
	}
	if err := ValidatePlan(cues, assets, out); err != nil {
		return nil, err
	}
	return out, nil
}
