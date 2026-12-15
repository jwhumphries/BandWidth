package repository

import (
	"errors"
	"testing"
)

func TestFolderLifecycle(t *testing.T) {
	repo := testRepo(t)
	user, _ := repo.CreateUser(t.Context(), "alice", "alice@example.com", "h")
	s1, _ := repo.CreateSong(t.Context(), user.ID, "Wonderwall", "Oasis")
	s2, _ := repo.CreateSong(t.Context(), user.ID, "Creep", "Radiohead")

	f1, err := repo.CreateFolder(t.Context(), user.ID, "Setlist")
	if err != nil {
		t.Fatalf("CreateFolder: %v", err)
	}
	f2, _ := repo.CreateFolder(t.Context(), user.ID, "Practice queue")
	if f2.Position <= f1.Position {
		t.Errorf("folder positions not appended: %d then %d", f1.Position, f2.Position)
	}

	// Membership + order (playlist-style: same song can be in many folders).
	if err := repo.SetFolderEntries(t.Context(), f1.ID, user.ID, []uint{s2.ID, s1.ID}); err != nil {
		t.Fatalf("SetFolderEntries: %v", err)
	}
	if err := repo.SetFolderEntries(t.Context(), f2.ID, user.ID, []uint{s1.ID}); err != nil {
		t.Fatal(err)
	}

	folders, err := repo.FoldersForUser(t.Context(), user.ID)
	if err != nil || len(folders) != 2 {
		t.Fatalf("FoldersForUser: %d (%v)", len(folders), err)
	}
	if folders[0].ID != f1.ID || folders[1].ID != f2.ID {
		t.Error("folders not in position order")
	}
	if len(folders[0].SongIDs) != 2 || folders[0].SongIDs[0] != s2.ID || folders[0].SongIDs[1] != s1.ID {
		t.Errorf("f1 song order = %v, want [s2 s1]", folders[0].SongIDs)
	}

	// Replacing entries replaces order and membership.
	if err := repo.SetFolderEntries(t.Context(), f1.ID, user.ID, []uint{s1.ID}); err != nil {
		t.Fatal(err)
	}
	folders, _ = repo.FoldersForUser(t.Context(), user.ID)
	if len(folders[0].SongIDs) != 1 || folders[0].SongIDs[0] != s1.ID {
		t.Errorf("f1 after replace = %v", folders[0].SongIDs)
	}

	if err := repo.RenameFolder(t.Context(), f1.ID, user.ID, "Gig 6/20"); err != nil {
		t.Fatalf("RenameFolder: %v", err)
	}
	folders, _ = repo.FoldersForUser(t.Context(), user.ID)
	if folders[0].Name != "Gig 6/20" {
		t.Errorf("name after rename = %q", folders[0].Name)
	}

	// Reorder folders.
	if err := repo.ReorderFolders(t.Context(), user.ID, []uint{f2.ID, f1.ID}); err != nil {
		t.Fatalf("ReorderFolders: %v", err)
	}
	folders, _ = repo.FoldersForUser(t.Context(), user.ID)
	if folders[0].ID != f2.ID {
		t.Error("folder reorder not applied")
	}

	// A reorder must name every folder exactly once; partial or duplicated
	// lists would leave stale or colliding positions behind.
	if err := repo.ReorderFolders(t.Context(), user.ID, []uint{f1.ID}); !errors.Is(err, ErrNotFound) {
		t.Errorf("partial reorder = %v, want ErrNotFound", err)
	}
	if err := repo.ReorderFolders(t.Context(), user.ID, []uint{f1.ID, f1.ID}); !errors.Is(err, ErrNotFound) {
		t.Errorf("duplicated reorder = %v, want ErrNotFound", err)
	}
	folders, _ = repo.FoldersForUser(t.Context(), user.ID)
	if folders[0].ID != f2.ID {
		t.Error("rejected reorders must not change positions")
	}

	// Deleting a folder removes entries but never songs.
	if err := repo.DeleteFolder(t.Context(), f1.ID, user.ID); err != nil {
		t.Fatalf("DeleteFolder: %v", err)
	}
	folders, _ = repo.FoldersForUser(t.Context(), user.ID)
	if len(folders) != 1 {
		t.Fatalf("folders after delete = %d", len(folders))
	}
	if items, _ := repo.SongsForUser(t.Context(), user.ID); len(items) != 2 {
		t.Errorf("songs after folder delete = %d, want 2", len(items))
	}
}

func TestFolderOwnershipChecks(t *testing.T) {
	repo := testRepo(t)
	alice, _ := repo.CreateUser(t.Context(), "alice", "alice@example.com", "h")
	bob, _ := repo.CreateUser(t.Context(), "bob", "bob@example.com", "h")
	folder, _ := repo.CreateFolder(t.Context(), alice.ID, "Mine")
	bobSong, _ := repo.CreateSong(t.Context(), bob.ID, "Creep", "Radiohead")

	if err := repo.RenameFolder(t.Context(), folder.ID, bob.ID, "x"); err == nil {
		t.Error("non-owner renamed folder")
	}
	if err := repo.DeleteFolder(t.Context(), folder.ID, bob.ID); err == nil {
		t.Error("non-owner deleted folder")
	}
	if err := repo.SetFolderEntries(t.Context(), folder.ID, bob.ID, nil); err == nil {
		t.Error("non-owner set entries")
	}
	// Songs not visible to the owner are rejected from entries.
	if err := repo.SetFolderEntries(t.Context(), folder.ID, alice.ID, []uint{bobSong.ID}); err == nil {
		t.Error("invisible song accepted into folder")
	}
}

func TestPersonalFolderHoldsBandSong(t *testing.T) {
	repo := testRepo(t)
	aliceUser, _ := repo.CreateUser(t.Context(), "alice", "alice@example.com", "h")
	alice := aliceUser.ID
	aliceBand, _ := repo.CreateBand(t.Context(), alice, "The Quietones")
	band := aliceBand.ID
	bandSong, err := repo.CreateBandSong(t.Context(), band, "Wonderwall", "Oasis")
	if err != nil {
		t.Fatalf("create band song: %v", err)
	}

	// Alice (a member) can put the band song in her personal folder.
	folder, err := repo.CreateFolder(t.Context(), alice, "Faves")
	if err != nil {
		t.Fatalf("create folder: %v", err)
	}
	if err := repo.SetFolderEntries(t.Context(), folder.ID, alice, []uint{bandSong.ID}); err != nil {
		t.Fatalf("set entries with band song: %v", err)
	}
	folders, _ := repo.FoldersForUser(t.Context(), alice)
	if len(folders) != 1 || len(folders[0].SongIDs) != 1 || folders[0].SongIDs[0] != bandSong.ID {
		t.Fatalf("personal folder = %+v", folders)
	}

	// A non-member cannot: bob is not in the band.
	bobUser, _ := repo.CreateUser(t.Context(), "bob", "bob@example.com", "h")
	bob := bobUser.ID
	bobFolder, _ := repo.CreateFolder(t.Context(), bob, "Bob's")
	err = repo.SetFolderEntries(t.Context(), bobFolder.ID, bob, []uint{bandSong.ID})
	if !errors.Is(err, ErrNotFound) {
		t.Fatalf("non-member entry = %v, want ErrNotFound", err)
	}
}
