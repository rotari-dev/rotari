package state

import (
	"fmt"
	"path/filepath"

	"github.com/rotari-dev/rotari/internal/model"
)

func (s Store) LoadCoordinatorOwnership(runDir string) (model.RunCoordinatorOwnership, error) {
	var owner model.RunCoordinatorOwnership
	if err := s.ReadJSON(filepath.Join(runDir, RunCoordinatorOwnershipFileName), &owner); err != nil {
		return model.RunCoordinatorOwnership{}, err
	}
	if owner.Version != model.RunCoordinatorOwnershipVersion {
		return model.RunCoordinatorOwnership{}, fmt.Errorf("unsupported coordinator ownership version %d", owner.Version)
	}
	return owner, nil
}

func (s Store) SaveCoordinatorOwnership(runDir string, owner model.RunCoordinatorOwnership) error {
	if owner.Version != model.RunCoordinatorOwnershipVersion {
		return fmt.Errorf("unsupported coordinator ownership version %d", owner.Version)
	}
	return s.WriteJSON(filepath.Join(runDir, RunCoordinatorOwnershipFileName), owner)
}
