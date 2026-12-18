package production

import (
	"context"
	"errors"
	"orderapp/internal/domain/operationnote"
)

type taskCustomerNoteReader interface {
	TaskCustomerNotes(context.Context, []int64) (map[int64][]operationnote.CustomerNote, error)
	TaskCustomerNoteImage(context.Context, int64, int64, bool) (operationnote.Image, error)
}

func (s *Service) loadTaskCustomerNotes(ctx context.Context, cards []JobCardRow) error {
	repo, ok := s.repo.(taskCustomerNoteReader)
	if !ok {
		return nil
	}
	ids := make([]int64, 0, len(cards))
	for _, card := range cards {
		if card.OperationID > 0 {
			ids = append(ids, card.ID)
		}
	}
	notes, err := repo.TaskCustomerNotes(ctx, ids)
	if err != nil {
		return err
	}
	for i := range cards {
		cards[i].CustomerNotes = notes[cards[i].ID]
	}
	return nil
}
func (s *Service) TaskCustomerNoteImage(ctx context.Context, card, image int64, thumbnail bool) (operationnote.Image, error) {
	repo, ok := s.repo.(taskCustomerNoteReader)
	if !ok {
		return operationnote.Image{}, errors.New("图片不可用")
	}
	return repo.TaskCustomerNoteImage(ctx, card, image, thumbnail)
}
func workstationCustomerNotes(card JobCardRow, orders []ProductionDemandOrder) []ProductionDemandOrder {
	out := workstationOperationOrders(orders, card.OperationID, card.SequenceNo)
	for i := range out {
		out[i].CustomerOperationNote = nil
		for j := range card.CustomerNotes {
			if out[i].CustomerID == card.CustomerNotes[j].CustomerID {
				out[i].CustomerOperationNote = &card.CustomerNotes[j].Note
				break
			}
		}
	}
	return out
}
