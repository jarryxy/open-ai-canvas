package narration

import (
	"errors"
	"fmt"
	"testing"
)

func TestReconcileAssetsEnforcesLookLimitAgainstCurrentCatalogue(t *testing.T) {
	catalogue := []Asset{{ID: "base", Kind: "character", Name: "角色"}}
	for i := 0; i < 6; i++ {
		catalogue = append(catalogue, Asset{ID: fmt.Sprint(i), Kind: "character", ParentID: "base", Name: "造型", Version: 1})
	}
	_, _, _, _, err := ReconcileAssets(catalogue, nil, []Asset{{ID: "seventh", Kind: "character", ParentID: "base", Name: "新增造型"}}, "上传或编辑", "")
	if !errors.Is(err, ErrAssetLookLimit) {
		t.Fatalf("current catalogue limit bypassed: %v", err)
	}
}
