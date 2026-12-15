package repository

import (
	"testing"

	"github.com/jwhumphries/bandwidth/internal/model"
)

func TestCreateBandMakesCreatorAdmin(t *testing.T) {
	repo := testRepo(t)
	user, _ := repo.CreateUser(t.Context(), "alice", "alice@example.com", "h")

	band, err := repo.CreateBand(t.Context(), user.ID, "The Quietones")
	if err != nil {
		t.Fatalf("CreateBand: %v", err)
	}
	if band.CreatorID != user.ID {
		t.Errorf("creator = %d", band.CreatorID)
	}
	role, err := repo.MemberRole(t.Context(), band.ID, user.ID)
	if err != nil || role != model.RoleAdmin {
		t.Fatalf("creator role = %q, %v", role, err)
	}
}

func TestMemberRoleNonMember(t *testing.T) {
	repo := testRepo(t)
	alice, _ := repo.CreateUser(t.Context(), "alice", "alice@example.com", "h")
	bob, _ := repo.CreateUser(t.Context(), "bob", "bob@example.com", "h")
	band, _ := repo.CreateBand(t.Context(), alice.ID, "Band")

	if _, err := repo.MemberRole(t.Context(), band.ID, bob.ID); err == nil {
		t.Error("non-member has a role")
	}
}

func TestBandsForUserAndMembers(t *testing.T) {
	repo := testRepo(t)
	alice, _ := repo.CreateUser(t.Context(), "alice", "alice@example.com", "h")
	bob, _ := repo.CreateUser(t.Context(), "bob", "bob@example.com", "h")
	band, _ := repo.CreateBand(t.Context(), alice.ID, "Band")
	if err := repo.AddMember(t.Context(), band.ID, bob.ID, model.RoleEditor); err != nil {
		t.Fatalf("AddMember: %v", err)
	}

	summaries, err := repo.BandsForUser(t.Context(), bob.ID)
	if err != nil || len(summaries) != 1 {
		t.Fatalf("BandsForUser: %v (%v)", summaries, err)
	}
	if summaries[0].Role != model.RoleEditor || summaries[0].MemberCount != 2 {
		t.Errorf("summary = %+v", summaries[0])
	}
	if summaries[0].CreatorID != alice.ID {
		t.Errorf("summary creator = %d, want %d", summaries[0].CreatorID, alice.ID)
	}

	members, err := repo.MembersForBand(t.Context(), band.ID)
	if err != nil || len(members) != 2 {
		t.Fatalf("MembersForBand: %v (%v)", members, err)
	}
	// Ordered by join time: creator first.
	if members[0].Username != "alice" || members[0].Role != model.RoleAdmin {
		t.Errorf("first member = %+v", members[0])
	}
	if members[1].Username != "bob" {
		t.Errorf("second member = %+v", members[1])
	}

	// Duplicate membership rejected.
	if err := repo.AddMember(t.Context(), band.ID, bob.ID, model.RoleViewer); err == nil {
		t.Error("duplicate membership allowed")
	}
}

func TestSetMemberRoleAndRemove(t *testing.T) {
	repo := testRepo(t)
	alice, _ := repo.CreateUser(t.Context(), "alice", "alice@example.com", "h")
	bob, _ := repo.CreateUser(t.Context(), "bob", "bob@example.com", "h")
	band, _ := repo.CreateBand(t.Context(), alice.ID, "Band")
	_ = repo.AddMember(t.Context(), band.ID, bob.ID, model.RoleEditor)

	if err := repo.SetMemberRole(t.Context(), band.ID, bob.ID, model.RoleViewer); err != nil {
		t.Fatalf("SetMemberRole: %v", err)
	}
	role, _ := repo.MemberRole(t.Context(), band.ID, bob.ID)
	if role != model.RoleViewer {
		t.Errorf("role after set = %q", role)
	}
	// Unknown member errors.
	if err := repo.SetMemberRole(t.Context(), band.ID, 9999, model.RoleViewer); err == nil {
		t.Error("set role on non-member succeeded")
	}

	if err := repo.RemoveMember(t.Context(), band.ID, bob.ID); err != nil {
		t.Fatalf("RemoveMember: %v", err)
	}
	if _, err := repo.MemberRole(t.Context(), band.ID, bob.ID); err == nil {
		t.Error("removed member still has role")
	}
}

func TestRenameAndDeleteBand(t *testing.T) {
	repo := testRepo(t)
	alice, _ := repo.CreateUser(t.Context(), "alice", "alice@example.com", "h")
	band, _ := repo.CreateBand(t.Context(), alice.ID, "Old")

	if err := repo.RenameBand(t.Context(), band.ID, "New"); err != nil {
		t.Fatalf("RenameBand: %v", err)
	}
	got, _ := repo.BandByID(t.Context(), band.ID)
	if got.Name != "New" {
		t.Errorf("name = %q", got.Name)
	}

	if err := repo.DeleteBand(t.Context(), band.ID); err != nil {
		t.Fatalf("DeleteBand: %v", err)
	}
	if _, err := repo.BandByID(t.Context(), band.ID); err == nil {
		t.Error("band survived delete")
	}
	if _, err := repo.MemberRole(t.Context(), band.ID, alice.ID); err == nil {
		t.Error("membership survived delete")
	}
}

func TestDeleteBandRemovesBandFolders(t *testing.T) {
	repo := testRepo(t)
	alice, _ := repo.CreateUser(t.Context(), "alice", "alice@example.com", "h")
	band, _ := repo.CreateBand(t.Context(), alice.ID, "Band")
	folder, err := repo.CreateBandFolder(t.Context(), band.ID, "Setlist")
	if err != nil {
		t.Fatalf("CreateBandFolder: %v", err)
	}
	song, _ := repo.CreateBandSong(t.Context(), band.ID, "Song", "X")
	if err := repo.SetBandFolderEntries(t.Context(), folder.ID, band.ID, []uint{song.ID}); err != nil {
		t.Fatalf("SetBandFolderEntries: %v", err)
	}

	if err := repo.DeleteBand(t.Context(), band.ID); err != nil {
		t.Fatalf("DeleteBand: %v", err)
	}

	var folders int64
	repo.db.Model(&model.Folder{}).Where("owner_band_id = ?", band.ID).Count(&folders)
	if folders != 0 {
		t.Errorf("DeleteBand left %d orphan Folder row(s) for band %d", folders, band.ID)
	}
	var entries int64
	repo.db.Model(&model.FolderEntry{}).Where("folder_id = ?", folder.ID).Count(&entries)
	if entries != 0 {
		t.Errorf("DeleteBand left %d orphan FolderEntry row(s) for folder %d", entries, folder.ID)
	}
}
