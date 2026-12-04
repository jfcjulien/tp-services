package store

import (
	"errors"
	"path/filepath"
	"testing"

	"tp-services/internal/models"
)

func openTemp(t *testing.T) *Store {
	t.Helper()
	st, err := Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatalf("Open : %v", err)
	}
	t.Cleanup(func() { st.Close() })
	return st
}

func TestCRUD(t *testing.T) {
	st := openTemp(t)
	in := models.ServiceInput{Name: "web", Image: "nginx:alpine", Port: 8080}

	created, err := st.Create(in, "cid-1")
	if err != nil {
		t.Fatalf("Create : %v", err)
	}
	if created.ID == 0 || created.Status != models.StatusCreated || created.ContainerID != "cid-1" {
		t.Fatalf("Create : résultat inattendu %+v", created)
	}

	got, err := st.Get(created.ID)
	if err != nil || got.Name != "web" {
		t.Fatalf("Get : %+v, %v", got, err)
	}

	upd, err := st.Update(created.ID, models.ServiceInput{Name: "web2", Image: "nginx:1.27", Port: 9090})
	if err != nil || upd.Name != "web2" || upd.Port != 9090 {
		t.Fatalf("Update : %+v, %v", upd, err)
	}

	if err := st.SetState(created.ID, models.StatusRunning); err != nil {
		t.Fatalf("SetState : %v", err)
	}
	if got, _ := st.Get(created.ID); got.Status != models.StatusRunning {
		t.Fatalf("SetState : statut %q", got.Status)
	}

	if err := st.Delete(created.ID); err != nil {
		t.Fatalf("Delete : %v", err)
	}
	if _, err := st.Get(created.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("après Delete, attendu ErrNotFound, obtenu %v", err)
	}
}

func TestListReturnsEmptySliceNotNil(t *testing.T) {
	st := openTemp(t)
	list, err := st.List()
	if err != nil {
		t.Fatalf("List : %v", err)
	}
	if list == nil || len(list) != 0 {
		t.Fatalf("attendu un tableau vide non nil, obtenu %#v", list)
	}
}

func TestNameConflict(t *testing.T) {
	st := openTemp(t)
	in := models.ServiceInput{Name: "dup", Image: "alpine", Port: 80}
	if _, err := st.Create(in, "a"); err != nil {
		t.Fatalf("premier Create : %v", err)
	}
	if _, err := st.Create(in, "b"); !errors.Is(err, ErrConflict) {
		t.Fatalf("doublon : attendu ErrConflict, obtenu %v", err)
	}
}

func TestMissingIDs(t *testing.T) {
	st := openTemp(t)
	if err := st.Delete(999); !errors.Is(err, ErrNotFound) {
		t.Fatalf("Delete inconnu : %v", err)
	}
	if err := st.SetState(999, models.StatusStopped); !errors.Is(err, ErrNotFound) {
		t.Fatalf("SetState inconnu : %v", err)
	}
	if _, err := st.Update(999, models.ServiceInput{Name: "x", Image: "y", Port: 1}); !errors.Is(err, ErrNotFound) {
		t.Fatalf("Update inconnu : %v", err)
	}
}
