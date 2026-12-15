package repository

import (
	"context"
	"fmt"

	"gorm.io/gorm"

	"github.com/jwhumphries/bandwidth/internal/model"
)

// FolderWithSongs is a folder plus its ordered song IDs.
type FolderWithSongs struct {
	ID       uint   `json:"id"`
	Name     string `json:"name"`
	Position int    `json:"position"`
	SongIDs  []uint `json:"songIds"`
}

// deleteOwnedFoldersTx removes every folder this subject owns, and their
// entries, in two batched deletes (no per-folder round trip). Used when a
// user or band is being deleted entirely. Runs inside tx.
func deleteOwnedFoldersTx(tx *gorm.DB, s subj) error {
	cond, id := s.ownerScope()
	if err := tx.Where(`folder_id IN (SELECT id FROM folders WHERE `+cond+`)`, id).
		Delete(&model.FolderEntry{}).Error; err != nil {
		return err
	}
	return tx.Where(cond, id).Delete(&model.Folder{}).Error
}

// CreateFolder appends a folder to the user's list.
func (r *Repo) CreateFolder(ctx context.Context, userID uint, name string) (*model.Folder, error) {
	return r.createFolder(ctx, userSubj(userID), name)
}

// CreateBandFolder appends a folder to the band's list.
func (r *Repo) CreateBandFolder(ctx context.Context, bandID uint, name string) (*model.Folder, error) {
	return r.createFolder(ctx, bandSubj(bandID), name)
}

func (r *Repo) createFolder(ctx context.Context, s subj, name string) (*model.Folder, error) {
	cond, id := s.ownerScope()
	var maxPos int
	err := r.db.WithContext(ctx).Model(&model.Folder{}).
		Select("COALESCE(MAX(position), 0)").
		Where(cond, id).Scan(&maxPos).Error
	if err != nil {
		return nil, err
	}
	folder := &model.Folder{Name: name, Position: maxPos + 1, OwnerUserID: s.userID, OwnerBandID: s.bandID}
	if err := r.db.WithContext(ctx).Create(folder).Error; err != nil {
		return nil, err
	}
	return folder, nil
}

// folderForOwner loads a folder only when this subject owns it.
func (r *Repo) folderForOwner(ctx context.Context, folderID uint, s subj) (*model.Folder, error) {
	var folder model.Folder
	cond, id := s.ownerScope()
	err := notFound(r.db.WithContext(ctx).Where("id = ? AND "+cond, folderID, id).First(&folder).Error)
	if err != nil {
		return nil, err
	}
	return &folder, nil
}

// FoldersForUser returns the user's folders in position order with song IDs.
func (r *Repo) FoldersForUser(ctx context.Context, userID uint) ([]FolderWithSongs, error) {
	return r.foldersForOwner(ctx, userSubj(userID))
}

// FoldersForBand returns the band's folders in position order with song IDs.
func (r *Repo) FoldersForBand(ctx context.Context, bandID uint) ([]FolderWithSongs, error) {
	return r.foldersForOwner(ctx, bandSubj(bandID))
}

func (r *Repo) foldersForOwner(ctx context.Context, s subj) ([]FolderWithSongs, error) {
	cond, id := s.ownerScope()
	var folders []model.Folder
	err := r.db.WithContext(ctx).Where(cond, id).Order("position, id").Find(&folders).Error
	if err != nil {
		return nil, err
	}
	result := make([]FolderWithSongs, 0, len(folders))
	for _, f := range folders {
		var entries []model.FolderEntry
		if err := r.db.WithContext(ctx).Where("folder_id = ?", f.ID).
			Order("position, id").Find(&entries).Error; err != nil {
			return nil, err
		}
		songIDs := make([]uint, 0, len(entries))
		for _, e := range entries {
			songIDs = append(songIDs, e.SongID)
		}
		result = append(result, FolderWithSongs{
			ID: f.ID, Name: f.Name, Position: f.Position, SongIDs: songIDs,
		})
	}
	return result, nil
}

// RenameFolder renames the user's folder.
func (r *Repo) RenameFolder(ctx context.Context, folderID, userID uint, name string) error {
	return r.renameFolder(ctx, folderID, userSubj(userID), name)
}

// RenameBandFolder renames the band's folder.
func (r *Repo) RenameBandFolder(ctx context.Context, folderID, bandID uint, name string) error {
	return r.renameFolder(ctx, folderID, bandSubj(bandID), name)
}

func (r *Repo) renameFolder(ctx context.Context, folderID uint, s subj, name string) error {
	folder, err := r.folderForOwner(ctx, folderID, s)
	if err != nil {
		return err
	}
	folder.Name = name
	return r.db.WithContext(ctx).Save(folder).Error
}

