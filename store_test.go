package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/sreenivas-sadhu-prabhakara/market-return-expiry-claim-company/internal/returns"
)

func tempStore(t *testing.T) *Store {
	t.Helper()
	store, err := OpenStore(filepath.Join(t.TempDir(), "data.json"))
	if err != nil {
		t.Fatalf("OpenStore: %v", err)
	}
	return store
}

func TestOpenStoreLeavesNoFileBehindUntilSomethingIsSaved(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "data.json")
	store, err := OpenStore(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Error("opening the store created the data file; running the tool to look at it should leave nothing behind")
	}
	if err := store.Write(func(r *returns.Register) error {
		_, err := r.PutCompany(returns.Company{Code: "ACME", Name: "Acme"})
		return err
	}); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatalf("the data file was not written: %v", err)
	}
	if mode := info.Mode().Perm(); mode != 0o600 {
		t.Errorf("the data file is %v; it holds somebody's outlets and claim values and must be owner-only", mode)
	}
}

func TestStoreRoundTripsTheLedger(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "data.json")
	store, err := OpenStore(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := store.Write(func(r *returns.Register) error { return r.LoadExample() }); err != nil {
		t.Fatal(err)
	}

	var before int
	store.Read(func(r *returns.Register) { before = len(r.Entries) })

	reopened, err := OpenStore(path)
	if err != nil {
		t.Fatalf("reopening: %v", err)
	}
	var after int
	reopened.Read(func(r *returns.Register) { after = len(r.Entries) })
	if before != after || after == 0 {
		t.Fatalf("reopened with %d entries, saved %d", after, before)
	}
}

// TestAFailedWriteIsNotShownAsSaved: if fn succeeds but the save fails, the
// caller is told and the in-memory register goes back to what is on disk.
func TestAFailedWriteIsNotShownAsSaved(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "sub", "data.json")
	store, err := OpenStore(path)
	if err != nil {
		t.Fatal(err)
	}
	// Save once so there is a file to fall back to.
	if err := store.Write(func(r *returns.Register) error {
		_, err := r.PutCompany(returns.Company{Code: "ACME", Name: "Acme"})
		return err
	}); err != nil {
		t.Fatal(err)
	}
	// Make the directory unwritable so the atomic write cannot create its
	// temporary file.
	if err := os.Chmod(filepath.Dir(path), 0o500); err != nil {
		t.Skipf("cannot make the directory read-only on this system: %v", err)
	}
	t.Cleanup(func() { _ = os.Chmod(filepath.Dir(path), 0o700) })

	err = store.Write(func(r *returns.Register) error {
		_, err := r.PutCompany(returns.Company{Code: "SECOND", Name: "Second"})
		return err
	})
	if err == nil {
		t.Fatal("a write that could not be saved reported success")
	}
	var codes []string
	store.Read(func(r *returns.Register) {
		for _, c := range r.Companies {
			codes = append(codes, c.Code)
		}
	})
	if len(codes) != 1 || codes[0] != "ACME" {
		t.Errorf("after a failed save the register shows %v; it must match the file on disk", codes)
	}
}

// TestACorruptDataFileStopsTheTool: starting blank on top of somebody's claim
// ledger would look like a working tool with no claims in it.
func TestACorruptDataFileStopsTheTool(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "data.json")
	if err := os.WriteFile(path, []byte("{not json"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := OpenStore(path); err == nil {
		t.Fatal("a corrupt data file was loaded as an empty register")
	}
}

func TestAnEmptyFileIsAnEmptyRegister(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "data.json")
	if err := os.WriteFile(path, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	store, err := OpenStore(path)
	if err != nil {
		t.Fatalf("a zero-length file should open as an empty register: %v", err)
	}
	store.Read(func(r *returns.Register) {
		if len(r.Entries) != 0 {
			t.Error("entries appeared from nowhere")
		}
	})
}

func TestARejectedEntryChangesNothing(t *testing.T) {
	store := tempStore(t)
	if err := store.Write(func(r *returns.Register) error {
		_, err := r.PutCompany(returns.Company{Code: "ACME", Name: "Acme"})
		return err
	}); err != nil {
		t.Fatal(err)
	}
	bad := returns.ReturnBody{Company: "ACME"} // missing almost everything
	err := store.Write(func(r *returns.Register) error {
		_, err := r.Append(returns.Entry{Kind: returns.KindReturn, Return: &bad})
		return err
	})
	if err == nil {
		t.Fatal("an invalid return was accepted")
	}
	store.Read(func(r *returns.Register) {
		if len(r.Entries) != 0 {
			t.Errorf("a rejected entry left %d entries behind", len(r.Entries))
		}
	})
}
