package bom

import "testing"

func TestCopySpecTemplateRequiresSourceAndName(t *testing.T) {
	s := &Service{}
	for _, cmd := range []CopyProductionBomSpecTemplateCommand{{Name: "copy"}, {TemplateID: 1, SourceVersionID: 1}} {
		if _, err := s.CopyProductionBomSpecTemplate(t.Context(), cmd); err == nil {
			t.Fatal("expected validation error")
		}
	}
}