// DeleteFolder removes the user's folder and its entries; songs are untouched.
func (r *Repo) DeleteFolder(ctx context.Context, folderID, userID uint) error {
	return r.deleteFolder(ctx, folderID, userSubj(userID))
}

// DeleteBandFolder removes the band's folder and its entries; songs untouched.
func (r *Repo) DeleteBandFolder(ctx context.Context, folderID, bandID uint) error {
	return r.deleteFolder(ctx, folderID, bandSubj(bandID))
}

func (r *Repo) deleteFolder(ctx context.Context, folderID uint, s subj) error {
	folder, err := r.folderForOwner(ctx, folderID, s)
	if err != nil {
		return err
	}
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("folder_id = ?", folder.ID).
			Delete(&model.FolderEntry{}).Error; err != nil {
			return err
		}
		return tx.Delete(folder).Error
	})
}

// ReorderFolders applies the given order to the user's folders.
func (r *Repo) ReorderFolders(ctx context.Context, userID uint, folderIDs []uint) error {
	return r.reorderFolders(ctx, userSubj(userID), folderIDs)
}

// ReorderBandFolders applies the given order to the band's folders.
func (r *Repo) ReorderBandFolders(ctx context.Context, bandID uint, folderIDs []uint) error {
	return r.reorderFolders(ctx, bandSubj(bandID), folderIDs)
}

// reorderFolders applies a new order. The request must name every one of the
// subject's folders exactly once — a partial or duplicated list would leave
// stale or colliding positions behind.
func (r *Repo) reorderFolders(ctx context.Context, s subj, folderIDs []uint) error {
	seen := make(map[uint]struct{}, len(folderIDs))
	for _, fid := range folderIDs {
		if _, dup := seen[fid]; dup {
			return fmt.Errorf("folder %d listed twice: %w", fid, ErrNotFound)
		}
		seen[fid] = struct{}{}
	}
	cond, id := s.ownerScope()
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var total int64
		if err := tx.Model(&model.Folder{}).Where(cond, id).Count(&total).Error; err != nil {
			return err
		}
		if total != int64(len(folderIDs)) {
			return fmt.Errorf("order must name all %d folders: %w", total, ErrNotFound)
		}
		for i, fid := range folderIDs {
			res := tx.Model(&model.Folder{}).
				Where("id = ? AND "+cond, fid, id).
				Update("position", i+1)
			if res.Error != nil {
				return res.Error
			}
			if res.RowsAffected != 1 {
				return fmt.Errorf("folder %d not found: %w", fid, ErrNotFound)
			}
		}
		return nil
	})
}

// SetFolderEntries replaces a user folder's membership and order. Every song
// must be visible to the user (owned or shared by a band they belong to).
func (r *Repo) SetFolderEntries(ctx context.Context, folderID, userID uint, songIDs []uint) error {
	return r.setFolderEntries(ctx, folderID, userSubj(userID), songIDs)
}

// SetBandFolderEntries replaces a band folder's membership and order. Every
// song must be owned by this band.
func (r *Repo) SetBandFolderEntries(ctx context.Context, folderID, bandID uint, songIDs []uint) error {
	return r.setFolderEntries(ctx, folderID, bandSubj(bandID), songIDs)
}

func (r *Repo) setFolderEntries(ctx context.Context, folderID uint, s subj, songIDs []uint) error {
	if _, err := r.folderForOwner(ctx, folderID, s); err != nil {
		return err
	}
	if len(songIDs) > 0 {
		ok, err := r.songsSelectableFor(ctx, s, songIDs)
		if err != nil {
			return err
		}
		if !ok {
			return fmt.Errorf("one or more songs not found: %w", ErrNotFound)
		}
	}
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("folder_id = ?", folderID).
			Delete(&model.FolderEntry{}).Error; err != nil {
			return err
		}
		for i, songID := range songIDs {
			entry := &model.FolderEntry{FolderID: folderID, SongID: songID, Position: i + 1}
			if err := tx.Create(entry).Error; err != nil {
				return err
			}
		}
		return nil
	})
}

// songsSelectableFor reports whether every song may be placed in this
// subject's folder: any visible song for a user, only the band's own songs for
// a band.
func (r *Repo) songsSelectableFor(ctx context.Context, s subj, songIDs []uint) (bool, error) {
	var n int64
	q := r.db.WithContext(ctx).Model(&model.Song{})
	if s.userID != nil {
		q = q.Where(`id IN ? AND (owner_user_id = ? OR owner_band_id IN
			(SELECT band_id FROM band_members WHERE user_id = ?))`,
			songIDs, *s.userID, *s.userID)
	} else {
		q = q.Where("id IN ? AND owner_band_id = ?", songIDs, *s.bandID)
	}
	if err := q.Count(&n).Error; err != nil {
		return false, err
	}
	return n == int64(len(songIDs)), nil
}
