package dbtest

import "testing"

func TestCheckRefusesTheLiveDatabase(t *testing.T) {
	if Check("postgres://u:p@localhost:5432/research?sslmode=disable") == nil {
		t.Fatal("a database named research must be refused")
	}
	if err := Check("postgres://u:p@localhost:55432/postgres?sslmode=disable"); err != nil {
		t.Fatal(err)
	}
}
