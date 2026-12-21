package narration

import (
	"fmt"
	"testing"
)

func TestReconcileAssetsAddsSeventhLookToCatalogue(t *testing.T) {
	catalogue := []Asset{{ID: "base", Kind: "character", Name: "角色"}}
	for i := 0; i < 6; i++ {
		catalogue = append(catalogue, Asset{ID: fmt.Sprint(i), Kind: "character", ParentID: "base", Name: "造型", Version: 1})
	}
	updated, _, _, _, err := ReconcileAssets(catalogue, nil, []Asset{{ID: "seventh", Kind: "character", ParentID: "base", Name: "新增造型"}}, "上传或编辑", "")
	if err != nil || len(updated) != 8 || updated[7].ID != "seventh" {
		t.Fatalf("catalogue size = %d, err = %v", len(updated), err)
	}
}
