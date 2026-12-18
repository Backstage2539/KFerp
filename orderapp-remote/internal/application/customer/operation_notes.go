package customer

import (
	"context"
	"orderapp/internal/domain/operationnote"
)

type OperationNoteRepository interface {
	OperationNotes(context.Context, int64) ([]operationnote.Option, error)
	SaveOperationNote(context.Context, operationnote.Save) (operationnote.Note, error)
	OperationNoteImage(context.Context, int64, int64, int64, bool) (operationnote.Image, error)
}

func (s *Service) OperationNotes(ctx context.Context, id int64) ([]operationnote.Option, error) {
	return s.repo.OperationNotes(ctx, id)
}
func (s *Service) SaveOperationNote(ctx context.Context, cmd operationnote.Save) (operationnote.Note, error) {
	return s.repo.SaveOperationNote(ctx, cmd)
}
func (s *Service) OperationNoteImage(ctx context.Context, customer, operation, image int64, thumb bool) (operationnote.Image, error) {
	return s.repo.OperationNoteImage(ctx, customer, operation, image, thumb)
}
