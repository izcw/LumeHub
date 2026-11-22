package auth

import (
	"testing"
	"time"
)

func TestViewLockoutEscalation(t *testing.T) {
	store := newViewPasswordLockoutStore()
	folder, actor := "gallery", "viewer"

	for i := 0; i < viewMaxFailuresBeforeLock-1; i++ {
		blocked, msg := store.recordFailure(folder, actor)
		if blocked || msg != "" {
			t.Fatalf("attempt %d should not lock yet", i+1)
		}
	}

	blocked, msg := store.recordFailure(folder, actor)
	if !blocked || msg == "" {
		t.Fatal("5th failure should lock account")
	}

	blocked, _ = store.check(folder, actor)
	if !blocked {
		t.Fatal("account should remain locked immediately after threshold")
	}

	rec := store.recs[viewPasswordLockoutKey(folder, actor)]
	if rec.LockoutLevel != 1 {
		t.Fatalf("lockout level = %d, want 1", rec.LockoutLevel)
	}
	if got := viewLockoutDuration(0); got != 10*time.Minute {
		t.Fatalf("first lock duration = %v, want 10m", got)
	}

	store.recordSuccess(folder, actor)
	if _, ok := store.recs[viewPasswordLockoutKey(folder, actor)]; ok {
		t.Fatal("success should clear lockout state")
	}
}

func TestViewLockoutSecondTier(t *testing.T) {
	store := newViewPasswordLockoutStore()
	folder, actor := "gallery", "viewer"

	lockOnce := func() time.Duration {
		for i := 0; i < viewMaxFailuresBeforeLock; i++ {
			store.recordFailure(folder, actor)
		}
		rec := store.recs[viewPasswordLockoutKey(folder, actor)]
		wait := rec.LockedUntil.Sub(time.Now())
		rec.LockedUntil = time.Now().Add(-time.Second)
		return wait
	}

	first := lockOnce()
	if first < 9*time.Minute || first > 11*time.Minute {
		t.Fatalf("first lock wait = %v, want ~10m", first)
	}

	second := lockOnce()
	if second < 59*time.Minute || second > 61*time.Minute {
		t.Fatalf("second lock wait = %v, want ~1h", second)
	}
}

func TestViewLockoutWhileLockedDoesNotEscalate(t *testing.T) {
	store := newViewPasswordLockoutStore()
	folder, actor := "gallery", "viewer"
	for i := 0; i < viewMaxFailuresBeforeLock; i++ {
		store.recordFailure(folder, actor)
	}
	rec := store.recs[viewPasswordLockoutKey(folder, actor)]
	level := rec.LockoutLevel

	blocked, _ := store.recordFailure(folder, actor)
	if !blocked {
		t.Fatal("extra failure while locked should stay blocked")
	}
	if rec.LockoutLevel != level {
		t.Fatalf("lockout level changed while locked: %d -> %d", level, rec.LockoutLevel)
	}
}
