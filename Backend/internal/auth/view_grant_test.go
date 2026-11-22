package auth

import (
	"lumehub/internal/config"
	"testing"
)

func TestInvalidateViewGrantsForFolder(t *testing.T) {
	mgr := New(config.DuoYu{})

	grant, _ := mgr.CreateViewGrant("camera")
	if !mgr.ValidViewGrant("camera", grant) {
		t.Fatal("grant should be valid before invalidation")
	}

	mgr.InvalidateViewGrantsForFolder("camera")
	if mgr.ValidViewGrant("camera", grant) {
		t.Fatal("grant should be invalid after password rotation invalidation")
	}
}
