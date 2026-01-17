package store

import (
	"context"
	"os"
	"testing"
)

func TestTransactionalBehavior(t *testing.T) {
	tmpFile := "test_transaction.db"
	defer os.Remove(tmpFile)

	s, err := New(tmpFile)
	if err != nil {
		t.Fatalf("failed to create store: %v", err)
	}
	defer s.Close()

	ctx := context.Background()
	if err := s.Reset(ctx); err != nil {
		t.Fatalf("failed to reset: %v", err)
	}

	statsBefore, err := s.GetStats(ctx)
	if err != nil {
		t.Fatalf("failed to get stats: %v", err)
	}

	if err := s.UpdatePartStatus(ctx, "part-001", "In Review", "test-req-1"); err != nil {
		t.Fatalf("failed to update status: %v", err)
	}

	statsAfter, err := s.GetStats(ctx)
	if err != nil {
		t.Fatalf("failed to get stats: %v", err)
	}

	if statsAfter.AuditCount != statsBefore.AuditCount+1 {
		t.Errorf("expected audit count to increase by 1, got %d -> %d", statsBefore.AuditCount, statsAfter.AuditCount)
	}

	part, err := s.GetPart(ctx, "part-001")
	if err != nil {
		t.Fatalf("failed to get part: %v", err)
	}
	if part.Status != "In Review" {
		t.Errorf("expected status 'In Review', got %s", part.Status)
	}
}

func TestRollbackOnError(t *testing.T) {
	tmpFile := "test_rollback.db"
	defer os.Remove(tmpFile)

	s, err := New(tmpFile)
	if err != nil {
		t.Fatalf("failed to create store: %v", err)
	}
	defer s.Close()

	ctx := context.Background()
	if err := s.Reset(ctx); err != nil {
		t.Fatalf("failed to reset: %v", err)
	}

	statsBefore, err := s.GetStats(ctx)
	if err != nil {
		t.Fatalf("failed to get stats: %v", err)
	}

	err = s.UpdatePartStatus(ctx, "nonexistent-part", "Approved", "test-req-2")
	if err == nil {
		t.Fatal("expected error for nonexistent part")
	}

	statsAfter, err := s.GetStats(ctx)
	if err != nil {
		t.Fatalf("failed to get stats: %v", err)
	}

	if statsAfter.AuditCount != statsBefore.AuditCount {
		t.Errorf("audit count should not change on error, got %d -> %d", statsBefore.AuditCount, statsAfter.AuditCount)
	}
}
