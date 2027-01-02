package store

import (
	"context"
	"testing"
	"time"
)

func TestModelUsageRecordListAndSummary(t *testing.T) {
	s := taskStore(t)
	ctx := context.Background()
	now := time.Now().Format(time.RFC3339)
	for _, in := range []ModelUsageInput{
		{Purpose: "main", Provider: "cheap", Model: "cheap-model", PromptTokens: 10, CompletionTokens: 5, TotalTokens: 15, LatencyMS: 100, Success: true, CreatedAt: now},
		{Purpose: "main", Provider: "cheap", Model: "cheap-model", PromptTokens: 20, CompletionTokens: 10, TotalTokens: 30, LatencyMS: 300, Success: true, CreatedAt: now},
		{Purpose: "polish", Provider: "strong", Model: "strong-model", LatencyMS: 50, Success: false, Error: "boom", CreatedAt: now},
	} {
		if err := s.RecordModelUsage(ctx, in); err != nil {
			t.Fatalf("record: %v", err)
		}
	}
	items, err := s.ListModelUsage(ctx, time.Now().Add(-time.Hour).Format(time.RFC3339), 10)
	if err != nil || len(items) != 3 {
		t.Fatalf("items = %d err=%v", len(items), err)
	}
	summary, err := s.SummarizeModelUsage(ctx, time.Now().Add(-time.Hour).Format(time.RFC3339))
	if err != nil {
		t.Fatalf("summary: %v", err)
	}
	var mainRow *ModelUsageSummary
	for i := range summary {
		if summary[i].Purpose == "main" {
			mainRow = &summary[i]
		}
	}
	if mainRow == nil {
		t.Fatalf("no main row: %+v", summary)
	}
	if mainRow.Calls != 2 || mainRow.Successes != 2 || mainRow.TotalTokens != 45 || mainRow.AvgLatencyMS != 200 {
		t.Fatalf("main summary = %+v", mainRow)
	}
}
