package bom

import (
	"context"
	"testing"
)

func TestCopySpecTemplateRequiresSourceAndName(t *testing.T) {
	s := &Service{}
	for _, cmd := range []CopyProductionBomSpecTemplateCommand{{Name: "copy"}, {TemplateID: 1, SourceVersionID: 1}} {
		if _, err := s.CopyProductionBomSpecTemplate(context.Background(), cmd); err == nil {
			t.Fatal("expected validation error")
		}
	}
}
